package com.example.dnstt.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import com.example.dnstt.MainActivity
import com.example.dnstt.R
import com.example.dnstt.data.AppSettings
import com.example.dnstt.data.SettingsStore
import com.example.dnstt.tunnel.TunOpener
import com.example.dnstt.tunnel.TunnelManager
import com.example.dnstt.tunnel.TunnelSnapshot
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch
import java.net.InetAddress

/**
 * Android-owned foreground [VpnService] and TUN provider for the dnstt engine.
 *
 * The service starts foreground immediately, hands the dnstt handshake to
 * [TunnelManager], and only calls [Builder.establish] after the tunnel session
 * is connected. The detached TUN descriptor is passed to the Go data plane,
 * which carries TCP connections as SOCKS5 CONNECT streams through the tunnel
 * and answers DNS queries via the configured recursive resolvers. The service
 * always excludes its own package from the VPN so resolver bootstrap traffic
 * cannot loop back into the TUN.
 */
class DnsttVpnService : VpnService(), TunOpener {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var foregroundStarted = false
    private var lastNotificationKey = ""

    override fun onCreate() {
        super.onCreate()
        TunnelManager.init(applicationContext)
        createNotificationChannel()
        scope.launch {
            TunnelManager.snapshot.collect { snapshot ->
                updateNotification(snapshot)
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        TunnelManager.init(applicationContext)
        if (intent?.action == ACTION_STOP) {
            stopVpn()
            return START_NOT_STICKY
        }

        val settings = TunnelManager.store.settings.value
        val snapshot = TunnelManager.snapshot.value
        // A repeated start command while already connected (for example a
        // duplicate start request) must not regress the notification to
        // "connecting"; only an actual connection transition should do that.
        val active = snapshot.phase == "connected" && snapshot.vpnActive
        val initialPhase = if (active) "connected" else "connecting"
        startForegroundWithNotification(
            buildNotification(
                phaseTitle(initialPhase, settings),
                if (active) {
                    notificationText("connected", snapshot, settings)
                } else {
                    "Starting dnstt tunnel"
                }
            )
        )
        TunnelManager.startSession(this)
        return START_STICKY
    }

    override fun onDestroy() {
        scope.cancel()
        TunnelManager.stop()
        stopForegroundCompat()
        super.onDestroy()
    }

    override fun onRevoke() {
        TunnelManager.stop()
        stopForegroundCompat()
        stopSelf()
        super.onRevoke()
    }

    private fun stopVpn() {
        TunnelManager.stop()
        stopForegroundCompat()
        stopSelf()
    }

    /**
     * Called on the main thread by [TunnelManager] only after the handshake
     * succeeds. Returns a ParcelFileDescriptor whose descriptor is detached and
     * handed to Go; on any late failure the Go handle closes the descriptor.
     */
    override fun establishTun(settings: AppSettings): ParcelFileDescriptor? {
        val builder = Builder()
            .setSession("dnstt VPN")
            .setMtu(TunnelManager.VPN_MTU)
            .setBlocking(false)
            .addAddress(VIRTUAL_IPV4, 32)
            .addAddress(VIRTUAL_IPV6, 128)
            .addDnsServer(VIRTUAL_DNS_V4)
            .addDnsServer(VIRTUAL_DNS_V6)

        // VpnService.Builder forbids mixing allowed and disallowed app lists.
        // In include mode the allowed list already excludes every other app
        // (including this one); in every other mode explicitly disallow this
        // package so resolver bootstrap traffic uses the underlying network.
        val includeApps = if (settings.routeMode == "split" && settings.splitMode == "include") {
            resolveIncludeApps(settings)
        } else {
            emptyList()
        }
        if (includeApps.isNotEmpty()) {
            for (pkg in includeApps) {
                builder.addAllowedApplication(pkg)
            }
        } else {
            builder.addDisallowedApplication(packageName)
            if (settings.routeMode == "split" && settings.splitMode != "include") {
                for (pkg in resolveExcludeApps(settings)) {
                    builder.addDisallowedApplication(pkg)
                }
            }
        }

        // Always route the virtual DNS servers into the TUN, even when split
        // routing excludes private address space.
        builder.addRoute(VIRTUAL_DNS_V4, 32)
        builder.addRoute(VIRTUAL_DNS_V6, 128)

        if (settings.routeMode == "split") {
            val cidrs = SettingsStore.splitEntries(settings.splitCidrs)
            if (cidrs.isNotEmpty()) {
                for (raw in cidrs) {
                    val (address, prefix) = parseCidr(raw)
                        ?: throw IllegalArgumentException("Invalid split route CIDR: $raw")
                    builder.addRoute(address, prefix)
                }
            } else {
                addRoutes(builder, settings.bypassLan)
            }
        } else {
            addRoutes(builder, settings.bypassLan)
        }

        return builder.establish()
    }

    private fun resolveIncludeApps(settings: AppSettings): List<String> {
        val rawApps = SettingsStore.splitEntries(settings.splitApps)
        if (rawApps.isEmpty()) return emptyList()
        val installed = rawApps.filter { it != packageName && isPackageInstalled(it) }
        if (installed.isEmpty()) {
            throw IllegalArgumentException("None of the selected split-tunnel apps are installed")
        }
        return installed
    }

    private fun resolveExcludeApps(settings: AppSettings): List<String> =
        SettingsStore.splitEntries(settings.splitApps)
            .filter { it != packageName && isPackageInstalled(it) }

    private fun isPackageInstalled(pkg: String): Boolean {
        if (pkg.isBlank()) return false
        return try {
            packageManager.getPackageInfo(pkg, 0)
            true
        } catch (_: Throwable) {
            false
        }
    }

    private fun addRoutes(builder: Builder, bypassLan: Boolean) {
        if (!bypassLan) {
            builder.addRoute("0.0.0.0", 0)
            builder.addRoute("::", 0)
            return
        }
        for ((ip, prefix) in NON_LAN_IPV4_ROUTES) {
            builder.addRoute(ip, prefix)
        }
        // Global unicast IPv6; link-local, ULA and multicast stay local.
        builder.addRoute("2000::", 3)
    }

    private fun parseCidr(raw: String): Pair<String, Int>? {
        val value = raw.trim()
        val slash = value.indexOf('/')
        if (slash <= 0 || slash != value.lastIndexOf('/')) return null
        val address = value.substring(0, slash).trim()
        val prefix = value.substring(slash + 1).trim().toIntOrNull() ?: return null
        if (address.isEmpty()) return null
        if (address.contains(':')) {
            val validChars = address.all { ch ->
                ch in '0'..'9' || ch == ':' || ch == '.' ||
                    ch in 'a'..'f' || ch in 'A'..'F'
            }
            if (!validChars) return null
            // A string containing ':' is parsed as an IPv6 literal and never
            // triggers a DNS lookup on the main thread.
            val parsed = runCatching { InetAddress.getByName(address) }.getOrNull() ?: return null
            if (parsed.address.size != 16 || prefix !in 0..128) return null
            return (parsed.hostAddress ?: return null) to prefix
        }
        // Parse dotted-quad IPv4 ourselves so this never triggers a DNS lookup
        // on the main thread and normalizes any leading zeros.
        val parts = address.split('.')
        if (parts.size != 4) return null
        val octets = IntArray(4)
        for (i in parts.indices) {
            val part = parts[i]
            if (part.isEmpty() || part.length > 3) return null
            if (!part.all { it in '0'..'9' }) return null
            val n = part.toIntOrNull() ?: return null
            if (n !in 0..255) return null
            octets[i] = n
        }
        if (prefix !in 0..32) return null
        return "${octets[0]}.${octets[1]}.${octets[2]}.${octets[3]}" to prefix
    }

    private fun startForegroundWithNotification(notification: Notification) {
        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
        } else {
            0
        }
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification, type)
        foregroundStarted = true
        lastNotificationKey = "${notification.extras.getCharSequence(Notification.EXTRA_TITLE)}|" +
            "${notification.extras.getCharSequence(Notification.EXTRA_TEXT)}"
    }

