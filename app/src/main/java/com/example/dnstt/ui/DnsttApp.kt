package com.example.dnstt.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.example.dnstt.data.AppSettings
import com.example.dnstt.tunnel.TunnelSnapshot
import java.util.Locale

private val LightColors = lightColorScheme(
    primary = Color(0xFF006A60),
    onPrimary = Color.White,
    primaryContainer = Color(0xFF9EF2E4),
    onPrimaryContainer = Color(0xFF00201C),
    secondary = Color(0xFF4A635F),
    secondaryContainer = Color(0xFFCDE8E2),
    onSecondaryContainer = Color(0xFF06201C),
    tertiary = Color(0xFF436278),
    background = Color(0xFFF5FAF8),
    surface = Color(0xFFF5FAF8),
    surfaceVariant = Color(0xFFDBE5E1),
    onSurfaceVariant = Color(0xFF3F4946),
    error = Color(0xFFBA1A1A),
    errorContainer = Color(0xFFFFDAD6),
    onErrorContainer = Color(0xFF410002),
    outlineVariant = Color(0xFFBEC9C4)
)

private val DarkColors = darkColorScheme(
    primary = Color(0xFF82D5C7),
    onPrimary = Color(0xFF003730),
    primaryContainer = Color(0xFF005048),
    onPrimaryContainer = Color(0xFF9EF2E4),
    secondary = Color(0xFFB1CCC6),
    secondaryContainer = Color(0xFF334B47),
    onSecondaryContainer = Color(0xFFCDE8E2),
    tertiary = Color(0xFFABCBDF),
    background = Color(0xFF101412),
    surface = Color(0xFF101412),
    surfaceVariant = Color(0xFF3F4946),
    onSurfaceVariant = Color(0xFFBEC9C4),
    error = Color(0xFFFFB4AB),
    errorContainer = Color(0xFF93000A),
    onErrorContainer = Color(0xFFFFDAD6),
    outlineVariant = Color(0xFF3F4946)
)

@Composable
fun DnsttTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = if (isSystemInDarkTheme()) DarkColors else LightColors,
        content = content
    )
}

private data class NavItem(val label: String, val icon: ImageVector)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DnsttApp(
    viewModel: DnsttViewModel,
    onRequestStart: () -> Unit = { viewModel.startTunnel() }
) {
    val settings by viewModel.settings.collectAsState()
    val profiles by viewModel.profiles.collectAsState()
    val activeProfileId by viewModel.activeProfileId.collectAsState()
    val snapshot by viewModel.snapshot.collectAsState()
    val message by viewModel.actionMessage.collectAsState()
    var selectedTab by rememberSaveable { mutableIntStateOf(0) }
    val activeProfile = profiles.firstOrNull { it.id == activeProfileId }
    val navItems = listOf(
        NavItem("Home", Icons.Filled.Home),
        NavItem("Profiles", Icons.Filled.List),
        NavItem("Settings", Icons.Filled.Settings),
        NavItem("Status", Icons.Filled.Info)
    )

    Scaffold(
        modifier = Modifier.fillMaxSize(),
        containerColor = MaterialTheme.colorScheme.background,
        bottomBar = {
            NavigationBar {
                navItems.forEachIndexed { index, item ->
                    NavigationBarItem(
                        selected = selectedTab == index,
                        onClick = { selectedTab = index },
                        icon = { Icon(item.icon, contentDescription = item.label) },
                        label = { Text(item.label) }
                    )
                }
            }
        }
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
        ) {
            message?.let { msg ->
                MessageBanner(msg, onDismiss = viewModel::clearActionMessage)
            }
            Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
                when (selectedTab) {
                    0 -> HomeScreen(
                        settings = settings,
                        snapshot = snapshot,
                        activeProfileName = activeProfile?.name,
                        viewModel = viewModel,
                        onRequestStart = onRequestStart,
                        onOpenSettings = { selectedTab = 2 }
                    )
                    1 -> ProfilesScreen(
                        profiles = profiles,
                        activeProfileId = activeProfileId,
                        settings = settings,
                        viewModel = viewModel
                    )
                    2 -> SettingsScreen(
                        settings = settings,
                        snapshot = snapshot,
                        activeProfileName = activeProfile?.name,
                        viewModel = viewModel
                    )
                    else -> StatusScreen(
                        snapshot = snapshot,
                        viewModel = viewModel
                    )
                }
            }
        }
    }
}

@Composable
private fun MessageBanner(message: String, onDismiss: () -> Unit) {
    Surface(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 8.dp),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.secondaryContainer,
        contentColor = MaterialTheme.colorScheme.onSecondaryContainer
    ) {
        Row(
            modifier = Modifier.padding(start = 16.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = message,
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.weight(1f).padding(vertical = 8.dp)
            )
            IconButton(onClick = onDismiss) {
                Icon(Icons.Filled.Close, contentDescription = "Dismiss")
            }
        }
    }
}

