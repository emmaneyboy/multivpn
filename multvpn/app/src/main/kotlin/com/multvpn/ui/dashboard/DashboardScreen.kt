package com.multvpn.ui.dashboard

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement.Align
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.weight
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import com.multvpn.R
import com.multvpn.model.CloneHealth
import com.multvpn.model.CloneStatus
import com.multvpn.model.CloneStats

@Composable
fun DashboardScreen(
    vpnActive: Boolean,
    onResetStats: () -> Unit,
    cloneHealths: List<CloneHealth>,
    onCloneSelected: (int) -> Unit,
    totalRx: Long,
    totalTx: Long,
    totalPackets: Long,
    perCloneStats: List<PerCloneStatsViewModel>
) {
    Surface(
        modifier = Modifier.fillMaxSize(),
        color = MaterialTheme.colorScheme.background
    ) {
        Column(
            modifier = Modifier.fillMaxSize(),
            arrangement = Arrangement.Center,
            verticalArrangement = androidx.compose.foundation.layout.Arrangement.Start(
                alignment = androidx.compose.foundation.layout.Arrangement.Start
            )
        ) {
            // Header
            Text(
                text = "MultiVPN",
                style = MaterialTheme.typography.h2,
                modifier = Modifier.padding(16.dp)
            )

            // Status row
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(16.dp)
                    .weight(1f),
                horizontalArrangement = androidx.compose.foundation.layout.Arrangement.SpaceBetween
            ) {
                // VPN status
                Row(verticalAlignment = Alignment.CenterVertically) {
                    val statusIcon = if (vpnActive) {
                        Icons.Filled.Check
                    } else {
                        Icons.Failed
                    }
                    Icon(
                        imageVector = statusIcon,
                        contentDescription = null,
                        tint = if (vpnActive) MaterialTheme.colorScheme.success else MaterialTheme.colorScheme.error
                    )
                    Text(
                        text = if (vpnActive) "VPN Active" : "VPN Disconnected",
                        style = MaterialTheme.typography.bodyMedium,
                        modifier = Modifier.padding(8.dp)
                    )
                }

                // Keep-alive info
                Box(alignment = Alignment.CenterRight) {
                    Text(
                        text = "Keep-Alive: ${cloneHealths.firstOrNull()?.latency?.let { l -> "${l.toInt()}ms" } ?: "—"}",
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(8.dp)
                    )
                }
            }

            // Traffic stats card
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(16.dp)
                    .weight(1f),
                color = MaterialTheme.colorScheme.surface
            ) {
                Column(
                    modifier = Modifier.fillMaxSize(),
                    horizontalAlignment = androidx.compose.foundation.layout.HorizontalAlignment.Start
                ) {
                    // Live throughput
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = "TX/s",
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.width(80.dp)
                        )
                        Spacer(modifier = Modifier.width(16.dp))
                        Text(
                            text = formatBytesPerSec(totalTx),
                            style = MaterialTheme.typography.bodyLarge
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            text = "(${totalPackets} pkts)",
                            style = MaterialTheme.typography.bodySmall,
                            contentDescription = null
                        )
                    }

                    // RX throughput
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = "RX/s",
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.width(80.dp)
                        )
                        Spacer(modifier = Modifier.width(16.dp))
                        Text(
                            text = formatBytesPerSec(totalRx),
                            style = MaterialTheme.typography.bodyLarge
                        )
                    }

                    // Total traffic
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = "Total",
                            style = MaterialTheme.typography.bodySmall,
                            modifier = Modifier.width(80.dp)
                        )
                        Spacer(modifier = Modifier.width(16.dp))
                        Text(
                            text = formatBytesTotal(totalRx + totalTx),
                            style = MaterialTheme.typography.bodyLarge
                        )
                    }
                }
            }

            // Active clones
            Text(
                text = "Active Clones: ${cloneHealths.size}",
                modifier = Modifier.padding(16.dp, 8.dp, 16.dp, 4.dp),
                style = MaterialTheme.typography.bodyMedium
            )

            // Per-clone stats
            if (perCloneStats.isNotEmpty()) {
                Text(
                    text = "Per-Clone Throughput",
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.padding(16.dp, 4.dp, 16.dp, 4.dp)
                )

                // Summary row showing all clones
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Alignment.CenterVertically,
                    horizontalArrangement = androidx.compose.foundation.layout.Arrangement.SpaceBetween
                ) {
                    perCloneStats.take(3).eachIndexed { index, stat ->
                        Column(
                            modifier = Modifier
                                .fillMaxWidth(0.25f)
                                .padding(4.dp),
                            horizontalAlignment = Alignment.CenterHorizontally
                        ) {
                            Text(
                                text = "#${index + 1}",
                                style = MaterialTheme.typography.caption,
                                modifier = Modifier.padding(4.dp)
                            )
                            Text(
                                text = stat.rxTx,
                                style = MaterialTheme.typography.bodySmall
                            )
                        }
                    }
                }
            }

            // Reset stats button
            androidx.compose.foundation.Button(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(16.dp),
                onClick = onResetStats
            ) {
                Text(
                    text = "Reset Traffic Stats",
                    style = MaterialTheme.typography.button
                )
            }

            // Clone cards
            if (cloneHealths.isNotEmpty()) {
                Text(
                    text = "Clone Status",
                    style = MaterialTheme.typography.titleSmall,
                    modifier = Modifier.padding(16.dp, 8.dp, 16.dp, 4.dp)
                )

                CloneCards(cloneHealths = cloneHealths, onSelect = onCloneSelected)
            }
        }
    }
}