    private fun updateNotification(snapshot: TunnelSnapshot) {
        if (!foregroundStarted) return
        val settings = TunnelManager.store.settings.value
        val title = phaseTitle(snapshot.phase, settings)
        val text = notificationText(snapshot.phase, snapshot, settings)
        val key = "$title|$text"
        if (key == lastNotificationKey) return
        lastNotificationKey = key
        val manager = getSystemService(NotificationManager::class.java)
        runCatching { manager.notify(NOTIFICATION_ID, buildNotification(title, text)) }
    }

    private fun notificationText(
        phase: String,
        snapshot: TunnelSnapshot,
        settings: AppSettings
    ): String = when (phase) {
        "connected" -> {
            val mode = if (settings.routeMode == "split") "Split tunnel" else "Full-device VPN"
            "$mode active${if (snapshot.domain.isNotBlank()) " · ${snapshot.domain}" else ""}"
        }
        "connecting" -> "Establishing dnstt tunnel and VPN interface"
        "error" -> snapshot.error.ifBlank { "Connection failed" }
        else -> "Disconnected"
    }

    private fun phaseTitle(phase: String, settings: AppSettings): String = when (phase) {
        "connected" -> if (settings.routeMode == "split") "dnstt split tunnel" else "dnstt VPN connected"
        "connecting" -> "dnstt VPN connecting"
        "error" -> "dnstt VPN error"
        else -> "dnstt VPN"
    }

