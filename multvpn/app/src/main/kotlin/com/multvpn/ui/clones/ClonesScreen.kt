package com.multvpn.ui.clones

import androidx.compose.foundation.Button
import androidx.compose.foundation.layout.Arrangement.Align
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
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
import androidx.compose.ui.input.keyboard.KeyboardActions
import androidx.compose.ui.input.keyboard.KeyboardOptions
import androidx.compose.ui.unit.dp
import com.multvpn.R
import com.multvpn.model.CloneHealth
import com.multvpn.model.CloneStatus
import com.multvpn.model.CloneStats
import com.multvpn.model.Resolver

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
        Column(
            modifier = Modifier.fillMaxSize(),
            verticalArrangement = Arrangement.Top,
            horizontalAlignment = androidx.compose.foundation.layout.HorizontalAlignment.Start
        ) {
            // Header
            AppHeader(
                title = "Clones",
                onAdd = { onAddClone() },
                onQuick3 = { onQuickAddClones(3) },
                onQuick5 = { onQuickAddClones(5) }
            )

            // Stats summary
            CloneStatsSummary(cloneManagerState = cloneManagerState)

            // Clones list
            CloneList(
                cloneHealths = cloneManagerState.healthyClones,
                onEdit = { onEditClone(it) },
                onDelete = { onDeleteClone(it) },
                onToggle = { onToggleClone(it) },
                onHealthChanged = { onCloneHealthChanged(it.cloneID, it.health) }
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
    Row(
        modifier = Modifier.fillMaxWidth().padding(16.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = title,
            style = MaterialTheme.typography.titleMedium
        )

        Spacer(modifier = Modifier.weight(1f))

        // Quick add buttons row
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            androidx.compose.foundation.Button(
                modifier = Modifier.weight(1f),
                onClick = onQuick3,
                style = MaterialTheme.buttonStyleSmall
            ) {
                Text("+3", style = MaterialTheme.typography.bodySmall)
            }

            androidx.compose.foundation.Button(
                modifier = Modifier.weight(1f),
                onClick = onQuick5,
                style = MaterialTheme.buttonStyleSmall
            ) {
                Text("+5", style = MaterialTheme.typography.bodySmall)
            }
        }
    }
}

@Composable
fun CloneStatsSummary(cloneManagerState: CloneManagerState) {
    val healthyCount = cloneManagerState.healthyClones.size
    val degradedCount = cloneManagerState.degradedClones.size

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
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                statsItem(
                    icon = Icons.Filled.TrendingUp,
                    label = "Active",
                    value = healthyCount,
                    color = MaterialTheme.colorScheme.success
                )

                Spacer(modifier = Modifier.width(24.dp))

                statsItem(
                    icon = Icons.Failed,
                    label = "Degraded",
                    value = degradedCount,
                    color = MaterialTheme.colorScheme.warning
                )
            }

            // Total traffic row
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = "Total TX/RX",
                    style = MaterialTheme.typography.bodySmall,
                    modifier = Modifier.weight(1f)
                )
                Text(
                    text = "${formatBytes(cloneManagerState.totalTx)}/${formatBytes(cloneManagerState.totalRx)}",
                    style = MaterialTheme.typography.bodySmall,
                    modifier = Modifier.weight(1f)
                )
            }
        }
    }
}

@Composable
fun statsItem(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    value: Int,
    color: androidx.compose.ui.graphics.Color
) {
    Box(
        modifier = Modifier
            .padding(4.dp)
            .background(color.copy(alpha = 0.1f)),
        contentAlignment = Alignment.CenterStart
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = color,
            modifier = Modifier.size(24.dp)
        )
        Text(
            text = " $label",
            style = MaterialTheme.typography.bodySmall,
            modifier = Modifier.padding(StartOffset(28.dp))
        )
        Text(
            text = " $value",
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.padding(StartOffset(28.dp))
        )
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
        EmptyState(
            icon = Icons.Failed,
            text = "No clones added yet",
            subtitle = "Add new clones to start routing traffic"
        )
        return
    }

    cloneHealths.forEachIndexed { index, health ->
        CloneListItem(
            index = index,
            health = health,
            onEdit = { onEdit(health.status.toString()) },
            onDelete = { onDelete(health.status.toString()) },
            onToggle = { onToggle(health.status.toString()) },
            onHealthChanged = { onHealthChanged(health.status.toString(), health) }
        )

        if (index < cloneHealths.size - 1) {
            Divider(modifier = Modifier.padding(4.dp))
        }
    }
}