@Composable
fun CloneCards(
    cloneHealths: List<CloneHealth>,
    onSelect: (int) -> Unit
) {
    cloneHealths.forEachIndexed { index, health ->
        CloneCard(
            index = index,
            health = health,
            onSelect = { onSelect(index) }
        )
        if (index < cloneHealths.size - 1) {
            Divider(modifier = Modifier.padding(4.dp))
        }
    }
}

@Composable
fun CloneCard(
    index: Int,
    health: CloneHealth,
    onSelect: () -> Unit
) {
    val statusColor = when (health.status) {
        CloneStatus.CloneHealthy -> MaterialTheme.colorScheme.success
        CloneStatus.CloneDegraded -> MaterialTheme.colorScheme.warning
        CloneStatus.CloneReconnecting -> MaterialTheme.colorScheme.error
        CloneStatus.CloneQuarantined -> MaterialTheme.colorScheme.error
        CloneStatus.CloneDisabled -> MaterialTheme.colorScheme.onSurface.copy(alpha = 0.38f)
        else -> MaterialTheme.colorScheme.onSurface
    }

    val statusText = health.status.toString()

    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = MaterialTheme.colorScheme.surface,
        elevation = health.status == CloneStatus.CloneHealthy ? 4.dp : 2.dp
    ) {
        Row(
            modifier = Modifier.fillMaxSize(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            // Clone index/identifier
            Text(
                text = "Clone #${index + 1}",
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier
                    .width(60.dp)
                    .padding(8.dp)
            )

            // Status dot and text
            Box(
                contentAlignment = Alignment.CenterStart,
                modifier = Modifier
                    .weight(1f)
                    .padding(8.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(12.dp)
                        .background(statusColor)
                        .padding(4.dp)
                )
                Text(
                    text = statusText,
                    style = MaterialTheme.typography.bodySmall,
                    modifier = Modifier.padding(4.dp, 0.dp, 0.dp, 0.dp)
                )
            }

            // Latency
            Text(
                text = "${health.latency.toInt()}ms",
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier
                    .width(50.dp)
                    .align(Alignment.CenterRight)
                    .padding(8.dp)
            )

            // Arrow indicating selection
            Icon(
                imageVector = Icons.Filled.OpenInNew,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .padding(4.dp)
            )

            Spacer(modifier = Modifier.weight(1f))

            onSelect.invoke()
        }
    }
}

@Composable
fun PerCloneStatsViewModel(
    rx: Long,
    tx: Long,
    totalBytes: Long
): String {
    // This would be a ViewModel in a real implementation
    // For now, return formatted stats
    return "${formatBytes(rx)} / ${formatBytes(tx)} / ${formatBytes(totalBytes)}"
}

private fun formatBytes(bytes: Long): String {
    val kb = 1024.0
    val mb = kb * 1024.0
    val gb = mb * 1024.0

    return if (bytes >= gb) {
        "${(bytes / gb):.1f} GB"
    } else if (bytes >= mb) {
        "${(bytes / mb):.1f} MB"
    } else if (bytes >= kb) {
        "${(bytes / kb):.1f} KB"
    } else {
        "${bytes} B"
    }
}

private fun formatBytesPerSec(bytesPerSec: Long): String {
    return formatBytes(bytesPerSec)
}

private fun formatBytesTotal(totalBytes: Long): String {
    return formatBytes(totalBytes)
}