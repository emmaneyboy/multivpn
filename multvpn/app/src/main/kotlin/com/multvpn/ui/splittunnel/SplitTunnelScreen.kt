package com.multvpn.ui.splittunnel

import androidx.compose.foundation.Button
import androidx.compose.foundation.layout.Arrangement.Align
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberAndSave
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
import com.multvpn.model.CloneHealth
import com.multvpn.model.LoadBalancingStrategy

@Composable
fun SplitTunnelScreen(
    splitTunnelState: SplitTunnelState,
    onModeChanged: (SplitTunnelMode) -> Unit,
    onAllowedAppAdded: (packageName: String) -> Unit,
    onAllowedAppRemoved: (packageName: String) -> Unit,
    onLBStrategyChanged: (LoadBalancingStrategy) -> Unit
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
                title = "Split Tunneling",
                onAdd = {}
            )

            // Mode selection
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(16.dp),
                color = MaterialTheme.colorScheme.surface
            ) {
                Column(
                    modifier = Modifier.fillMaxSize(),
                    horizontalAlignment = androidx.compose.foundation.layout.HorizontalAlignment.Start
                ) {
                    Text(
                        text = "Mode",
                        style = MaterialTheme.typography.titleSmall,
                        modifier = Modifier.padding(8.dp, 16.dp, 8.dp, 4.dp)
                    )

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        SplitTunnelModeCard(
                            mode = SplitTunnelMode.AllApps,
                            isSelected = splitTunnelState.mode == SplitTunnelMode.AllApps,
                            onSelect = { onModeChanged(it) },
                            description = "All apps use VPN"
                        )

                        SplitTunnelModeCard(
                            mode = SplitTunnelMode.BypassSelected,
                            isSelected = splitTunnelState.mode == SplitTunnelMode.BypassSelected,
                            onSelect = { onModeChanged(it) },
                            description = "Bypass selected apps"
                        )

                        SplitTunnelModeCard(
                            mode = SplitTunnelMode.OnlySelected,
                            isSelected = splitTunnelState.mode == SplitTunnelMode.OnlySelected,
                            onSelect = { onModeChanged(it) },
                            description = "Only selected apps use VPN"
                        )
                    }

                    // Allowed/disallowed apps list
                    if (splitTunnelState.mode != SplitTunnelMode.AllApps) {
                        Text(
                            text = "Allowed Apps",
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.padding(16.dp, 4.dp, 8.dp, 4.dp)
                        )

                        AppList(
                            allowedApps = splitTunnelState.allowedApps,
                            onAdd = { onAllowedAppAdded(it) },
                            onRemove = { onAllowedAppRemoved(it) }
                        )
                    }

                    if (splitTunnelState.mode != SplitTunnelMode.BypassSelected) {
                        Text(
                            text = "Disallowed Apps",
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.padding(16.dp, 4.dp, 8.dp, 4.dp)
                        )

                        AppList(
                            allowedApps = splitTunnelState.disallowedApps,
                            onAdd = { onAllowedAppAdded(it) },
                            onRemove = { onAllowedAppRemoved(it) }
                        )
                    }
                }
            }

            // Load balancing strategy
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(16.dp),
                color = MaterialTheme.colorScheme.surface
            ) {
                Column(
                    modifier = Modifier.fillMaxSize(),
                    horizontalAlignment = androidx.compose.foundation.layout.HorizontalAlignment.Start
                ) {
                    Text(
                        text = "Load Balancing Strategy",
                        style = MaterialTheme.typography.titleSmall,
                        modifier = Modifier.padding(8.dp, 16.dp, 8.dp, 4.dp)
                    )

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        LBStrategyCard(
                            strategy = LoadBalancingStrategy.LBRoundRobin,
                            isSelected = splitTunnelState.lbStrategy == LoadBalancingStrategy.LBRoundRobin,
                            onSelect = { onLBStrategyChanged(it) },
                            description = "Round-Robin"
                        )

                        LBStrategyCard(
                            strategy = LoadBalancingStrategy.LBLeastConnections,
                            isSelected = splitTunnelState.lbStrategy == LoadBalancingStrategy.LBLeastConnections,
                            onSelect = { onLBStrategyChanged(it) },
                            description = "Least Connections"
                        )

                        LBStrategyCard(
                            strategy = LoadBalancingStrategy.LBLatencyWeighted,
                            isSelected = splitTunnelState.lbStrategy == LoadBalancingStrategy.LBLatencyWeighted,
                            onSelect = { onLBStrategyChanged(it) },
                            description = "Latency Weighted"
                        )
                    }
                }
            }
        }
    }
}

