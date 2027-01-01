package com.example.dnstt.ui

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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.example.dnstt.data.AppSettings
import com.example.dnstt.data.ClonePreset
import com.example.dnstt.data.SettingsStore
import com.example.dnstt.data.TunnelProfile
import com.example.dnstt.tunnel.ResolverSnapshot
import com.example.dnstt.tunnel.TunnelSnapshot
import java.util.Locale

@Composable
fun DnsttTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    MaterialTheme(
        colorScheme = if (dark) darkColorScheme() else lightColorScheme(),
        content = content
    )
}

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
    var selectedTab by rememberSaveable { mutableStateOf(0) }
    val activeProfile = profiles.firstOrNull { it.id == activeProfileId }
    val modeLabel = when (settings.routeMode) {
        "full" -> "Full route"
        "split" -> "Split (${settings.splitMode})"
        else -> "Proxy mode"
    }
    val navItems = listOf("Home", "Profiles", "Config", "Monitor")

    Scaffold(
        modifier = Modifier.fillMaxSize(),
        bottomBar = {
            NavigationBar {
                navItems.forEachIndexed { index, label ->
                    NavigationBarItem(
                        selected = selectedTab == index,
                        onClick = { selectedTab = index },
                        icon = { Text(label.take(1), style = MaterialTheme.typography.labelLarge) },
                        label = { Text(label) }
                    )
                }
            }
        }
    ) { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(horizontal = 16.dp, vertical = 10.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text("dnstt tunnel", style = MaterialTheme.typography.titleLarge)
                    Text(
                        "${activeProfile?.name ?: "Custom config"} · $modeLabel",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
                Text(
                    snapshot.phase.replaceFirstChar { it.uppercase() },
                    style = MaterialTheme.typography.labelMedium,
                    color = when (snapshot.phase) {
                        "connected" -> MaterialTheme.colorScheme.primary
                        "error" -> MaterialTheme.colorScheme.error
                        else -> MaterialTheme.colorScheme.onSurfaceVariant
                    }
                )
            }
            Spacer(Modifier.height(10.dp))
            message?.let { msg ->
                Card(
                    colors = CardDefaults.cardColors(
                        containerColor = MaterialTheme.colorScheme.secondaryContainer,
                        contentColor = MaterialTheme.colorScheme.onSecondaryContainer
                    )
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(msg, style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f))
                        TextButton(onClick = { viewModel.clearActionMessage() }) {
                            Text("Dismiss")
                        }
                    }
                }
                Spacer(Modifier.height(8.dp))
            }
            Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
                when (selectedTab) {
                    0 -> DashboardScreen(snapshot, settings, viewModel, onRequestStart)
                    1 -> ProfilesScreen(profiles, activeProfileId, viewModel)
                    2 -> ConfigScreen(settings, snapshot, viewModel)
                    else -> MonitorScreen(snapshot, viewModel)
                }
            }
        }
    }
}

@Composable
private fun ScreenColumn(content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(12.dp),
        content = content
    )
}

@Composable
private fun PhaseCard(snapshot: TunnelSnapshot) {
    val phase = snapshot.phase
    val label = when (phase) {
        "connected" -> "Connected"
        "connecting" -> "Connecting..."
        "error" -> "Error"
        else -> "Stopped"
    }
    val container = when (phase) {
        "connected" -> MaterialTheme.colorScheme.primaryContainer
        "connecting" -> MaterialTheme.colorScheme.secondaryContainer
        "error" -> MaterialTheme.colorScheme.errorContainer
        else -> MaterialTheme.colorScheme.surfaceVariant
    }
    val content = when (phase) {
        "connected" -> MaterialTheme.colorScheme.onPrimaryContainer
        "connecting" -> MaterialTheme.colorScheme.onSecondaryContainer
        "error" -> MaterialTheme.colorScheme.onErrorContainer
        else -> MaterialTheme.colorScheme.onSurfaceVariant
    }
    Card(colors = CardDefaults.cardColors(containerColor = container, contentColor = content)) {
        Column(modifier = Modifier.fillMaxWidth().padding(16.dp)) {
            Text(label, style = MaterialTheme.typography.titleLarge)
            if (snapshot.error.isNotBlank()) {
                Spacer(Modifier.height(4.dp))
                Text(snapshot.error, style = MaterialTheme.typography.bodySmall)
            }
        }
    }
}

