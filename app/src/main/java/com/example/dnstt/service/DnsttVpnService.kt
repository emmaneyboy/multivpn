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
import com.example.dnstt.tunnel.TunnelManager

/**
 * Android-owned foreground [VpnService] host for the Go dnstt tunnel engine.
 *
 * When [AppSettings.routeMode] is "full" or "split", this service establishes a
 * TUN interface with the configured routes, LAN bypass, and per-app split
 * tunneling rules (always excluding this app so bootstrap DNS/DoH/DoT never
 * loops). Note: packet forwarding from the TUN fd requires a userspace TCP/IP
 * stack; the Go local TCP forwarder remains active alongside the TUN interface.
 */
class DnsttVpnService : VpnService() {
    private var vpnInterface: ParcelFileDescriptor? = null

    override fun onCreate() {
        super.onCreate()
        TunnelManager.init(applicationContext)
        createNotificationChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        TunnelManager.init(applicationContext)
        if (intent?.action == ACTION_STOP) {
            closeVpnInterface()
            TunnelManager.stop()
            ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
            stopSelf()
            return START_NOT_STICKY
        }

        val settings = TunnelManager.store.settings.value
        val modeLabel = when (settings.routeMode) {
            "full" -> "Full route"
            "split" -> "Split tunnel (${settings.splitMode})"
            else -> "Proxy mode"
        }

        val notification = buildNotification(modeLabel)
        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
        } else {
            0
        }
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification, type)

        if (settings.routeMode == "full" || settings.routeMode == "split") {
            establishVpnInterface(settings)
        } else {
            closeVpnInterface()
        }

        TunnelManager.startSession()
        return START_STICKY
    }

    override fun onDestroy() {
        closeVpnInterface()
        TunnelManager.stop()
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        super.onDestroy()
    }

    override fun onRevoke() {
        closeVpnInterface()
        TunnelManager.stop()
        stopSelf()
        super.onRevoke()
    }

    private fun establishVpnInterface(settings: AppSettings) {
        closeVpnInterface()
        try {
            val builder = Builder()
                .setSession("dnstt tunnel")
                .setMtu(1280)
                .addAddress("10.89.0.2", 32)
                .addDnsServer("1.1.1.1")

            // Always exclude this app so bootstrap DNS/DoH/DoT never loops.
            runCatching { builder.addDisallowedApplication(packageName) }

            if (settings.routeMode == "full") {
                if (settings.bypassLan) {
                    addNonLanRoutes(builder)
                } else {
                    builder.addRoute("0.0.0.0", 0)
                }
            } else {
                val apps = SettingsStore.splitEntries(settings.splitApps)
                if (settings.splitMode == "include") {
                    for (pkg in apps) {
                        if (pkg != packageName) {
                            runCatching { builder.addAllowedApplication(pkg) }
                        }
                    }
                } else {
                    for (pkg in apps) {
                        runCatching { builder.addDisallowedApplication(pkg) }
                    }
                }

                val cidrs = SettingsStore.splitEntries(settings.splitCidrs)
                if (cidrs.isNotEmpty() && settings.splitMode == "include") {
                    for (cidr in cidrs) {
                        val parts = cidr.split('/')
                        val ip = parts.getOrNull(0)?.trim()
                        val prefix = parts.getOrNull(1)?.trim()?.toIntOrNull()
                        if (!ip.isNullOrEmpty() && prefix != null && prefix in 0..32) {
                            runCatching { builder.addRoute(ip, prefix) }
                        }
                    }
                } else if (settings.bypassLan) {
                    addNonLanRoutes(builder)
                } else {
                    builder.addRoute("0.0.0.0", 0)
                }
            }

            vpnInterface = builder.establish()
        } catch (_: Throwable) {
            vpnInterface = null
        }
    }

    private fun addNonLanRoutes(builder: Builder) {
        // Public IPv4 space excluding RFC1918 / loopback / link-local ranges.
        val routes = listOf(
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
        for ((ip, prefix) in routes) {
            runCatching { builder.addRoute(ip, prefix) }
        }
    }

    private fun closeVpnInterface() {
        runCatching { vpnInterface?.close() }
        vpnInterface = null
    }

    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(NotificationManager::class.java)
            val channel = NotificationChannel(
                CHANNEL_ID,
                "dnstt tunnel",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "Keeps the dnstt tunnel running"
                setShowBadge(false)
            }
            nm.createNotificationChannel(channel)
        }
    }

    private fun buildNotification(modeLabel: String): Notification {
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
            .setContentTitle("dnstt tunnel · $modeLabel")
            .setContentText("Tunnel service is active")
            .setContentIntent(pending)
            .addAction(0, "Disconnect", stopPending)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
    }

    companion object {
        const val ACTION_STOP = "com.example.dnstt.action.STOP"
        private const val CHANNEL_ID = "dnstt_tunnel"
        private const val NOTIFICATION_ID = 2001
    }
}