@Composable
fun SplitTunnelModeCard(
    mode: SplitTunnelMode,
    isSelected: Boolean,
    onSelect: () -> Unit,
    description: String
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
                    SplitTunnelMode.AllApps -> "All Apps"
                    SplitTunnelMode.BypassSelected -> "Bypass Selected"
                    SplitTunnelMode.OnlySelected -> "Only Selected"
                },
                style = MaterialTheme.typography.bodyMedium,
                color = textColor
            )
            Text(
                text = description,
                style = MaterialTheme.typography.caption,
                color = textColor.copy(alpha = 0.7f)
            )
        }
    }
}

@Composable
fun LBStrategyCard(
    strategy: LoadBalancingStrategy,
    isSelected: Boolean,
    onSelect: () -> Unit,
    description: String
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
                text = when (strategy) {
                    LoadBalancingStrategy.LBRoundRobin -> "Round-Robin"
                    LoadBalancingStrategy.LBLeastConnections -> "Least Conn."
                    LoadBalancingStrategy.LBLatencyWeighted -> "Latency W."
                },
                style = MaterialTheme.typography.bodyMedium,
                color = textColor
            )
            Text(
                text = description,
                style = MaterialTheme.typography.caption,
                color = textColor.copy(alpha = 0.7f)
            )
        }
    }
}

@Composable
fun AppList(
    allowedApps: List<String>,
    onAdd: (String) -> Unit,
    onRemove: (String) -> Unit
) {
    if (allowedApps.isEmpty()) {
        Text(
            text = "No apps added",
            style = MaterialTheme.typography.bodySmall,
            modifier = Modifier.padding(8.dp),
            contentDescription = null
        )
        return
    }

    allowedApps.forEachIndexed { index, app ->
        AppListItem(
            index = index,
            app = app,
            onRemove = { onRemove(app) }
        )

        if (index < allowedApps.size - 1) {
            Divider(modifier = Modifier.padding(4.dp))
        }
    }
}

@Composable
fun AppListItem(
    index: Int,
    app: String,
    onRemove: (String) -> Unit
) {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = MaterialTheme.colorScheme.surface,
        elevation = 1.dp
    ) {
        Row(
            modifier = Modifier.fillMaxSize(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = app,
                style = MaterialTheme.typography.bodyMedium,
                overflow = androidx.compose.ui.text.Overflow.Ellipsis,
                maxLines = 1
            )

            Spacer(modifier = Modifier.weight(1f))

            androidx.compose.foundation.IconButton(
                onClick = { onRemove(app) }
            ) {
                Icon(
                    imageVector = Icons.Filled.Delete,
                    contentDescription = "Remove app",
                    tint = MaterialTheme.colorScheme.error
                )
            }
        }
    }
}

@Composable
fun SplitTunnelStateViewModel(
    mode: SplitTunnelMode = SplitTunnelMode.AllApps,
    allowedApps: List<String> = emptyList(),
    disallowedApps: List<String> = emptyList(),
    lbStrategy: LoadBalancingStrategy = LoadBalancingStrategy.LBRoundRobin
) = object : BaseViewModel() {
    val modeState = mode
    val allowedAppsState = allowedApps
    val disallowedAppsState = disallowedApps
    val lbStrategyState = lbStrategy
}