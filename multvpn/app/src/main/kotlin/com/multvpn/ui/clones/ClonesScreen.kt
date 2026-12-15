package com.multvpn.ui.clones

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
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import com.multvpn.model.CloneHealth
import com.multvpn.model.CloneManagerState
import com.multvpn.model.CloneStatus

@Composable
fun ClonesScreen(
    cloneManagerState: CloneManagerState,
    onAddClone: () -> Unit,
    onEditClone: (cloneID: String) -> Unit,
    onDeleteClone: (cloneID: String) -> Unit,
    onToggleClone: (cloneID: String) -> Unit,
    onQuickAddClones: (count: Int) -> Unit,
    onCloneHealthChanged: (cloneID: String, health: CloneHealth) -> Unit
) {
    Surface(
        modifier = Modifier.fillMaxSize(),
        color = MaterialTheme.colorScheme.background
    ) {
        Column(modifier = Modifier.fillMaxSize()) {
            AppHeader(
                title = "Clones",
                onAdd = onAddClone,
                onQuick3 = { onQuickAddClones(3) },
                onQuick5 = { onQuickAddClones(5) }
            )
            CloneStatsSummary(cloneManagerState)
            CloneList(
                cloneHealths = cloneManagerState.healthyClones + cloneManagerState.degradedClones,
                onEdit = onEditClone,
                onDelete = onDeleteClone,
                onToggle = onToggleClone,
                onHealthChanged = onCloneHealthChanged
            )
        }
    }
}

@Composable
fun AppHeader(
    title: String,
    onAdd: () -> Unit,
    onQuick3: () -> Unit,
    onQuick5: () -> Unit
) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(title, style = MaterialTheme.typography.titleLarge)
            Spacer(modifier = Modifier.width(8.dp))
            Button(onClick = onAdd) { Text("Add Clone") }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(onClick = onQuick3) { Text("+3") }
            OutlinedButton(onClick = onQuick5) { Text("+5") }
        }
    }
}

@Composable
fun CloneStatsSummary(cloneManagerState: CloneManagerState) {
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text("Healthy: ${cloneManagerState.healthyClones.size}")
        Text("Degraded: ${cloneManagerState.degradedClones.size}")
        Text("TX/RX: ${formatBytes(cloneManagerState.totalTx)}/${formatBytes(cloneManagerState.totalRx)}")
    }
}

@Composable
fun CloneList(
    cloneHealths: List<CloneHealth>,
    onEdit: (String) -> Unit,
    onDelete: (String) -> Unit,
    onToggle: (String) -> Unit,
    onHealthChanged: (String, CloneHealth) -> Unit
) {
    if (cloneHealths.isEmpty()) {
        EmptyState(text = "No clones added yet")
        return
    }

    Column(modifier = Modifier.fillMaxWidth()) {
        cloneHealths.forEachIndexed { index, health ->
            CloneListItem(
                index = index,
                health = health,
                onEdit = { onEdit(health.cloneID) },
                onDelete = { onDelete(health.cloneID) },
                onToggle = {
                    onToggle(health.cloneID)
                    val newStatus = if (health.status == CloneStatus.CloneDisabled) {
                        CloneStatus.CloneHealthy
                    } else {
                        CloneStatus.CloneDisabled
                    }
                    onHealthChanged(health.cloneID, health.copy(status = newStatus))
                }
            )
        }
    }
}

@Composable
fun CloneListItem(
    index: Int,
    health: CloneHealth,
    onEdit: () -> Unit,
    onDelete: () -> Unit,
    onToggle: () -> Unit
) {
    val statusColor = when (health.status) {
        CloneStatus.CloneHealthy -> Color(0xFF2E7D32)
        CloneStatus.CloneDegraded -> Color(0xFFF9A825)
        CloneStatus.CloneReconnecting,
        CloneStatus.CloneQuarantined -> MaterialTheme.colorScheme.error
        CloneStatus.CloneDisabled -> MaterialTheme.colorScheme.onSurface.copy(alpha = 0.6f)
    }

    Surface(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = 2.dp
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column {
                Text(
                    text = health.cloneID.ifBlank { "Clone #${index + 1}" },
                    style = MaterialTheme.typography.bodyLarge
                )
                Text(
                    text = health.status.toString(),
                    style = MaterialTheme.typography.bodySmall,
                    color = statusColor
                )
            }
            Text("${health.latency} ms", style = MaterialTheme.typography.bodySmall)
            OutlinedButton(onClick = onEdit) { Text("Edit") }
            OutlinedButton(onClick = onDelete) { Text("Delete") }
            Button(onClick = onToggle) {
                Text(if (health.status == CloneStatus.CloneDisabled) "Enable" else "Disable")
            }
        }
    }
}

@Composable
fun EmptyState(text: String) {
    Text(
        text = text,
        modifier = Modifier.fillMaxWidth().padding(24.dp),
        style = MaterialTheme.typography.bodyLarge
    )
}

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
