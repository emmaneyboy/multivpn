package com.multvpn.ui.settings

import androidx.compose.foundation.Button
import androidx.compose.foundation.layout.Arrangement.Align
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberAndSave
import androidx.compose.material3.ArrowBack
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.outlinedTextField
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import com.multvpn.R
import com.multvpn.battery.BatteryOptimizationHelper
import com.multvpn.model.CloneHealth
import com.multvpn.model.CloneStatus
import com.multvpn.ui.common.ConfirmationDialog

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
    Surface(
        modifier = Modifier.fillMaxSize(),
        color = MaterialTheme.colorScheme.background
    ) {
        Column(
            modifier = Modifier.fillMaxSize(),
            verticalArrangement = Arrangement.Top,
            horizontalAlignment = androidx.compose.foundation.layout.HorizontalAlignment.Start
        ) {
            // Header
            AppHeader(
                title = "Settings",
                onBack = { onClose() }
            )

            // Scrollable content - using a Column with fillMaxHeight
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .fillMaxHeight(0.9f)
                    .padding(16.dp),
                color = MaterialTheme.colorScheme.surface
            ) {
                Column(
                    modifier = Modifier.fillMaxHeight(),
                    verticalArrangement = Arrangement.SpaceEvenly,
                    horizontalAlignment = Alignment.Start
                ) {
                    // Battery optimization
                    BatteryOptimizationCard(
                        isIgnoring = BatteryOptimizationHelper.isIgnoringBatteryOptimizations(
                            MaterialTheme.context ?: android.content.ContextThemeWrapper(
                                MaterialTheme.material3AppContext
                            )
                        ),
                        onToggle = { onToggleBatteryOptimization() }
                    )

                    // Keep-alive configuration
                    KeepAliveConfigCard(
                        keepAliveSec = keepAliveSec,
                        onKeepAliveChanged = { onKeepAliveChanged(it) }
                    )

                    // Theme selection
                    ThemeSelectionCard(
                        selectedTheme = selectedTheme,
                        onThemeChanged = { onThemeChanged(it) }
                    )

                    // Restore defaults
                    RestoreDefaultsCard(
                        onRestore = { onRestoreDefaults() }
                    )

                    // VPN status
                    VpnStatusCard(vpnActive = vpnActive)

                    // Live logs
                    LiveLogsCard()
                }
            }
        }
    }
}

@Composable
fun BatteryOptimizationCard(
    isIgnoring: Boolean,
    onToggle: () -> Unit
) {
    val bgColor = if (isIgnoring) {
        MaterialTheme.colorScheme.warning.copy(alpha = 0.1f)
    } else {
        MaterialTheme.colorScheme.surface
    }

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = bgColor,
        elevation = 2.dp
    ) {
        Row(
            modifier = Modifier.fillMaxSize(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Icon(
                imageVector = if (isIgnoring) Icons.Failed else Icons.Filled.Check,
                contentDescription = null,
                tint = if (isIgnoring) MaterialTheme.colorScheme.warning else MaterialTheme.colorScheme.success,
                modifier = Modifier.size(24.dp)
            )

            Text(
                text = "Battery Optimization",
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.padding(StartOffset(8.dp))
            )

            Spacer(modifier = Modifier.weight(1f))

            Text(
                text = if (isIgnoring) "Ignoring optimizations" : "Optimized",
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.padding(EndOffset(8.dp))
            )

            androidx.compose.foundation.Button(
                onClick = onToggle,
                enabled = isIgnoring // Only show if currently ignoring
            ) {
                Text(
                    text = "Open Settings",
                    style = MaterialTheme.typography.caption
                )
            }
        }
    }
}

@Composable
fun KeepAliveConfigCard(
    keepAliveSec: Int,
    onKeepAliveChanged: (Int) -> Unit
) {
    var keepAlive by remember { mutableInt(keepAliveSec) }

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = MaterialTheme.colorScheme.surface,
        elevation = 2.dp
    ) {
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.SpaceEvenly,
            horizontalAlignment = Alignment.Start
        ) {
            Text(
                text = "Keep-Alive Interval",
                style = MaterialTheme.typography.titleSmall,
                modifier = Modifier.padding(8.dp, 16.dp, 8.dp, 4.dp)
            )

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = "$keepAlive s",
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.width(80.dp)
                )

                androidx.compose.material3.OutlinedTextField(
                    value = "{keepAlive}",
                    onValueChange = { keepAlive = it },
                    label = { Text("Seconds") },
                    modifier = Modifier.weight(1f),
                    keyboardOptions = androidx.compose.ui.input.keyboard.KeyboardOptions(keyboardType = androidx.compose.ui.input.keyboard.KeyboardType.Number)
                )
            }

            Text(
                text = "Forward target: 127.0.0.1:7300 (udpgw)",
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.padding(16.dp, 4.dp, 8.dp, 4.dp),
                overflow = androidx.compose.ui.text.Overflow.Ellipsis,
                maxLines = 1
            )
        }
    }
}