    private fun stopForegroundCompat() {
        foregroundStarted = false
        runCatching {
            ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        }
    }

    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(NotificationManager::class.java)
            val channel = NotificationChannel(
                CHANNEL_ID,
                "VPN connection",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "Shows when the dnstt VPN tunnel is active"
                setShowBadge(false)
            }
            nm.createNotificationChannel(channel)
        }
    }

    private fun buildNotification(title: String, text: String): Notification {
        val launch = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val pending = PendingIntent.getActivity(
            this,
            0,
            launch,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val stopIntent = Intent(this, DnsttVpnService::class.java).apply {
            action = ACTION_STOP
        }
        val stopPending = PendingIntent.getService(
            this,
            1,
            stopIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_stat_tunnel)
            .setContentTitle(title)
            .setContentText(text)
            .setContentIntent(pending)
            .addAction(0, "Disconnect", stopPending)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
    }

    companion object {
        const val ACTION_STOP = "com.example.dnstt.action.STOP"
        private const val CHANNEL_ID = "dnstt_tunnel"
        private const val NOTIFICATION_ID = 2001

        private const val VIRTUAL_IPV4 = "10.89.0.2"
        private const val VIRTUAL_DNS_V4 = "10.89.0.1"
        private const val VIRTUAL_IPV6 = "fd00:2::2"
        private const val VIRTUAL_DNS_V6 = "fd00:2::1"

        // Public IPv4 space excluding RFC1918, loopback, link-local, and
        // multicast ranges.
        private val NON_LAN_IPV4_ROUTES = listOf(
            "1.0.0.0" to 8,
            "2.0.0.0" to 7,
            "4.0.0.0" to 6,
            "8.0.0.0" to 7,
            "11.0.0.0" to 8,
            "12.0.0.0" to 6,
            "16.0.0.0" to 4,
            "32.0.0.0" to 3,
            "64.0.0.0" to 2,
            "128.0.0.0" to 3,
            "160.0.0.0" to 5,
            "168.0.0.0" to 6,
            "172.0.0.0" to 12,
            "172.32.0.0" to 11,
            "172.64.0.0" to 10,
            "172.128.0.0" to 9,
            "173.0.0.0" to 8,
            "174.0.0.0" to 7,
            "176.0.0.0" to 4,
            "192.0.0.0" to 9,
            "192.128.0.0" to 11,
            "192.160.0.0" to 13,
            "192.169.0.0" to 16,
            "192.170.0.0" to 15,
            "192.172.0.0" to 14,
            "192.176.0.0" to 12,
            "192.192.0.0" to 10,
            "193.0.0.0" to 8,
            "194.0.0.0" to 7,
            "196.0.0.0" to 6,
            "200.0.0.0" to 5,
            "208.0.0.0" to 4
        )
    }
}
