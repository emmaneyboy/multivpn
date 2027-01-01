package com.example.dnstt.tunnel

import android.content.Context
import android.os.ParcelFileDescriptor
import com.dnsttgo.api.Api
import com.dnsttgo.api.Handle
import com.example.dnstt.data.AppSettings
import com.example.dnstt.data.SettingsStore
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

/** Implemented by the foreground VpnService that owns Android TUN consent. */
interface TunOpener {
    /**
     * Builds and establishes the TUN interface for [settings]. Called on the
     * Android main thread after the dnstt handshake succeeds. Returns a
     * ParcelFileDescriptor whose fd ownership transfers to the Go engine, or
     * null when Android refused to establish the interface.
     */
    fun establishTun(settings: AppSettings): ParcelFileDescriptor?
}

data class ResolverSnapshot(
    val address: String = "",
    val successes: Long = 0,
    val failures: Long = 0,
    val timeouts: Long = 0,
    val consecutiveErrors: Long = 0,
    val successRate: Double = 0.0,
    val lastRttMs: Double = 0.0,
    val avgRttMs: Double = 0.0,
    val cooldownMs: Long = 0
)

data class LogSnapshot(
    val time: String = "",
    val level: String = "",
    val message: String = ""
)

data class TunnelSnapshot(
    val phase: String = "stopped",
    val error: String = "",
    val domain: String = "",
    val configured: Boolean = false,
    val vpnActive: Boolean = false,
    val connectedAt: String = "",
    val uptimeMs: Long = 0,
    val queriesQueued: Long = 0,
    val queriesAttempted: Long = 0,
    val responsesReceived: Long = 0,
    val exchangeErrors: Long = 0,
    val timeouts: Long = 0,
    val queueDropped: Long = 0,
    val responseDropped: Long = 0,
    val bytesQuery: Long = 0,
    val bytesResponse: Long = 0,
    val lastRttMs: Double = 0.0,
    val avgRttMs: Double = 0.0,
    val pacerIntervalMs: Double = 0.0,
    val maxInFlight: Long = 0,
    val activeStreams: Long = 0,
    val activeConnections: Long = 0,
    val resolvers: List<ResolverSnapshot> = emptyList(),
    val logs: List<LogSnapshot> = emptyList()
)

private class TunEstablishException(message: String) : Exception(message)

/**
 * Owns the gomobile [Handle] lifecycle for the process. The Android
 * [com.example.dnstt.service.DnsttVpnService] is the foreground-service host
 * and supplies the TUN interface through [TunOpener] only after the dnstt
 * handshake completes. The Go engine then owns packet forwarding and the TUN
 * descriptor until [stop] or session teardown.
 */
object TunnelManager {
    private const val RETRY_DELAY_MS = 5000L
    private const val POLL_INTERVAL_MS = 500L
    const val VPN_MTU = 1280

    private var appContext: Context? = null
    lateinit var store: SettingsStore
        private set

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val lock = Any()

    private var handle: Handle? = null
    private var sessionJob: Job? = null
    private var vpnOpener: TunOpener? = null
    private var sessionGeneration = 0L

    @Volatile
    private var desiredRunning = false

    @Volatile
    private var phase = "stopped"

    @Volatile
    private var lastError = ""

    private val _snapshot = MutableStateFlow(TunnelSnapshot())
    val snapshot: StateFlow<TunnelSnapshot> = _snapshot.asStateFlow()

    @Synchronized
    fun init(context: Context) {
        if (appContext != null) return
        val app = context.applicationContext
        appContext = app
        store = SettingsStore(app)
        scope.launch {
            while (isActive) {
                refreshSnapshot()
                delay(POLL_INTERVAL_MS)
            }
        }
    }

    /** Called by the UI before asking Android to start the foreground service. */
    fun noteStartRequested() {
        synchronized(lock) {
            desiredRunning = true
            lastError = ""
            if (handle == null) phase = "connecting"
        }
    }