@Composable
private fun HomeScreen(
    settings: AppSettings,
    snapshot: TunnelSnapshot,
    activeProfileName: String?,
    viewModel: DnsttViewModel,
    onRequestStart: () -> Unit,
    onOpenSettings: () -> Unit
) {
    val connected = snapshot.phase == "connected" && snapshot.vpnActive
    val configured = settings.domain.isNotBlank() &&
        settings.publicKey.isNotBlank() &&
        settings.resolvers.isNotBlank()

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "dnstt VPN",
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.SemiBold
                )
                Text(
                    text = activeProfileName?.let { "$it · ${routeSummary(settings)}" }
                        ?: routeSummary(settings),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
            PhasePill(snapshot.phase, snapshot.vpnActive)
        }

        ConnectionHeroCard(
            settings = settings,
            snapshot = snapshot,
            connected = connected,
            onRequestStart = onRequestStart,
            onStop = viewModel::stopTunnel,
            onReconnect = viewModel::restartTunnel
        )

        if (!configured) {
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.secondaryContainer,
                    contentColor = MaterialTheme.colorScheme.onSecondaryContainer
                ),
                shape = RoundedCornerShape(18.dp)
            ) {
                Column(
                    modifier = Modifier.padding(18.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text("Finish setup", style = MaterialTheme.typography.titleMedium)
                    Text(
                        "Add your tunnel domain, server public key, and at least one DNS resolver before connecting.",
                        style = MaterialTheme.typography.bodyMedium
                    )
                    FilledTonalButton(onClick = onOpenSettings) {
                        Icon(Icons.Filled.Settings, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Text("Open settings")
                    }
                }
            }
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            MetricCard(
                modifier = Modifier.weight(1f),
                label = "Uptime",
                value = if (connected) formatDuration(snapshot.uptimeMs) else "—"
            )
            MetricCard(
                modifier = Modifier.weight(1f),
                label = "Connections",
                value = if (connected) snapshot.activeConnections.toString() else "0"
            )
            MetricCard(
                modifier = Modifier.weight(1f),
                label = "DNS avg",
                value = if (connected) formatRtt(snapshot.avgRttMs) else "—"
            )
        }

        SectionCard(title = "Connection") {
            InfoRow("Tunnel domain", settings.domain.ifBlank { "Not set" })
            InfoRow("Routing", routeSummary(settings))
            InfoRow("LAN bypass", if (settings.bypassLan) "On" else "Off")
            InfoRow("DNS resolvers", "${com.example.dnstt.data.SettingsStore.splitResolvers(settings.resolvers).size} configured")
            InfoRow(
                "Upstream proxy",
                if (settings.socksUsername.isNotBlank()) "SOCKS5 with authentication" else "SOCKS5"
            )
            HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp))
            Text(
                text = "dnstt-server must forward streams to a SOCKS5 proxy. TCP connections and DNS queries are carried through the encrypted tunnel; other UDP traffic is not forwarded.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
    }
}

@Composable
private fun ConnectionHeroCard(
    settings: AppSettings,
    snapshot: TunnelSnapshot,
    connected: Boolean,
    onRequestStart: () -> Unit,
    onStop: () -> Unit,
    onReconnect: () -> Unit
) {
    val phase = snapshot.phase
    val container = when {
        connected -> MaterialTheme.colorScheme.primaryContainer
        phase == "error" -> MaterialTheme.colorScheme.errorContainer
        phase == "connecting" -> MaterialTheme.colorScheme.secondaryContainer
        else -> MaterialTheme.colorScheme.surfaceVariant
    }
    val content = when {
        connected -> MaterialTheme.colorScheme.onPrimaryContainer
        phase == "error" -> MaterialTheme.colorScheme.onErrorContainer
        phase == "connecting" -> MaterialTheme.colorScheme.onSecondaryContainer
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }
    val icon = when {
        connected -> Icons.Filled.Lock
        phase == "error" -> Icons.Filled.Warning
        phase == "connecting" -> Icons.Filled.Refresh
        else -> Icons.Filled.PlayArrow
    }

    Card(
        colors = CardDefaults.cardColors(containerColor = container, contentColor = content),
        shape = RoundedCornerShape(24.dp),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(22.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(68.dp)
                    .background(
                        color = MaterialTheme.colorScheme.surface.copy(alpha = 0.55f),
                        shape = CircleShape
                    ),
                contentAlignment = Alignment.Center
            ) {
                if (phase == "connecting") {
                    CircularProgressIndicator(
                        modifier = Modifier.size(30.dp),
                        strokeWidth = 3.dp,
                        color = content
                    )
                } else {
                    Icon(icon, contentDescription = null, modifier = Modifier.size(34.dp))
                }
            }
            Text(
                text = phaseLabel(phase),
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.SemiBold
            )
            Text(
                text = when {
                    connected -> "Traffic is protected through ${snapshot.domain.ifBlank { settings.domain.ifBlank { "the tunnel" } }}"
                    phase == "connecting" -> "Negotiating dnstt session. The VPN interface starts after the handshake."
                    phase == "error" -> "The VPN could not start."
                    else -> "Connect to establish the tunnel and start the VPN interface."
                },
                style = MaterialTheme.typography.bodyMedium,
                textAlign = TextAlign.Center,
                color = content.copy(alpha = 0.86f)
            )
            if (snapshot.error.isNotBlank() && phase == "error") {
                Surface(
                    shape = RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.surface.copy(alpha = 0.55f),
                    contentColor = content
                ) {
                    Text(
                        text = snapshot.error,
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp)
                    )
                }
            }
            Spacer(Modifier.height(4.dp))
            when {
                connected -> {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        OutlinedButton(
                            onClick = onStop,
                            modifier = Modifier.weight(1f).height(50.dp)
                        ) {
                            Text("Disconnect")
                        }
                        FilledTonalButton(
                            onClick = onReconnect,
                            modifier = Modifier.weight(1f).height(50.dp)
                        ) {
                            Icon(Icons.Filled.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("Reconnect")
                        }
                    }
                }
                phase == "connecting" -> {
                    OutlinedButton(
                        onClick = onStop,
                        modifier = Modifier.fillMaxWidth().height(50.dp)
                    ) {
                        Text("Cancel")
                    }
                }
                phase == "error" -> {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        OutlinedButton(
                            onClick = onStop,
                            modifier = Modifier.weight(1f).height(50.dp)
                        ) {
                            Text("Stop")
                        }
                        Button(
                            onClick = onRequestStart,
                            modifier = Modifier.weight(1f).height(50.dp)
                        ) {
                            Text("Try again")
                        }
                    }
                }
                else -> {
                    Button(
                        onClick = onRequestStart,
                        modifier = Modifier.fillMaxWidth().height(52.dp)
                    ) {
                        Icon(Icons.Filled.Lock, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Text("Connect")
                    }
                }
            }
        }
    }
}

