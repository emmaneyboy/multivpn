package com.example.dnstt.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import com.example.dnstt.MainActivity
import com.example.dnstt.R
import com.example.dnstt.tunnel.TunnelManager

/**
 * Android-owned foreground lifecycle host for the Go tunnel engine.
 *
 * This class intentionally does not call [VpnService.Builder.establish]: the
 * current release exposes the tunnel through a loopback TCP forwarder (proxy
 * mode) because no userspace TCP/IP stack is bundled. Adding a TUN data plane
 * belongs here in the Android layer, with the file descriptor handed to a
 * separate netstack; see docs/android.md for the design and current limits.
 */
class DnsttVpnService : VpnService() {
    override fun onCreate() {
        super.onCreate()
        TunnelManager.init(applicationContext)
        createNotificationChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        TunnelManager.init(applicationContext)
        val notification = buildNotification()
        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
        } else {
            0
        }
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification, type)
        TunnelManager.startSession()
        return START_STICKY
    }

    override fun onDestroy() {
        TunnelManager.stop()
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        super.onDestroy()
    }

    override fun onRevoke() {
        TunnelManager.stop()
        stopSelf()
        super.onRevoke()
    }

    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(NotificationManager::class.java)
            val channel = NotificationChannel(
                CHANNEL_ID,
                "dnstt tunnel",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "Keeps the dnstt local tunnel forwarder running"
                setShowBadge(false)
            }
            nm.createNotificationChannel(channel)
        }
    }

    private fun buildNotification(): Notification {
        val launch = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val pending = PendingIntent.getActivity(
            this,
            0,
            launch,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_stat_tunnel)
            .setContentTitle("dnstt tunnel")
            .setContentText("Local tunnel forwarder is active")
            .setContentIntent(pending)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .build()
    }

    companion object {
        private const val CHANNEL_ID = "dnstt_tunnel"
        private const val NOTIFICATION_ID = 2001
    }
}
