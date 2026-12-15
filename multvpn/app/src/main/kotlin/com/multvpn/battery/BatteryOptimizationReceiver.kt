package com.multvpn.battery

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * Receives battery-related broadcasts declared in AndroidManifest.xml.
 * The VPN service runs in the foreground (START_STICKY), so there is
 * nothing to restart here; the receiver exists so the manifest entry
 * resolves to a real class.
 */
class BatteryOptimizationReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context?, intent: Intent?) {
        // No-op: foreground VPN service persists across power-save changes.
    }
}
