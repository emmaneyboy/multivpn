package com.multvpn.vpn

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.pm.PackageManager
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log
import androidx.core.app.NotificationCompat

class MultVPNVpnService : VpnService() {

    private var vpnBuilder: Builder? = null
    private var tunnelInterface: ParcelFileDescriptor? = null

    private val tag = "MultVPNVpnService"
    private val notificationChannelId = "multvpn_vpn"
    private val notificationId = 1

    override fun onStartCommand(
        intent: android.content.Intent?,
        flags: Int,
        startId: Int
    ): Int {
        startForeground(notificationId, createNotification())
        startVpn()
        return Service.START_STICKY
    }

    private fun startVpn() {
        val builder = Builder()
            .setSession("MultiVPN")
            .setMtu(1420)
            .addAddress("10.0.0.2", 24)
            .addRoute("0.0.0.0", 0)
            .addRoute("::", 0)

        vpnBuilder = builder
        try {
            tunnelInterface = builder.establish()
                ?: throw IllegalStateException("Android did not establish the VPN interface")
            Log.d(tag, "VPN interface established")
        } catch (e: Exception) {
            Log.e(tag, "Failed to establish VPN interface", e)
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
        }
    }

    private fun createNotification(): android.app.Notification {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val manager = getSystemService(NotificationManager::class.java)
            manager.createNotificationChannel(
                NotificationChannel(
                    notificationChannelId,
                    "VPN service",
                    NotificationManager.IMPORTANCE_LOW
                )
            )
        }

        return NotificationCompat.Builder(this, notificationChannelId)
            .setSmallIcon(android.R.drawable.stat_sys_warning)
            .setContentTitle("MultiVPN")
            .setContentText("VPN service is active")
            .setOngoing(true)
            .build()
    }

    override fun onDestroy() {
        try {
            tunnelInterface?.close()
        } catch (e: java.io.IOException) {
            Log.w(tag, "Failed to close VPN interface", e)
        } finally {
            tunnelInterface = null
            vpnBuilder = null
        }
        super.onDestroy()
    }

    fun addDisallowedApplication(packageName: String) {
        try {
            vpnBuilder?.addDisallowedApplication(packageName)
        } catch (e: PackageManager.NameNotFoundException) {
            Log.w(tag, "Cannot exclude unknown package $packageName", e)
        }
    }

    fun addAllowedApplication(packageName: String) {
        try {
            vpnBuilder?.addAllowedApplication(packageName)
        } catch (e: PackageManager.NameNotFoundException) {
            Log.w(tag, "Cannot allow unknown package $packageName", e)
        }
    }

    fun getVpnAddress(): String? =
        if (tunnelInterface != null) "10.0.0.2" else null

    fun isVpnActive(): Boolean = tunnelInterface != null
}
