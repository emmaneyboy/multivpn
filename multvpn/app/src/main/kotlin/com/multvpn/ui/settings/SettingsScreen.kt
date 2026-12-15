package com.multvpn.ui.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import com.multvpn.battery.BatteryOptimizationHelper

@Composable
fun SettingsScreen(
    isVisible: Boolean,
    onClose: () -> Unit,
    onRestoreDefaults: () -> Unit,
    vpnActive: Boolean,
    onToggleBatteryOptimization: () -> Unit,
    keepAliveSec: Int,
    onKeepAliveChanged: (Int) -> Unit,
    selectedTheme: String,
    onThemeChanged: (String) -> Unit
) {
    if (!isVisible) return

    val context = LocalContext.current
    Column(
        modifier = Modifier.fillMaxSize().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text("Settings", style = MaterialTheme.typography.titleLarge)
            OutlinedButton(onClick = onClose) { Text("Close") }
        }
        BatteryOptimizationCard(
            isIgnoring = BatteryOptimizationHelper.isIgnoringBatteryOptimizations(context),
            onToggle = onToggleBatteryOptimization
        )
        KeepAliveConfigCard(keepAliveSec, onKeepAliveChanged)
        ThemeSelectionCard(selectedTheme, onThemeChanged)
        RestoreDefaultsCard(onRestoreDefaults)
        VpnStatusCard(vpnActive)
        LiveLogsCard()
    }
}

@Composable
fun BatteryOptimizationCard(isIgnoring: Boolean, onToggle: () -> Unit) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = 2.dp
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column {
                Text("Battery optimization", style = MaterialTheme.typography.titleSmall)
                Text(
                    if (isIgnoring) "Ignoring optimizations" else "Optimized",
                    style = MaterialTheme.typography.bodySmall
                )
            }
            Button(onClick = onToggle) { Text("Open settings") }
        }
    }
}

@Composable
fun KeepAliveConfigCard(
    keepAliveSec: Int,
    onKeepAliveChanged: (Int) -> Unit
) {
    var keepAliveText by remember(keepAliveSec) {
        mutableStateOf(keepAliveSec.toString())
    }

    Surface(
        modifier = Modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = 2.dp
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text("Keep-alive interval", style = MaterialTheme.typography.titleSmall)
            OutlinedTextField(
                value = keepAliveText,
                onValueChange = { value ->
                    keepAliveText = value
                    value.toIntOrNull()?.let(onKeepAliveChanged)
                },
                label = { Text("Seconds") }
            )
            Text("Forward target: 127.0.0.1:7300 (udpgw)")
        }
    }
}

@Composable
fun ThemeSelectionCard(selectedTheme: String, onThemeChanged: (String) -> Unit) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Text("Appearance", style = MaterialTheme.typography.titleSmall)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("light", "dark", "system").forEach { mode ->
                ThemeModeButton(
                    mode = mode,
                    isSelected = selectedTheme == mode,
                    onSelect = { onThemeChanged(mode) }
                )
            }
        }
    }
}

@Composable
fun ThemeModeButton(mode: String, isSelected: Boolean, onSelect: () -> Unit) {
    if (isSelected) {
        Button(onClick = onSelect) { Text(mode.replaceFirstChar { it.uppercase() }) }
    } else {
        OutlinedButton(onClick = onSelect) { Text(mode.replaceFirstChar { it.uppercase() }) }
    }
}

@Composable
fun RestoreDefaultsCard(onRestore: () -> Unit) {
    OutlinedButton(onClick = onRestore, modifier = Modifier.fillMaxWidth()) {
        Text("Restore default settings")
    }
}

@Composable
fun VpnStatusCard(vpnActive: Boolean) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = 2.dp
    ) {
        Text(
            text = if (vpnActive) "VPN Active" else "VPN Disconnected",
            modifier = Modifier.padding(12.dp),
            color = if (vpnActive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.error
        )
    }
}

@Composable
fun LiveLogsCard() {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = 2.dp
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text("Live Logs", style = MaterialTheme.typography.titleSmall)
            Text("23 log entries · Filter: All · Pause/Clear")
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = {}) { Text("Pause") }
                OutlinedButton(onClick = {}) { Text("Clear") }
                OutlinedButton(onClick = {}) { Text("Export") }
            }
        }
    }
}
