package com.example.dnstt.tunnel

import android.content.Context
import com.dnsttgo.api.Api
import com.dnsttgo.api.Handle
import com.example.dnstt.data.SettingsStore
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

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
    val listenAddress: String = "",
    val configured: Boolean = false,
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
    val activeLocalConns: Long = 0,
    val resolvers: List<ResolverSnapshot> = emptyList(),
    val logs: List<LogSnapshot> = emptyList()
)

/**
 * Owns the gomobile [Handle] lifecycle for the process. The Android
 * [com.example.dnstt.service.DnsttVpnService] is the foreground-service host;
 * this object owns the Go engine, configuration, and a polling snapshot used
 * by the Compose UI.
 */
object TunnelManager {
    private const val RETRY_DELAY_MS = 5000L
    private const val POLL_INTERVAL_MS = 500L

    private var appContext: Context? = null
    lateinit var store: SettingsStore
        private set

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val lock = Any()

    private var handle: Handle? = null
    private var sessionJob: Job? = null

    @Volatile
    private var desiredRunning = false

    @Volatile
    private var phase = "stopped"

    @Volatile
    private var lastError = ""

    @Volatile
    private var listenAddress = ""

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

    /** Starts (or retries) the tunnel lifecycle from the service. */
    fun startSession() {
        synchronized(lock) {
            if (sessionJob?.isActive == true) return
            desiredRunning = true
            phase = "connecting"
            lastError = ""
            listenAddress = ""
            sessionJob = scope.launch { runLoop() }
        }
    }

    /** Stops the tunnel, local forwarder, and Go handle. Idempotent. */
    fun stop() {
        val h: Handle?
        synchronized(lock) {
            desiredRunning = false
            phase = "stopped"
            lastError = ""
            listenAddress = ""
            h = handle
            handle = null
            sessionJob?.cancel()
            sessionJob = null
        }
        if (h != null) {
            runCatching { h.stopLocalListener() }
            runCatching { h.stop() }
            runCatching { h.close() }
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

    private suspend fun runLoop() {
        while (kotlinx.coroutines.currentCoroutineContext().isActive && desiredRunning) {
            val outcome = connectOnce()
            if (outcome.started) {
                try {
                    awaitCancellation()
                } catch (e: CancellationException) {
                    return
                }
            }
            if (outcome.fatal) {
                synchronized(lock) { desiredRunning = false }
                return
            }
            if (!desiredRunning) return
            if (!store.settings.value.autoReconnect) {
                synchronized(lock) { desiredRunning = false }
                return
            }
            delay(RETRY_DELAY_MS)
        }
    }

    private fun connectOnce(): ConnectOutcome {
        val settings = store.settings.value
        val h = try {
            Api.newHandle()
        } catch (t: Throwable) {
            setFailure("Unable to create native handle: ${t.message ?: t.javaClass.simpleName}", fatal = true)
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
            h.setAuth(
                settings.authMode.trim().ifEmpty { "none" },
                settings.username.trim(),
                settings.password,
                settings.authToken,
                settings.clientKey.trim()
            )
        } catch (t: Throwable) {
            runCatching { h.close() }
            setFailure(t.message ?: "Invalid configuration", fatal = true)
            return ConnectOutcome(started = false, fatal = true)
        }

        synchronized(lock) {
            if (!desiredRunning) {
                runCatching { h.close() }
                return ConnectOutcome(started = false, fatal = true)
            }
            handle = h
            phase = "connecting"
            lastError = ""
        }

        try {
            // Handshake is blocking network I/O; this runs on Dispatchers.Default.
            h.start()
            val port = settings.listenPort.coerceIn(1024, 65535)
            val addr = h.startLocalListener("127.0.0.1:$port")
            val connected = synchronized(lock) {
                if (handle === h && desiredRunning) {
                    listenAddress = addr
                    phase = "connected"
                    true
                } else {
                    false
                }
            }
            if (!connected) {
                runCatching { h.stopLocalListener() }
                runCatching { h.stop() }
                runCatching { h.close() }
                return ConnectOutcome(started = false, fatal = true)
            }
            refreshSnapshot()
            return ConnectOutcome(started = true, fatal = false)
        } catch (t: Throwable) {
            synchronized(lock) {
                if (handle === h) {
                    handle = null
                    listenAddress = ""
                }
            }
            runCatching { h.stop() }
            runCatching { h.close() }
            if (desiredRunning) {
                setFailure("Connect failed: ${t.message ?: t.javaClass.simpleName}", fatal = false)
            }
            return ConnectOutcome(started = false, fatal = false)
        }
    }

    private fun setFailure(message: String, fatal: Boolean) {
        val clean = if (message.length > 512) message.take(512) + "..." else message
        synchronized(lock) {
            if (handle == null || fatal) phase = "error"
            lastError = clean
        }
        refreshSnapshot()
    }

    private fun refreshSnapshot() {
        val h: Handle?
        val currentPhase: String
        val currentError: String
        val addr: String
        synchronized(lock) {
            h = handle
            currentPhase = phase
            currentError = lastError
            addr = listenAddress
        }

        if (h == null) {
            _snapshot.value = _snapshot.value.copy(
                phase = currentPhase,
                error = currentError,
                listenAddress = "",
                domain = store.settings.value.domain,
                configured = false,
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
                activeLocalConns = 0,
                resolvers = emptyList()
            )
            return
        }

        val stateObj = runCatching { JSONObject(h.state()) }.getOrNull()
        val statsObj = runCatching { JSONObject(h.statsJSON()) }.getOrNull()
        val healthObj = runCatching { JSONObject(h.resolverHealthJSON()) }.getOrNull()
        val logsArr = runCatching { JSONArray(h.logsJSON()) }.getOrNull()

        val statePhase = stateObj?.optString("state", "") ?: ""
        val effectivePhase = when {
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

        _snapshot.value = TunnelSnapshot(
            phase = effectivePhase,
            error = errorMsg,
            domain = stateObj?.optString("domain", "") ?: store.settings.value.domain,
            listenAddress = addr,
            configured = stateObj?.optBoolean("configured", false) ?: false,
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
            activeLocalConns = statsObj?.optLong("activeLocalConns", 0L) ?: 0L,
            resolvers = resolvers,
            logs = logs
        )
    }
}
