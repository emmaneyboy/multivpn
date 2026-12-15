package com.multvpn.vpn

import android.app.VpnService
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.util.Log
import java.net.NetworkInterface
import java.util.Collections
import java.util.List

/**
 * MultiVPN VpnService - Handles TUN device creation and traffic routing.
 * This service runs in the foreground and processes all app traffic.
 */
class MultVPNVpnService : VpnService() {

    private var vpnBuilder: VpnService.Builder? = null
    private var tunnelInterface: android.net.VpnInterface? = null
    private var keepAliveRunnable: Runnable? = null

    private val tag = "MultVPNVpnService"

    override fun onCreate() {
        super.onCreate()
        Log.d(tag, "VpnService onCreate")
        startForegroundService(
            android.content.Intent(this, MultVPNVpnService::class.java).apply {
                setAction("com.multvpn.vpn.START")
            }
        )
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val action = intent?.action ?: ""

        when (action) {
            "com.multvpn.vpn.START" -> {
                startVPN()
            }
            else -> {
                // Default: start the VPN
                startVPN()
            }
        }

        return START_STICKY
    }

    private fun startVPN() {
        // Build the VPN interface
        vpnBuilder = VpnService.Builder()
            .setSession("multvpn-session")
            .addDisallowedApplication("*") // Initially disallow all apps
            .addAllowedApplication("com.android.phone") // Allow system apps
            .setMtu(1420) // Set MTU to accommodate VPN overhead
            .setServerAddress("10.192.0.1", 10808) // Local SOCKS5 proxy

        try {
            tunnelInterface = vpnBuilder.build()
            tunnelInterface?.let { iface ->
                // Configure the TUN interface
                iface.addAddress("10.0.0.2", 24)
                iface.addRoute("0.0.0.0", 0) // Route all traffic through VPN
                iface.addRoute("::", 0) // IPv6 route

                // Start keep-alive
                startKeepAlive()

                Log.d(tag, "VPN interface established: ${iface.name}")
            }
        } catch (e: Exception) {
            Log.e(tag, "Failed to build VPN: ", e)
            stopSelf()
        }
    }

    private fun startKeepAlive() {
        keepAliveRunnable = object : Runnable() {
            override fun run() {
                // Send keep-alive packet through the VPN
                tunnelInterface?.run {
                    // In a real implementation, this would send a keep-alive
                    // packet or probe the forward target
                    post(this, 30_000) // 30 seconds
                }
                postDelayed(this, 30_000)
            }
        }
        post(keepAliveRunnable)
    }

    override fun onDestroy() {
        super.onDestroy()
        Log.d(tag, "VpnService onDestroy")
        removeCallbacks(keepAliveRunnable)
        tunnelInterface?.let { iface ->
            iface.stop()
        }
        vpnBuilder = null
        tunnelInterface = null
    }

    /**
     * Add an application to the disallowed list (bypassed).
     * @param packageName The package name of the app to bypass
     */
    fun addDisallowedApplication(packageName: String) {
        vpnBuilder?.addDisallowedApplication(packageName)
    }

    /**
     * Add an application to the allowed list.
     * @param packageName The package name of the app to allow
     */
    fun addAllowedApplication(packageName: String) {
        vpnBuilder?.addAllowedApplication(packageName)
    }

    /**
     * Get the current VPN interface address.
     * @return The VPN interface address or null if not connected
     */
    fun getVpnAddress(): String? {
        tunnelInterface?.let { iface ->
            iface.addresses?.firstOrNull()?.address ?? null
        }
        return null
    }

    /**
     * Check if the VPN is currently established.
     * @return True if VPN is active
     */
    fun isVpnActive(): Boolean {
        tunnelInterface?.let { iface ->
            iface.isStarted
        } ?: false
    }
}