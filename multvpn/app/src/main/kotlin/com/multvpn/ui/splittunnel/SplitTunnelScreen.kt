package com.multvpn.ui.splittunnel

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
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

enum class SplitTunnelMode {
    AllApps,
    BypassSelected,
    OnlySelected
}

enum class LoadBalancingStrategy {
    LBRoundRobin,
    LBLeastConnections,
    LBLatencyWeighted
}

data class SplitTunnelState(
    val mode: SplitTunnelMode = SplitTunnelMode.AllApps,
    val allowedApps: List<String> = emptyList(),
    val disallowedApps: List<String> = emptyList(),
    val lbStrategy: LoadBalancingStrategy = LoadBalancingStrategy.LBRoundRobin
)

@Composable
fun SplitTunnelScreen(
    splitTunnelState: SplitTunnelState,
    onModeChanged: (SplitTunnelMode) -> Unit,
    onAllowedAppAdded: (packageName: String) -> Unit,
    onAllowedAppRemoved: (packageName: String) -> Unit,
    onLBStrategyChanged: (LoadBalancingStrategy) -> Unit
) {
    Column(
        modifier = Modifier.fillMaxSize().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp)
    ) {
        Text("Split Tunneling", style = MaterialTheme.typography.titleLarge)
        Text("Mode", style = MaterialTheme.typography.titleMedium)
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            SplitTunnelMode.values().forEach { mode ->
                SplitTunnelModeCard(
                    mode = mode,
                    isSelected = splitTunnelState.mode == mode,
                    onSelect = { onModeChanged(mode) }
                )
            }
        }

        if (splitTunnelState.mode != SplitTunnelMode.AllApps) {
            Text("Allowed apps", style = MaterialTheme.typography.titleMedium)
            AppList(
                apps = splitTunnelState.allowedApps,
                onAdd = onAllowedAppAdded,
                onRemove = onAllowedAppRemoved
            )
            Text("Disallowed apps", style = MaterialTheme.typography.titleMedium)
            AppList(
                apps = splitTunnelState.disallowedApps,
                onAdd = onAllowedAppAdded,
                onRemove = onAllowedAppRemoved
            )
        }

        Text("Load balancing", style = MaterialTheme.typography.titleMedium)
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            LoadBalancingStrategy.values().forEach { strategy ->
                LBStrategyCard(
                    strategy = strategy,
                    isSelected = splitTunnelState.lbStrategy == strategy,
                    onSelect = { onLBStrategyChanged(strategy) }
                )
            }
        }
    }
}

@Composable
fun SplitTunnelModeCard(
    mode: SplitTunnelMode,
    isSelected: Boolean,
    onSelect: () -> Unit,
    description: String = mode.label
) {
    val label = when (mode) {
        SplitTunnelMode.AllApps -> "All apps"
        SplitTunnelMode.BypassSelected -> "Bypass selected"
        SplitTunnelMode.OnlySelected -> "Only selected"
    }
    val modifier = Modifier.fillMaxWidth()
    if (isSelected) {
        Button(onClick = onSelect, modifier = modifier) {
            Text("$label — $description")
        }
    } else {
        OutlinedButton(onClick = onSelect, modifier = modifier) {
            Text("$label — $description")
        }
    }
}

@Composable
fun LBStrategyCard(
    strategy: LoadBalancingStrategy,
    isSelected: Boolean,
    onSelect: () -> Unit,
    description: String = strategy.label
) {
    val label = when (strategy) {
        LoadBalancingStrategy.LBRoundRobin -> "Round robin"
        LoadBalancingStrategy.LBLeastConnections -> "Least connections"
        LoadBalancingStrategy.LBLatencyWeighted -> "Latency weighted"
    }
    val modifier = Modifier.fillMaxWidth()
    if (isSelected) {
        Button(onClick = onSelect, modifier = modifier) {
            Text("$label — $description")
        }
    } else {
        OutlinedButton(onClick = onSelect, modifier = modifier) {
            Text("$label — $description")
        }
    }
}

@Composable
fun AppList(
    apps: List<String>,
    onAdd: (String) -> Unit,
    onRemove: (String) -> Unit
) {
    var packageName by remember { mutableStateOf("") }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        OutlinedTextField(
            value = packageName,
            onValueChange = { packageName = it },
            label = { Text("Package name") },
            modifier = Modifier.weight(1f)
        )
        Button(
            onClick = {
                if (packageName.isNotBlank()) {
                    onAdd(packageName.trim())
                    packageName = ""
                }
            }
        ) { Text("Add") }
    }

    if (apps.isEmpty()) {
        Text("No apps added", style = MaterialTheme.typography.bodySmall)
    } else {
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            apps.forEach { app ->
                AppListItem(app = app, onRemove = { onRemove(app) })
            }
        }
    }
}

@Composable
fun AppListItem(app: String, onRemove: () -> Unit) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = 1.dp
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(8.dp),
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(app)
            TextButton(onClick = onRemove) { Text("Remove") }
        }
    }
}

fun SplitTunnelStateViewModel(
    mode: SplitTunnelMode = SplitTunnelMode.AllApps,
    allowedApps: List<String> = emptyList(),
    disallowedApps: List<String> = emptyList(),
    lbStrategy: LoadBalancingStrategy = LoadBalancingStrategy.LBRoundRobin
) = SplitTunnelState(mode, allowedApps, disallowedApps, lbStrategy)

private val SplitTunnelMode.label: String
    get() = when (this) {
        SplitTunnelMode.AllApps -> "All apps use VPN"
        SplitTunnelMode.BypassSelected -> "Bypass selected apps"
        SplitTunnelMode.OnlySelected -> "Only selected apps use VPN"
    }

private val LoadBalancingStrategy.label: String
    get() = when (this) {
        LoadBalancingStrategy.LBRoundRobin -> "Distribute traffic evenly"
        LoadBalancingStrategy.LBLeastConnections -> "Prefer least busy clone"
        LoadBalancingStrategy.LBLatencyWeighted -> "Prefer lower latency"
    }