    /**
     * Starts (or retries) the tunnel lifecycle from the foreground service.
     * [opener] supplies the Android TUN descriptor once the handshake succeeds.
     */
    fun startSession(opener: TunOpener? = null) {
        synchronized(lock) {
            if (opener != null) vpnOpener = opener
            if (sessionJob?.isActive == true) return
            desiredRunning = true
            phase = "connecting"
            lastError = ""
            sessionGeneration++
            val generation = sessionGeneration
            sessionJob = scope.launch { runLoop(generation) }
        }
    }

    /** Stops the VPN data plane, tunnel session, and Go handle. Idempotent. */
    fun stop() {
        val h: Handle?
        synchronized(lock) {
            sessionGeneration++
            desiredRunning = false
            phase = "stopped"
            lastError = ""
            h = handle
            handle = null
            vpnOpener = null
            sessionJob?.cancel()
            sessionJob = null
        }
        if (h != null) {
            // Go teardown can wait on network/session close; never block the
            // Android main thread (stop is called from UI, service and
            // onRevoke callbacks).
            scope.launch(Dispatchers.IO) {
                runCatching { h.stopLocalListener() }
                runCatching { h.stop() }
                runCatching { h.close() }
            }
        }
        refreshSnapshot()
    }

    /** Clears resolver health counters and cooldowns in the live pool. */
    fun resetResolverHealth() {
        val h = synchronized(lock) { handle } ?: return
        runCatching { h.resetResolverHealth() }
        refreshSnapshot()
    }

    /** Clears the bounded Go diagnostic log ring. */
    fun clearLogs() {
        val h = synchronized(lock) { handle }
        if (h == null) {
            _snapshot.value = _snapshot.value.copy(logs = emptyList())
            return
        }
        runCatching { h.clearLogs() }
        refreshSnapshot()
    }

    /** Adds a resolver live when connected, and persists it either way. */
    fun addResolver(raw: String): String? {
        val address = raw.trim()
        if (address.isEmpty()) return "Resolver address is empty"
        val list = SettingsStore.splitResolvers(store.settings.value.resolvers)
        if (list.contains(address)) return "Resolver already configured: $address"
        val h = synchronized(lock) { handle }
        if (h != null) {
            try {
                h.addResolver(address)
            } catch (t: Throwable) {
                return t.message ?: "Failed to add resolver"
            }
        }
        store.update { it.copy(resolvers = (list + address).joinToString(", ")) }
        refreshSnapshot()
        return null
    }

    /** Removes a resolver live when connected, and from settings. */
    fun removeResolver(raw: String): String? {
        val address = raw.trim()
        val list = SettingsStore.splitResolvers(store.settings.value.resolvers)
        if (!list.contains(address)) return "Resolver not configured: $address"
        val h = synchronized(lock) { handle }
        if (h != null) {
            val removed = try {
                h.removeResolver(address)
            } catch (t: Throwable) {
                return t.message ?: "Failed to remove resolver"
            }
            if (!removed) return "Resolver is not active in the running tunnel"
        }
        store.update {
            it.copy(resolvers = list.filterNot { item -> item == address }.joinToString(", "))
        }
        refreshSnapshot()
        return null
    }

    fun refresh() {
        scope.launch { refreshSnapshot() }
    }

    private data class ConnectOutcome(val started: Boolean, val fatal: Boolean)

    private fun isCurrent(generation: Long): Boolean = synchronized(lock) {
        desiredRunning && sessionGeneration == generation
    }

    private suspend fun runLoop(generation: Long) {
        try {
            while (currentCoroutineContext().isActive && isCurrent(generation)) {
                val outcome = connectOnce(generation)
                if (outcome.started) {
                    awaitCancellation()
                }
                if (outcome.fatal) {
                    synchronized(lock) {
                        if (sessionGeneration == generation) desiredRunning = false
                    }
                    return
                }
                if (!isCurrent(generation)) return
                if (!store.settings.value.autoReconnect) {
                    synchronized(lock) {
                        if (sessionGeneration == generation) desiredRunning = false
                    }
                    return
                }
                delay(RETRY_DELAY_MS)
            }
        } catch (_: CancellationException) {
            // stop() or service teardown cancels the session job.
        }
    }