@Composable
private fun ControlButtons(
    snapshot: TunnelSnapshot,
    viewModel: DnsttViewModel,
    onRequestStart: () -> Unit = { viewModel.startTunnel() }
) {
    val active = snapshot.phase == "connected" || snapshot.phase == "connecting"
    Button(
        onClick = onRequestStart,
        enabled = !active,
        modifier = Modifier.fillMaxWidth()
    ) {
        Text(if (snapshot.phase == "connecting") "Connecting..." else "Connect")
    }
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
        OutlinedButton(
            onClick = { viewModel.restartTunnel() },
            modifier = Modifier.weight(1f)
        ) {
            Text("Reconnect")
        }
        OutlinedButton(
            onClick = { viewModel.stopTunnel() },
            enabled = snapshot.phase != "stopped",
            modifier = Modifier.weight(1f)
        ) {
            Text("Disconnect")
        }
    }
}

@Composable
private fun DashboardScreen(
    snapshot: TunnelSnapshot,
    settings: AppSettings,
    viewModel: DnsttViewModel,
    onRequestStart: () -> Unit
) {
    val modeSummary = when (settings.routeMode) {
        "full" -> if (settings.bypassLan) "Full route (LAN bypassed)" else "Full route (all traffic)"
        "split" -> "Split tunnel (${settings.splitMode})"
        else -> "Local TCP proxy mode"
    }
    ScreenColumn {
        PhaseCard(snapshot)
        ControlButtons(snapshot, viewModel, onRequestStart)
        Card {
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text("Session summary", style = MaterialTheme.typography.titleMedium)
                InfoRow("Route mode", modeSummary)
                InfoRow(
                    "Domain",
                    snapshot.domain.ifBlank {
                        settings.domain.ifBlank { "not configured" }
                    }
                )
                InfoRow(
                    "Local listener",
                    snapshot.listenAddress.ifBlank { "stopped" }
                )
                InfoRow("Uptime", formatDuration(snapshot.uptimeMs))
                InfoRow("Active connections", snapshot.activeLocalConns.toString())
                InfoRow("Active streams", snapshot.activeStreams.toString())
                InfoRow(
                    "DNS exchanges",
                    "${snapshot.responsesReceived} / ${snapshot.queriesAttempted}"
                )
                InfoRow("Average DNS RTT", formatMs(snapshot.avgRttMs))
            }
        }
        Card {
            Column(Modifier.fillMaxWidth().padding(16.dp)) {
                Text("Mode & forwarding note", style = MaterialTheme.typography.titleSmall)
                Spacer(Modifier.height(4.dp))
                Text(
                    "Full route and split-tunnel modes establish an Android VpnService TUN " +
                        "interface with your configured routes and per-app rules (always excluding " +
                        "this app to prevent DNS loops). The local TCP forwarder on " +
                        "127.0.0.1:${settings.listenPort} remains active alongside it.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        }
    }
}

@Composable
private fun ConfigScreen(
    settings: AppSettings,
    snapshot: TunnelSnapshot,
    viewModel: DnsttViewModel
) {
    var subTab by rememberSaveable { mutableStateOf(0) }
    val subTabs = listOf("Server", "DNS", "Routing & Engine")
    Column(modifier = Modifier.fillMaxSize()) {
        LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            itemsIndexed(subTabs) { idx, label ->
                FilterChip(
                    selected = subTab == idx,
                    onClick = { subTab = idx },
                    label = { Text(label) }
                )
            }
        }
        Spacer(Modifier.height(8.dp))
        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            when (subTab) {
                0 -> ServerScreen(settings, viewModel)
                1 -> ResolverScreen(settings, snapshot, viewModel)
                else -> SettingsScreen(settings, viewModel)
            }
        }
    }
}

