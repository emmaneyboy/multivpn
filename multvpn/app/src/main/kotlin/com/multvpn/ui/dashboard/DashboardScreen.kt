package com.multvpn.ui.dashboard

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import com.multvpn.model.CloneHealth
import com.multvpn.model.CloneStatus

@Composable
fun DashboardScreen(
    vpnActive: Boolean,
    onResetStats: () -> Unit,
    cloneHealths: List<CloneHealth>,
    onCloneSelected: (Int) -> Unit,
    totalRx: Long,
    totalTx: Long,
    totalPackets: Long,
    perCloneStats: List<PerCloneStatsViewModel>
) {
    Column(
        modifier = Modifier.fillMaxSize().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Text("MultiVPN", style = MaterialTheme.typography.headlineMedium)
        Text(
            text = if (vpnActive) "VPN Active" else "VPN Disconnected",
            color = if (vpnActive) Color(0xFF2E7D32) else MaterialTheme.colorScheme.error,
            style = MaterialTheme.typography.titleMedium
        )
        Text(
            "Keep-alive: ${cloneHealths.firstOrNull()?.latency?.let { "${it} ms" } ?: "—"}",
            style = MaterialTheme.typography.bodyMedium
        )

        Surface(
            modifier = Modifier.fillMaxWidth(),
            color = MaterialTheme.colorScheme.surface,
            tonalElevation = 2.dp
        ) {
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text("TX/s: ${formatBytes(totalTx)}")
                Text("RX/s: ${formatBytes(totalRx)}")
                Text("Total: ${formatBytes(totalRx + totalTx)}")
                Text("Packets: $totalPackets")
            }
        }

        Text("Active clones: ${cloneHealths.size}", style = MaterialTheme.typography.titleSmall)
        cloneHealths.forEachIndexed { index, health ->
            CloneCard(index = index, health = health) { onCloneSelected(index) }
        }

        if (perCloneStats.isNotEmpty()) {
            Text("Per-clone throughput", style = MaterialTheme.typography.titleSmall)
            perCloneStats.take(3).forEachIndexed { index, stats ->
                Text("Clone ${index + 1}: ${stats.rxTx}")
            }
        }

        Spacer(modifier = Modifier.weight(1f))
        Button(onClick = onResetStats, modifier = Modifier.fillMaxWidth()) {
            Text("Reset Traffic Stats")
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
        CloneStatus.CloneHealthy -> Color(0xFF2E7D32)
        CloneStatus.CloneDegraded -> Color(0xFFF9A825)
        CloneStatus.CloneReconnecting,
        CloneStatus.CloneQuarantined -> MaterialTheme.colorScheme.error
        CloneStatus.CloneDisabled -> MaterialTheme.colorScheme.onSurface.copy(alpha = 0.6f)
    }

    Surface(
        onClick = onSelect,
        modifier = Modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = if (health.status == CloneStatus.CloneHealthy) 4.dp else 2.dp
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(health.cloneID.ifBlank { "Clone #${index + 1}" })
            Text(health.status.toString(), color = statusColor)
            Text("${health.latency} ms")
        }
    }
}

data class PerCloneStatsViewModel(val rxTx: String)

private fun formatBytes(bytes: Long): String {
    val units = listOf("B", "KB", "MB", "GB")
    var value = bytes.toDouble()
    var unit = 0
    while (value >= 1024 && unit < units.lastIndex) {
        value /= 1024
        unit++
    }
    return "%.1f %s".format(value, units[unit])
}