    private suspend fun connectOnce(generation: Long): ConnectOutcome {
        synchronized(lock) {
            if (!desiredRunning || sessionGeneration != generation) {
                return ConnectOutcome(started = false, fatal = true)
            }
            phase = "connecting"
            lastError = ""
        }
        val settings = store.settings.value
        val h = try {
            Api.newHandle()
        } catch (t: Throwable) {
            if (isCurrent(generation)) {
                setFailure(
                    generation,
                    "Unable to create native handle: ${t.message ?: t.javaClass.simpleName}",
                    fatal = true
                )
            }
            return ConnectOutcome(started = false, fatal = true)
        }
        try {
            h.configure(
                settings.domain.trim(),
                settings.publicKey.trim(),
                SettingsStore.splitResolvers(settings.resolvers).joinToString(","),
                settings.maxOutstanding.coerceIn(1, 1024).toLong(),
                settings.queryIntervalMs.coerceAtLeast(0).toLong(),
                settings.adaptivePacing,
                settings.queryTimeoutMs.coerceAtLeast(0).toLong()
            )
            h.setConnectTimeoutMs(settings.connectTimeoutMs.coerceAtLeast(0).toLong())
            // Full-device streams carry SOCKS5 CONNECT directly to the
            // upstream proxy configured on dnstt-server. Optional stream-level
            // auth is not used by unmodified upstream servers.
            h.setAuth("none", "", "", "", "")
            h.setVpnSocks5Auth(settings.socksUsername, settings.socksPassword)
        } catch (t: Throwable) {
            runCatching { h.close() }
            if (isCurrent(generation)) {
                setFailure(generation, t.message ?: "Invalid configuration", fatal = true)
            }
            return ConnectOutcome(started = false, fatal = true)
        }

        var accepted = false
        synchronized(lock) {
            if (desiredRunning && sessionGeneration == generation) {
                handle = h
                phase = "connecting"
                lastError = ""
                accepted = true
            }
        }
        if (!accepted) {
            runCatching { h.close() }
            return ConnectOutcome(started = false, fatal = true)
        }

        try {
            // Handshake is blocking network I/O; this runs on Dispatchers.Default.
            h.start()

            val opener = synchronized(lock) {
                if (handle === h && desiredRunning && sessionGeneration == generation) {
                    vpnOpener
                } else {
                    null
                }
            }
            if (opener == null) {
                cleanupHandle(h)
                return ConnectOutcome(started = false, fatal = true)
            }

            val established: ParcelFileDescriptor? = try {
                // NonCancellable ensures a descriptor already returned by
                // Builder.establish() is delivered here so the ownership check
                // below can close it instead of losing it to cancellation.
                withContext(Dispatchers.Main.immediate + NonCancellable) {
                    val active = synchronized(lock) {
                        handle === h && desiredRunning && sessionGeneration == generation
                    }
                    if (!active) throw CancellationException("VPN start cancelled")
                    opener.establishTun(settings)
                }
            } catch (t: Throwable) {
                if (t is CancellationException) throw t
                throw TunEstablishException(
                    "Unable to establish VPN interface: ${t.message ?: t.javaClass.simpleName}"
                )
            }
            val pfd = established ?: throw TunEstablishException(
                "Android did not establish the VPN interface. Grant VPN permission and try again."
            )

            val stillActive = synchronized(lock) {
                handle === h && desiredRunning && sessionGeneration == generation
            }
            if (!stillActive) {
                runCatching { pfd.close() }
                cleanupHandle(h)
                return ConnectOutcome(started = false, fatal = true)
            }

            val fd = try {
                pfd.detachFd()
            } catch (t: Throwable) {
                runCatching { pfd.close() }
                throw TunEstablishException(
                    "Unable to detach VPN interface: ${t.message ?: t.javaClass.simpleName}"
                )
            }
            // StartTun takes ownership of fd on every return path.
            try {
                h.startTun(fd.toLong(), VPN_MTU.toLong())
            } catch (t: Throwable) {
                throw TunEstablishException(
                    "Unable to start VPN data plane: ${t.message ?: t.javaClass.simpleName}"
                )
            }

            val connected = synchronized(lock) {
                if (handle === h && desiredRunning && sessionGeneration == generation) {
                    phase = "connected"
                    lastError = ""
                    true
                } else {
                    false
                }
            }
            if (!connected) {
                cleanupHandle(h)
                return ConnectOutcome(started = false, fatal = true)
            }
            refreshSnapshot()
            return ConnectOutcome(started = true, fatal = false)
        } catch (t: CancellationException) {
            cleanupHandle(h)
            throw t
        } catch (t: Throwable) {
            val owned = synchronized(lock) {
                handle === h && desiredRunning && sessionGeneration == generation
            }
            cleanupHandle(h)
            if (!owned) {
                return ConnectOutcome(started = false, fatal = true)
            }
            val message = t.message ?: t.javaClass.simpleName
            if (t is TunEstablishException) {
                val fatal = !store.settings.value.autoReconnect
                setFailure(generation, message, fatal = fatal)
                return ConnectOutcome(started = false, fatal = fatal)
            }
            setFailure(generation, "Connect failed: $message", fatal = false)
            return ConnectOutcome(started = false, fatal = false)
        }
    }

