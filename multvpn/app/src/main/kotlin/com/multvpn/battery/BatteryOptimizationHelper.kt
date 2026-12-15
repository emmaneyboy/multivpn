package com.multvpn.battery

import android.app.Activity
import android.app.AlertDialog
import android.content.Context
import android.content.Intent
import android.os.PowerManager
import android.provider.Settings
import androidx.core.content.ContextCompat
import com.multvpn.R

/**
 * Battery optimization helper for VPN services.
 * Checks if the app is ignoring battery optimizations and provides
 * a one-tap button to open the settings.
 */
object BatteryOptimizationHelper {

/**
 * Check if the app is ignoring battery optimizations.
 * @param context Application context
 * @return True if battery optimizations are being ignored
 */
fun isIgnoringBatteryOptimizations(context: Context): Boolean {
    val pm = context.getSystemService(Context.POWER_SERVICE) as PowerManager
    val packageName = context.packageName
    return pm.isIgnoringBatteryOptimizations(packageName)
}

/**
 * Show a dialog to open battery optimization settings.
 * @param activity The activity to show the dialog from
 * @param confirmationListener Listener when the user clicks the button
 */
fun openBatteryOptimizationSettings(activity: Activity, confirmationListener: ((Boolean) -> Unit)? = null) {
    val packageName = activity.packageName
    val pm = activity.getSystemService(Context.POWER_SERVICE) as PowerManager

    val isIgnoring = pm.isIgnoringBatteryOptimizations(packageName)

    val message = if (isIgnoring) {
        "MultiVPN is currently ignoring battery optimizations.\n\n" +
        "This may affect VPN connectivity when the screen is off. " +
        "Tap OK to open battery optimization settings and change this."
    } else {
        "MultiVPN is currently optimized for battery savings.\n\n" +
        "Tap OK to open battery optimization settings and modify these settings."
    }

    val dialog = AlertDialog.Builder(activity)
        .setTitle("Battery Optimization Settings")
        .setMessage(message)
        .setPositiveButton("Open Settings") { _, _ ->
            // Open battery optimization settings
            activity.startActivity(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS))

            if (confirmationListener != null) {
                confirmationListener(true)
            }
        }
        .setNegativeButton("Cancel") { _, _ ->
            if (confirmationListener != null) {
                confirmationListener(false)
            }
        }
        .create()

    dialog.show()
}

/**
 * Create a foreground VpnService notification.
 * This keeps the VPN service running even when the app is in the background.
 * @param context Application context
 * @param vpnActive Whether the VPN is currently active
 * @return The notification builder
 */
fun createVpnForegroundNotification(context: Context, vpnActive: Boolean): android.app.Notification {
    val builder = android.app.Notification.Builder(context, "multvpn_channel")
        .setSmallIcon(android.R.drawable.ic_menu_add)
        .setContentTitle("MultiVPN")
        .setContentText(if (vpnActive) "VPN active" else "VPN disconnected")
        .setColor(materialThemeColor(context))
        .setOngoing(true)
        .setPriority(android.app.Notification.PRIORITY_HIGH)

    return builder.build()
}

/**
 * Get the Material 3 colors from the context.
 * This is a simplified helper - in a real app, use proper theming.
 * @param context Context
 * @return MaterialTheme colors
 */
private fun materialThemeColor(context: Context): Int =
    ContextCompat.getColor(context, R.color.primary_color)

/**
 * Check if we should show the battery optimization explanation.
 * @param context Application context
 * @return True if the explanation should be shown
 */
fun shouldShowBatteryOptimizationExplanation(context: Context): Boolean {
    val prefs = context.getSharedPreferences("multvpn_battery_prefs", Context.MODE_PRIVATE)
    val shown = prefs.getBoolean("battery_explanation_shown", false)
    if (!shown) {
        prefs.edit().putBoolean("battery_explanation_shown", true).apply()
        return true
    }
    return false
}
}