@Composable
fun PhasePill(phase: String, vpnActive: Boolean) {
    val (label, color, contentColor) = when {
        phase == "connected" && vpnActive -> Triple(
            "Connected",
            MaterialTheme.colorScheme.primary,
            MaterialTheme.colorScheme.onPrimary
        )
        phase == "connecting" -> Triple(
            "Connecting",
            MaterialTheme.colorScheme.secondaryContainer,
            MaterialTheme.colorScheme.onSecondaryContainer
        )
        phase == "error" -> Triple(
            "Error",
            MaterialTheme.colorScheme.errorContainer,
            MaterialTheme.colorScheme.onErrorContainer
        )
        else -> Triple(
            "Off",
            MaterialTheme.colorScheme.surfaceVariant,
            MaterialTheme.colorScheme.onSurfaceVariant
        )
    }
    Surface(shape = RoundedCornerShape(50), color = color, contentColor = contentColor) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium,
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp)
        )
    }
}

@Composable
fun MetricCard(modifier: Modifier = Modifier, label: String, value: String) {
    Card(
        modifier = modifier,
        shape = RoundedCornerShape(16.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant)
    ) {
        Column(modifier = Modifier.padding(horizontal = 12.dp, vertical = 12.dp)) {
            Text(
                text = label,
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Spacer(Modifier.height(4.dp))
            Text(
                text = value,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
fun SectionCard(title: String, content: @Composable ColumnScope.() -> Unit) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(
                text = title,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(Modifier.height(8.dp))
            content()
        }
    }
}

@Composable
fun InfoRow(label: String, value: String) {
    Row(
        modifier = Modifier.fillMaxWidth().padding(vertical = 5.dp),
        verticalAlignment = Alignment.Top
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.weight(0.42f)
        )
        Text(
            text = value,
            style = MaterialTheme.typography.bodyMedium,
            textAlign = TextAlign.End,
            modifier = Modifier.weight(0.58f)
        )
    }
}

fun phaseLabel(phase: String): String = when (phase) {
    "connected" -> "Connected"
    "connecting" -> "Connecting"
    "error" -> "Connection error"
    "stopped" -> "Disconnected"
    else -> phase.replaceFirstChar { it.uppercase() }
}

fun routeSummary(settings: AppSettings): String = when {
    settings.routeMode == "split" -> "Split tunnel (${settings.splitMode})"
    settings.bypassLan -> "All traffic · LAN bypassed"
    else -> "All traffic"
}

fun formatDuration(ms: Long): String {
    val total = (ms / 1000).coerceAtLeast(0)
    val hours = total / 3600
    val minutes = (total % 3600) / 60
    val seconds = total % 60
    return if (hours > 0) {
        String.format(Locale.US, "%d:%02d:%02d", hours, minutes, seconds)
    } else {
        String.format(Locale.US, "%02d:%02d", minutes, seconds)
    }
}

fun formatBytes(bytes: Long): String {
    val value = bytes.coerceAtLeast(0).toDouble()
    return when {
        value >= 1024 * 1024 * 1024 -> String.format(Locale.US, "%.2f GB", value / (1024 * 1024 * 1024))
        value >= 1024 * 1024 -> String.format(Locale.US, "%.1f MB", value / (1024 * 1024))
        value >= 1024 -> String.format(Locale.US, "%.1f KB", value / 1024)
        else -> "${bytes.coerceAtLeast(0)} B"
    }
}

fun formatRtt(ms: Double): String =
    if (ms <= 0.0) "—" else String.format(Locale.US, "%.0f ms", ms)