@Composable
fun ThemeSelectionCard(
    selectedTheme: String,
    onThemeChanged: (String) -> Unit
) {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = MaterialTheme.colorScheme.surface,
        elevation = 2.dp
    ) {
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.SpaceEvenly,
            horizontalAlignment = Alignment.Start
        ) {
            Text(
                text = "Appearance",
                style = MaterialTheme.typography.titleSmall,
                modifier = Modifier.padding(8.dp, 16.dp, 8.dp, 4.dp)
            )

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                ThemeModeButton(
                    mode = "light",
                    isSelected = selectedTheme == "light",
                    onSelect = { onThemeChanged("light") }
                )

                ThemeModeButton(
                    mode = "dark",
                    isSelected = selectedTheme == "dark",
                    onSelect = { onThemeChanged("dark") }
                )

                ThemeModeButton(
                    mode = "system",
                    isSelected = selectedTheme == "system",
                    onSelect = { onThemeChanged("system") }
                )
            }
        }
    }
}

@Composable
fun ThemeModeButton(
    mode: String,
    isSelected: Boolean,
    onSelect: () -> Unit
) {
    val backgroundColor = if (isSelected) {
        MaterialTheme.colorScheme.primary
    } else {
        MaterialTheme.colorScheme.surface
    }
    val textColor = if (isSelected) {
        MaterialTheme.colorScheme.onPrimary
    } else {
        MaterialTheme.colorScheme.onSurface
    }

    androidx.compose.foundation.Button(
        modifier = Modifier
            .fillMaxWidth(0.3f)
            .padding(4.dp),
        onClick = onSelect,
        colors = androidx.compose.ui.selectionetection.MaterialThemeSelectionColors(
            defaultColor = backgroundColor
        )
    ) {
        Box(
            modifier = Modifier.fillMaxSize(),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = when (mode) {
                    "light" -> "Light"
                    "dark" -> "Dark"
                    "system" -> "System"
                },
                style = MaterialTheme.typography.bodyMedium,
                color = textColor
            )
        }
    }
}

@Composable
fun RestoreDefaultsCard(
    onRestore: () -> Unit
) {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = MaterialTheme.colorScheme.surface,
        elevation = 2.dp
    ) {
        androidx.compose.foundation.Button(
            modifier = Modifier.fillMaxWidth(),
            onClick = onRestore,
            style = MaterialTheme.buttonStyleText
        ) {
            Row(
                modifier = Modifier.fillMaxSize(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = "Restore Default Settings",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.error
                )
                Icon(
                    imageVector = Icons.Failed,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.error,
                    modifier = Modifier padding (4.dp)
                )
            }
        }
    }
}

@Composable
fun VpnStatusCard(
    vpnActive: Boolean
) {
    val bgColor = if (vpnActive) {
        MaterialTheme.colorScheme.success.copy(alpha = 0.1f)
    } else {
        MaterialTheme.colorScheme.surface
    }

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = bgColor,
        elevation = 2.dp
    ) {
        Row(
            modifier = Modifier.fillMaxSize(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Icon(
                imageVector = if (vpnActive) Icons.Filled.Check else Icons.Failed,
                contentDescription = null,
                tint = if (vpnActive) MaterialTheme.colorScheme.success else MaterialTheme.colorScheme.error,
                modifier = Modifier.size(24.dp)
            )

            Text(
                text = if (vpnActive) "VPN Active" : "VPN Disconnected",
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.padding(StartOffset(8.dp))
            )

            Spacer(modifier = Modifier.weight(1f))
        }
    }
}

@Composable
fun LiveLogsCard() {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = MaterialTheme.colorScheme.surface,
        elevation = 2.dp
    ) {
        Column(
            modifier = Modifier.fillMaxWidth(),
            verticalArrangement = Arrangement.SpaceBetween,
            horizontalAlignment = Alignment.Start
        ) {
            Text(
                text = "Live Logs",
                style = MaterialTheme.typography.titleSmall,
                modifier = Modifier.padding(8.dp, 16.dp, 8.dp, 4.dp)
            )

            // Log entries preview
            Text(
                text = "23 log entries • Filter: All • Pause/Clear",
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.padding(16.dp, 4.dp, 8.dp, 4.dp),
                overflow = androidx.compose.ui.text.Overflow.Ellipsis,
                maxLines = 1
            )

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                androidx.compose.foundation.Button(
                    onClick = {},
                    style = MaterialTheme.buttonStyleText
                ) {
                    Text("Pause")
                }

                androidx.compose.foundation.Button(
                    onClick = {},
                    style = MaterialTheme.buttonStyleText
                ) {
                    Text("Clear")
                }

                androidx.compose.foundation.Button(
                    onClick = {},
                    style = MaterialTheme.buttonStyleText
                ) {
                    Text("Export")
                }
            }
        }
    }
}