@Composable
private fun MonitorScreen(
    snapshot: TunnelSnapshot,
    viewModel: DnsttViewModel
) {
    var subTab by rememberSaveable { mutableStateOf(0) }
    val subTabs = listOf("Stats", "Logs")
    Column(modifier = Modifier.fillMaxSize()) {
        LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            itemsIndexed(subTabs) { idx, label ->
                FilterChip(
                    selected = subTab == idx,
                    onClick = { subTab = idx },
                    label = { Text(label) }
                )
            }
        }
        Spacer(Modifier.height(8.dp))
        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            when (subTab) {
                0 -> StatsScreen(snapshot)
                else -> LogsScreen(snapshot, viewModel)
            }
        }
    }
}

@Composable
private fun ConnectionScreen(snapshot: TunnelSnapshot, viewModel: DnsttViewModel) {
    ScreenColumn {
        PhaseCard(snapshot)
        Card {
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text("Connection controls", style = MaterialTheme.typography.titleMedium)
                InfoRow("Phase", snapshot.phase)
                InfoRow("Local address", snapshot.listenAddress.ifBlank { "not listening" })
                InfoRow("Active local connections", snapshot.activeLocalConns.toString())
                InfoRow("Active tunnel streams", snapshot.activeStreams.toString())
                InfoRow("Connected since", snapshot.connectedAt.ifBlank { "-" })
            }
        }
        ControlButtons(snapshot, viewModel)
        Card {
            Column(Modifier.fillMaxWidth().padding(16.dp)) {
                Text("Forwarding traffic", style = MaterialTheme.typography.titleSmall)
                Spacer(Modifier.height(4.dp))
                Text(
                    "Use adb forward tcp:<port> tcp:<port> to reach the on-device " +
                        "loopback listener from a desktop, or connect a local app to " +
                        "127.0.0.1:<port>. A new tunnel stream is opened for every TCP " +
                        "connection and forwarded by dnstt-server to its configured " +
                        "upstream TCP address. Multiple streams share one Noise/KCP " +
                        "session; resolver failover is sequential, not multipath.",
                    style = MaterialTheme.typography.bodySmall
                )
            }
        }
    }
}