@Composable
fun CloneListItem(
    index: Int,
    health: CloneHealth,
    onEdit: () -> Unit,
    onDelete: () -> Unit,
    onToggle: () -> Unit,
    onHealthChanged: (CloneHealth) -> Unit
) {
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
            // Clone identifier
            Box(
                contentAlignment = Alignment.CenterStart,
                modifier = Modifier
                    .width(60.dp)
                    .padding(8.dp)
            ) {
                Text(
                    text = "Clone #${index + 1}",
                    style = MaterialTheme.typography.bodyMedium
                )
            }

            // Status
            Box(
                contentAlignment = Alignment.Center,
                modifier = Modifier
                    .width(80.dp)
                    .padding(8.dp)
            ) {
                val statusColor = when (health.status) {
                    CloneStatus.CloneHealthy -> MaterialTheme.colorScheme.success
                    CloneStatus.CloneDegraded -> MaterialTheme.colorScheme.warning
                    CloneStatus.CloneReconnecting -> MaterialTheme.colorScheme.error
                    CloneStatus.CloneQuarantined -> MaterialTheme.colorScheme.error
                    else -> MaterialTheme.colorScheme.onSurface
                }

                Box(
                    modifier = Modifier
                        .size(12.dp)
                        .background(statusColor)
                )
                Text(
                    text = health.status.toString(),
                    style = MaterialTheme.typography.caption,
                    modifier = Modifier.padding(4.dp)
                )
            }

            // RX/TX stats
            Box(
                contentAlignment = Alignment.Center,
                modifier = Modifier
                    .width(100.dp)
                    .padding(8.dp)
            ) {
                Text(
                    text = "${health.latency.toInt()}ms",
                    style = MaterialTheme.typography.caption,
                    modifier = Modifier.align(Alignment.CenterRight)
                )
            }

            // Action buttons
            Spacer(modifier = Modifier.weight(1f))

            // Edit button
            androidx.compose.foundation.IconButton(
                modifier = Modifier
                    .padding(4.dp)
                    .align(Alignment.CenterEnd),
                onClick = onEdit
            ) {
                Icon(
                    imageVector = Icons.Filled.Edit,
                    contentDescription = "Edit clone",
                    tint = MaterialTheme.colorScheme.onSurface
                )
            }

            // Delete button
            androidx.compose.foundation.IconButton(
                modifier = Modifier
                    .padding(4.dp)
                    .align(Alignment.CenterEnd),
                onClick = onDelete
            ) {
                Icon(
                    imageVector = Icons.Filled.Delete,
                    contentDescription = "Delete clone",
                    tint = MaterialTheme.colorScheme.error
                )
            }

            // Toggle button (Enable/Disable)
            androidx.compose.foundation.Button(
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .padding(4.dp),
                onClick = onToggle,
                enabled = health.status != CloneStatus.CloneDisabled
            ) {
                Text(
                    text = if (health.status == CloneStatus.CloneDisabled) "Enable" : "Disable",
                    style = MaterialTheme.typography.caption
                )
            }
        }
    }
}

@Composable
fun EmptyState(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    text: String,
    subtitle: String?
) {
    Column(
        modifier = Modifier.fillMaxSize(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier(size = 64.dp)
        )
        Text(
            text = text,
            style = MaterialTheme.typography.titleMedium,
            modifier = Modifier(padding = androidx.compose.ui.platform.LocalContext.current
                .getResources()
                .getInteger(android.R.integer.config_mediumFontSpacing))
        )
        if (subtitle != null) {
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier(padding = androidx.compose.ui.platform.LocalContext.current
                    .getResources()
                    .getInteger(android.R.integer.config_mediumFontSpacing))
            )
        }
    }
}