    private fun cleanupHandle(h: Handle) {
        val owned = synchronized(lock) {
            if (handle === h) {
                handle = null
                true
            } else {
                false
            }
        }
        // If another owner already detached this handle (stop/restart), it is
        // responsible for tearing it down.
        if (!owned) return
        runCatching { h.stopLocalListener() }
        runCatching { h.stop() }
        runCatching { h.close() }
    }

    private fun setFailure(generation: Long, message: String, fatal: Boolean) {
        val clean = if (message.length > 512) message.take(512) + "..." else message
        synchronized(lock) {
            if (generation != sessionGeneration) return
            if (handle == null || fatal) phase = "error"
            lastError = clean
        }
        refreshSnapshot()
    }

    private fun refreshSnapshot() {
        val h: Handle?
        val currentPhase: String
        val currentError: String
        synchronized(lock) {
            h = handle
            currentPhase = phase
            currentError = lastError
        }

        if (h == null) {
            val next = _snapshot.value.copy(
                phase = currentPhase,
                error = currentError,
                domain = store.settings.value.domain,
                configured = false,
                vpnActive = false,
                connectedAt = "",
                uptimeMs = 0,
                queriesQueued = 0,
                queriesAttempted = 0,
                responsesReceived = 0,
                exchangeErrors = 0,
                timeouts = 0,
                queueDropped = 0,
                responseDropped = 0,
                bytesQuery = 0,
                bytesResponse = 0,
                lastRttMs = 0.0,
                avgRttMs = 0.0,
                pacerIntervalMs = 0.0,
                maxInFlight = 0,
                activeStreams = 0,
                activeConnections = 0,
                resolvers = emptyList(),
                logs = emptyList()
            )
            synchronized(lock) {
                if (handle == null) {
                    _snapshot.value = next.copy(phase = phase, error = lastError)
                }
            }
            return
        }

        val stateObj = runCatching { JSONObject(h.state()) }.getOrNull()
        val statsObj = runCatching { JSONObject(h.statsJSON()) }.getOrNull()
        val healthObj = runCatching { JSONObject(h.resolverHealthJSON()) }.getOrNull()
        val logsArr = runCatching { JSONArray(h.logsJSON()) }.getOrNull()

        val statePhase = stateObj?.optString("state", "") ?: ""
        val vpnActive = stateObj?.optBoolean("vpnActive", false) ?: false
        val effectivePhase = when {
            statePhase == "connected" && !vpnActive -> "connecting"
            statePhase.isNotEmpty() -> statePhase
            else -> currentPhase
        }
        val errorMsg = when {
            stateObj != null && stateObj.optString("error", "").isNotEmpty() -> stateObj.optString("error", "")
            effectivePhase == "error" -> currentError
            else -> ""
        }

        val resolvers = mutableListOf<ResolverSnapshot>()
        val resolverArr = healthObj?.optJSONArray("resolvers")
        if (resolverArr != null) {
            for (i in 0 until resolverArr.length()) {
                val o = resolverArr.optJSONObject(i) ?: continue
                resolvers.add(
                    ResolverSnapshot(
                        address = o.optString("address", ""),
                        successes = o.optLong("successes", 0L),
                        failures = o.optLong("failures", 0L),
                        timeouts = o.optLong("timeouts", 0L),
                        consecutiveErrors = o.optLong("consecutiveErrors", 0L),
                        successRate = o.optDouble("successRate", 0.0),
                        lastRttMs = o.optDouble("lastRttMs", 0.0),
                        avgRttMs = o.optDouble("avgRttMs", 0.0),
                        cooldownMs = o.optLong("cooldownMs", 0L)
                    )
                )
            }
        }

        val logs = mutableListOf<LogSnapshot>()
        if (logsArr != null) {
            for (i in 0 until logsArr.length()) {
                val o = logsArr.optJSONObject(i) ?: continue
                logs.add(
                    LogSnapshot(
                        time = o.optString("time", ""),
                        level = o.optString("level", ""),
                        message = o.optString("message", "")
                    )
                )
            }
        }

        val next = TunnelSnapshot(
            phase = effectivePhase,
            error = errorMsg,
            domain = stateObj?.optString("domain", "") ?: store.settings.value.domain,
            configured = stateObj?.optBoolean("configured", false) ?: false,
            vpnActive = vpnActive,
            connectedAt = stateObj?.optString("connectedAt", "") ?: "",
            uptimeMs = statsObj?.optLong("uptimeMs", 0L) ?: 0L,
            queriesQueued = statsObj?.optLong("queriesQueued", 0L) ?: 0L,
            queriesAttempted = statsObj?.optLong("queriesAttempted", 0L) ?: 0L,
            responsesReceived = statsObj?.optLong("responsesReceived", 0L) ?: 0L,
            exchangeErrors = statsObj?.optLong("exchangeErrors", 0L) ?: 0L,
            timeouts = statsObj?.optLong("timeouts", 0L) ?: 0L,
            queueDropped = statsObj?.optLong("queueDropped", 0L) ?: 0L,
            responseDropped = statsObj?.optLong("responseDropped", 0L) ?: 0L,
            bytesQuery = statsObj?.optLong("bytesQuery", 0L) ?: 0L,
            bytesResponse = statsObj?.optLong("bytesResponse", 0L) ?: 0L,
            lastRttMs = statsObj?.optDouble("lastRttMs", 0.0) ?: 0.0,
            avgRttMs = statsObj?.optDouble("avgRttMs", 0.0) ?: 0.0,
            pacerIntervalMs = statsObj?.optDouble("pacerIntervalMs", 0.0) ?: 0.0,
            maxInFlight = statsObj?.optLong("maxInFlight", 0L) ?: 0L,
            activeStreams = statsObj?.optLong("activeStreams", 0L) ?: 0L,
            activeConnections = statsObj?.optLong("activeConnections", 0L) ?: 0L,
            resolvers = resolvers,
            logs = logs
        )
        synchronized(lock) {
            if (handle === h) {
                _snapshot.value = next
            }
        }
    }
}