@Composable
private fun ProfilesScreen(
    profiles: List<TunnelProfile>,
    activeProfileId: String,
    viewModel: DnsttViewModel
) {
    var newName by rememberSaveable { mutableStateOf("") }
    var selectedPreset by remember { mutableStateOf(ClonePreset.EXACT) }
    var editingId by remember { mutableStateOf<String?>(null) }
    var editingName by remember { mutableStateOf("") }

    ScreenColumn {
        Card {
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Text("Profile management", style = MaterialTheme.typography.titleMedium)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    OutlinedTextField(
                        value = newName,
                        onValueChange = { newName = it },
                        label = { Text("New profile name") },
                        placeholder = { Text("e.g. Work, Home, Backup") },
                        singleLine = true,
                        modifier = Modifier.weight(1f)
                    )
                    Spacer(Modifier.width(8.dp))
                    Button(onClick = {
                        viewModel.createProfile(newName)
                        newName = ""
                    }) {
                        Text("Create")
                    }
                }
                Text(
                    "Quick clone preset (used when you tap Clone on any profile):",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    itemsIndexed(ClonePreset.entries) { _, preset ->
                        FilterChip(
                            selected = selectedPreset == preset,
                            onClick = { selectedPreset = preset },
                            label = { Text(preset.label) }
                        )
                    }
                }
            }
        }
        if (profiles.isEmpty()) {
            Text(
                "No saved profiles yet. Create one above to save your current settings.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
        profiles.forEach { profile ->
            val isActive = profile.id == activeProfileId
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = if (isActive) {
                        MaterialTheme.colorScheme.primaryContainer
                    } else {
                        MaterialTheme.colorScheme.surfaceVariant
                    }
                )
            ) {
                Column(
                    modifier = Modifier.fillMaxWidth().padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (editingId == profile.id) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            OutlinedTextField(
                                value = editingName,
                                onValueChange = { editingName = it },
                                label = { Text("Rename profile") },
                                singleLine = true,
                                modifier = Modifier.weight(1f)
                            )
                            Spacer(Modifier.width(8.dp))
                            TextButton(onClick = {
                                viewModel.renameProfile(profile.id, editingName)
                                editingId = null
                            }) { Text("Save") }
                            TextButton(onClick = { editingId = null }) { Text("Cancel") }
                        }
                    } else {
                        Text(
                            if (isActive) "${profile.name} (Active)" else profile.name,
                            style = MaterialTheme.typography.titleSmall
                        )
                    }
                    if (profile.clonedFrom.isNotBlank()) {
                        Text(
                            "Cloned from: ${profile.clonedFrom}",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                    Text(
                        "Domain: ${profile.settings.domain.ifBlank { "not set" }} · " +
                            "Route: ${if (profile.settings.routeMode == "split") "Split (${profile.settings.splitMode})" else "Full"} · " +
                            "Max: ${profile.settings.maxOutstanding}",
                        style = MaterialTheme.typography.bodySmall
                    )
                    LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        item {
                            OutlinedButton(onClick = { viewModel.activateProfile(profile.id) }) {
                                Text("Load")
                            }
                        }
                        item {
                            OutlinedButton(onClick = { viewModel.saveCurrentToProfile(profile.id) }) {
                                Text("Update")
                            }
                        }
                        item {
                            OutlinedButton(onClick = {
                                editingId = profile.id
                                editingName = profile.name
                            }) {
                                Text("Rename")
                            }
                        }
                        item {
                            OutlinedButton(onClick = {
                                viewModel.cloneProfile(profile.id, selectedPreset)
                            }) {
                                Text("Clone")
                            }
                        }
                        item {
                            TextButton(onClick = { viewModel.deleteProfile(profile.id) }) {
                                Text("Delete")
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ServerScreen(settings: AppSettings, viewModel: DnsttViewModel) {
    ScreenColumn {
        Card {
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Text("Server configuration", style = MaterialTheme.typography.titleMedium)
                OutlinedTextField(
                    value = settings.domain,
                    onValueChange = { value ->
                        viewModel.updateSettings { it.copy(domain = value) }
                    },
                    label = { Text("Tunnel domain") },
                    supportingText = { Text("For example t.example.com") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                OutlinedTextField(
                    value = settings.publicKey,
                    onValueChange = { value ->
                        viewModel.updateSettings { it.copy(publicKey = value.trim()) }
                    },
                    label = { Text("Server public key (hex)") },
                    supportingText = { Text("64 hex digits from dnstt-server -gen-key") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                Text(
                    "Domain and key changes apply on the next Connect or Reconnect.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        }
        Card {
            val authModes = listOf("none", "auto", "password", "token", "pubkey", "socks5")
            val activeMode = settings.authMode.ifBlank { "none" }
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Text("Authentication (optional)", style = MaterialTheme.typography.titleMedium)
                Text(
                    "The server public key above authenticates the dnstt tunnel itself (Noise NK). " +
                        "Use these fields only if your upstream service requires stream-level auth. " +
                        "Auto uses password when supplied, otherwise token or client key.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    itemsIndexed(authModes) { _, mode ->
                        FilterChip(
                            selected = activeMode == mode,
                            onClick = { viewModel.updateSettings { it.copy(authMode = mode) } },
                            label = { Text(mode.replaceFirstChar { it.uppercase() }) }
                        )
                    }
                }
                if (activeMode != "none") {
                    OutlinedTextField(
                        value = settings.username,
                        onValueChange = { value ->
                            viewModel.updateSettings { it.copy(username = value) }
                        },
                        label = { Text("Username") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                if (activeMode in listOf("auto", "password", "socks5")) {
                    OutlinedTextField(
                        value = settings.password,
                        onValueChange = { value ->
                            viewModel.updateSettings { it.copy(password = value) }
                        },
                        label = { Text("Password") },
                        visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                if (activeMode in listOf("auto", "token")) {
                    OutlinedTextField(
                        value = settings.authToken,
                        onValueChange = { value ->
                            viewModel.updateSettings { it.copy(authToken = value) }
                        },
                        label = { Text("Auth token") },
                        visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                if (activeMode in listOf("auto", "pubkey")) {
                    OutlinedTextField(
                        value = settings.clientKey,
                        onValueChange = { value ->
                            viewModel.updateSettings { it.copy(clientKey = value.trim()) }
                        },
                        label = { Text("Client key / credential") },
                        supportingText = { Text("Optional fallback when no password is supplied") },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            }
        }
        Button(onClick = { viewModel.restartTunnel() }, modifier = Modifier.fillMaxWidth()) {
            Text("Apply and reconnect")
        }
    }
}

@Composable
private fun ResolverScreen(
    settings: AppSettings,
    snapshot: TunnelSnapshot,
    viewModel: DnsttViewModel
) {
    var newResolver by rememberSaveable { mutableStateOf("") }
    val resolvers = SettingsStore.splitResolvers(settings.resolvers)
    ScreenColumn {
        Card {
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text("DNS resolver management", style = MaterialTheme.typography.titleMedium)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    OutlinedTextField(
                        value = newResolver,
                        onValueChange = { newResolver = it },
                        label = { Text("Resolver") },
                        placeholder = { Text("1.1.1.1, tls://host:853, https://...") },
                        singleLine = true,
                        modifier = Modifier.weight(1f)
                    )
                    Spacer(Modifier.width(8.dp))
                    Button(onClick = {
                        if (viewModel.addResolver(newResolver)) newResolver = ""
                    }) {
                        Text("Add")
                    }
                }
                Text(
                    "Supported forms: host[:port] (UDP with TCP fallback on truncation), " +
                        "udp://, tcp://, tls:// / dot:// (DNS over TLS), and https:// " +
                        "(DNS over HTTPS). Add/remove applies to the live pool while " +
                        "connected and is persisted for the next connection.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                OutlinedButton(
                    onClick = { viewModel.resetResolverHealth() },
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Text("Reset resolver health")
                }
            }
        }
        if (resolvers.isEmpty()) {
            Text(
                "No resolvers configured. Add at least one before connecting.",
                color = MaterialTheme.colorScheme.error
            )
        }
        resolvers.forEach { address ->
            val health = snapshot.resolvers.firstOrNull { it.address == address }
            ResolverCard(
                address,
                health,
                onRemove = { viewModel.removeResolver(address) },
                showRemove = true
            )
        }
    }
}

@Composable
private fun ResolverCard(
    address: String,
    health: ResolverSnapshot?,
    onRemove: () -> Unit,
    showRemove: Boolean = true
) {
    Card {
        Column(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    address,
                    style = MaterialTheme.typography.titleSmall,
                    modifier = Modifier.weight(1f)
                )
                if (showRemove) {
                    TextButton(onClick = onRemove) { Text("Remove") }
                }
            }
            if (health == null) {
                Text(
                    "No traffic recorded yet",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            } else {
                InfoRow("Successes", health.successes.toString())
                InfoRow("Failures", health.failures.toString())
                InfoRow("Timeouts", health.timeouts.toString())
                InfoRow("Consecutive errors", health.consecutiveErrors.toString())
                InfoRow(
                    "Success rate",
                    String.format(Locale.US, "%.0f%%", health.successRate * 100.0)
                )
                InfoRow("Last RTT", formatMs(health.lastRttMs))
                InfoRow("Average RTT", formatMs(health.avgRttMs))
                if (health.cooldownMs > 0) {
                    InfoRow("Cooldown", "${health.cooldownMs} ms")
                }
            }
        }
    }
}

@Composable
private fun StatsScreen(snapshot: TunnelSnapshot) {
    ScreenColumn {
        Card {
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text("Connection statistics", style = MaterialTheme.typography.titleMedium)
                InfoRow("Phase", snapshot.phase)
                InfoRow("Uptime", formatDuration(snapshot.uptimeMs))
                InfoRow("Queries queued", snapshot.queriesQueued.toString())
                InfoRow("Queries attempted", snapshot.queriesAttempted.toString())
                InfoRow("Responses received", snapshot.responsesReceived.toString())
                InfoRow("Exchange errors", snapshot.exchangeErrors.toString())
                InfoRow("DNS timeouts", snapshot.timeouts.toString())
                InfoRow("Query queue drops", snapshot.queueDropped.toString())
                InfoRow("Response queue drops", snapshot.responseDropped.toString())
                HorizontalDivider(Modifier.padding(vertical = 4.dp))
                InfoRow("Opaque query bytes", snapshot.bytesQuery.toString())
                InfoRow("Opaque response bytes", snapshot.bytesResponse.toString())
                InfoRow("Last DNS RTT", formatMs(snapshot.lastRttMs))
                InfoRow("Average DNS RTT", formatMs(snapshot.avgRttMs))
                InfoRow("Adaptive pacer interval", formatMs(snapshot.pacerIntervalMs))
                InfoRow("Max in-flight exchanges", snapshot.maxInFlight.toString())
                InfoRow("Active tunnel streams", snapshot.activeStreams.toString())
                InfoRow("Active local connections", snapshot.activeLocalConns.toString())
            }
        }
        Text("Resolver health", style = MaterialTheme.typography.titleMedium)
        if (snapshot.resolvers.isEmpty()) {
            Text(
                "No resolver exchanges recorded yet.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
        snapshot.resolvers.forEach { health ->
            ResolverCard(health.address, health, onRemove = {}, showRemove = false)
        }
    }
}

@Composable
private fun LogsScreen(snapshot: TunnelSnapshot, viewModel: DnsttViewModel) {
    ScreenColumn {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                "Diagnostic logs (${snapshot.logs.size})",
                style = MaterialTheme.typography.titleMedium,
                modifier = Modifier.weight(1f)
            )
            TextButton(onClick = { viewModel.refresh() }) { Text("Refresh") }
            TextButton(onClick = { viewModel.clearLogs() }) { Text("Clear") }
        }
        Text(
            "Logs never include private keys, payloads, or credentials.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        if (snapshot.logs.isEmpty()) {
            Text(
                "No log entries yet.",
                style = MaterialTheme.typography.bodySmall
            )
        } else {
            snapshot.logs.asReversed().forEach { entry ->
                Text(
                    "${entry.time} [${entry.level}] ${entry.message}",
                    style = MaterialTheme.typography.bodySmall,
                    fontFamily = FontFamily.Monospace
                )
            }
        }
    }
}

@Composable
private fun SettingsScreen(settings: AppSettings, viewModel: DnsttViewModel) {
    ScreenColumn {
        Card {
            val isSplit = settings.routeMode == "split"
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Text("Routing & split tunneling", style = MaterialTheme.typography.titleMedium)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(
                        selected = !isSplit,
                        onClick = { viewModel.updateSettings { it.copy(routeMode = "full") } },
                        label = { Text("Full route") }
                    )
                    FilterChip(
                        selected = isSplit,
                        onClick = { viewModel.updateSettings { it.copy(routeMode = "split") } },
                        label = { Text("Split tunneling") }
                    )
                }
                SwitchRow(
                    label = "Bypass LAN / private subnets",
                    checked = settings.bypassLan,
                    onCheckedChange = { value ->
                        viewModel.updateSettings { it.copy(bypassLan = value) }
                    }
                )
                if (isSplit) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilterChip(
                            selected = settings.splitMode != "include",
                            onClick = { viewModel.updateSettings { it.copy(splitMode = "exclude") } },
                            label = { Text("Exclude listed") }
                        )
                        FilterChip(
                            selected = settings.splitMode == "include",
                            onClick = { viewModel.updateSettings { it.copy(splitMode = "include") } },
                            label = { Text("Include only listed") }
                        )
                    }
                    OutlinedTextField(
                        value = settings.splitApps,
                        onValueChange = { value ->
                            viewModel.updateSettings { it.copy(splitApps = value) }
                        },
                        label = { Text("App package names") },
                        supportingText = { Text("Comma or newline separated (e.g. com.example.app)") },
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = settings.splitCidrs,
                        onValueChange = { value ->
                            viewModel.updateSettings { it.copy(splitCidrs = value) }
                        },
                        label = { Text("IP / CIDR ranges") },
                        supportingText = { Text("Comma or newline separated (e.g. 192.168.0.0/16, 10.0.0.0/8)") },
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                Text(
                    "Note: saved per profile. Current build runs in local TCP forwarder " +
                        "(proxy) mode; routing/split-tunnel policies apply when full-device TUN mode is enabled.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        }
        Card {
            Column(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Text("Settings", style = MaterialTheme.typography.titleMedium)
                NumberSetting(
                    label = "Local listen port",
                    value = settings.listenPort,
                    min = 1024,
                    max = 65535,
                    onChange = { value ->
                        viewModel.updateSettings { it.copy(listenPort = value) }
                    }
                )
                NumberSetting(
                    label = "Max outstanding DNS exchanges",
                    value = settings.maxOutstanding,
                    min = 1,
                    max = 1024,
                    onChange = { value ->
                        viewModel.updateSettings { it.copy(maxOutstanding = value) }
                    }
                )
                NumberSetting(
                    label = "Fixed query interval (ms, 0 = off)",
                    value = settings.queryIntervalMs,
                    min = 0,
                    max = 60000,
                    onChange = { value ->
                        viewModel.updateSettings { it.copy(queryIntervalMs = value) }
                    }
                )
                SwitchRow(
                    label = "Adaptive pacing (AIMD-style client-side delay)",
                    checked = settings.adaptivePacing,
                    onCheckedChange = { value ->
                        viewModel.updateSettings { it.copy(adaptivePacing = value) }
                    }
                )
                NumberSetting(
                    label = "Query timeout (ms)",
                    value = settings.queryTimeoutMs,
                    min = 1000,
                    max = 300000,
                    onChange = { value ->
                        viewModel.updateSettings { it.copy(queryTimeoutMs = value) }
                    }
                )
                NumberSetting(
                    label = "Connect timeout (ms)",
                    value = settings.connectTimeoutMs,
                    min = 1000,
                    max = 300000,
                    onChange = { value ->
                        viewModel.updateSettings { it.copy(connectTimeoutMs = value) }
                    }
                )
                SwitchRow(
                    label = "Auto-retry failed connections every 5 s",
                    checked = settings.autoReconnect,
                    onCheckedChange = { value ->
                        viewModel.updateSettings { it.copy(autoReconnect = value) }
                    }
                )
                Text(
                    "Pacing, timeouts, concurrency, listen port, and auto-retry " +
                        "apply on the next Connect or Reconnect. Compression is not " +
                        "supported by the wire protocol and remains disabled.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        }
    }
}

@Composable
private fun NumberSetting(
    label: String,
    value: Int,
    min: Int,
    max: Int,
    onChange: (Int) -> Unit
) {
    var text by remember(value) { mutableStateOf(value.toString()) }
    OutlinedTextField(
        value = text,
        onValueChange = { updated ->
            text = updated.filter { it.isDigit() }.take(7)
            val parsed = text.toIntOrNull()
            if (parsed != null && parsed in min..max) {
                onChange(parsed)
            }
        },
        label = { Text(label) },
        supportingText = { Text("$min - $max") },
        singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
        modifier = Modifier.fillMaxWidth()
    )
}

@Composable
private fun SwitchRow(
    label: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(label, modifier = Modifier.weight(1f))
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}

@Composable
private fun InfoRow(label: String, value: String) {
    Row(modifier = Modifier.fillMaxWidth()) {
        Text(
            label,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.weight(1f)
        )
        Text(
            value,
            style = MaterialTheme.typography.bodyMedium,
            textAlign = TextAlign.End,
            modifier = Modifier.weight(1.4f)
        )
    }
}

private fun formatMs(value: Double): String =
    String.format(Locale.US, "%.1f ms", value)

private fun formatDuration(ms: Long): String {
    if (ms <= 0) return "0 s"
    val totalSeconds = ms / 1000
    val hours = totalSeconds / 3600
    val minutes = (totalSeconds % 3600) / 60
    val seconds = totalSeconds % 60
    return if (hours > 0) {
        String.format(Locale.US, "%dh %02dm %02ds", hours, minutes, seconds)
    } else {
        String.format(Locale.US, "%dm %02ds", minutes, seconds)
    }
}
