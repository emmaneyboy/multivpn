package com.example.dnstt.ui

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material3.Button
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.example.dnstt.data.AppSettings
import com.example.dnstt.data.SettingsStore
import com.example.dnstt.tunnel.TunnelSnapshot
import java.util.Locale

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen(
    settings: AppSettings,
    snapshot: TunnelSnapshot,
    activeProfileName: String?,
    viewModel: DnsttViewModel
) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val tabs = listOf("Server", "DNS", "Routing", "Engine")
    val running = snapshot.phase == "connected" || snapshot.phase == "connecting"

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Column {
            Text(
                text = "Settings",
                style = MaterialTheme.typography.headlineSmall,
                fontWeight = FontWeight.SemiBold
            )
            Text(
                text = activeProfileName?.let { "Editing $it" } ?: "Custom configuration",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            tabs.forEachIndexed { index, label ->
                FilterChip(
                    selected = tab == index,
                    onClick = { tab = index },
                    label = { Text(label) }
                )
            }
        }

        if (running) {
            Surface(
                shape = androidx.compose.foundation.shape.RoundedCornerShape(12.dp),
                color = MaterialTheme.colorScheme.secondaryContainer,
                contentColor = MaterialTheme.colorScheme.onSecondaryContainer
            ) {
                Text(
                    text = "The tunnel is active. Reconnect to apply changed settings.",
                    style = MaterialTheme.typography.bodySmall,
                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp)
                )
            }
        }

        when (tab) {
            0 -> ServerSettings(settings, viewModel)
            1 -> DnsSettings(settings, snapshot, viewModel)
            2 -> RoutingSettings(settings, viewModel)
            else -> EngineSettings(settings, viewModel)
        }
        Spacer(Modifier.height(8.dp))
    }
}

@Composable
private fun ServerSettings(settings: AppSettings, viewModel: DnsttViewModel) {
    SectionCard(title = "Server") {
        OutlinedTextField(
            value = settings.domain,
            onValueChange = { value -> viewModel.updateSettings { it.copy(domain = value.trim()) } },
            label = { Text("Tunnel domain") },
            placeholder = { Text("t.example.com") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
            supportingText = { Text("DNS domain delegated to your dnstt-server.") }
        )
        Spacer(Modifier.height(10.dp))
        OutlinedTextField(
            value = settings.publicKey,
            onValueChange = { value -> viewModel.updateSettings { it.copy(publicKey = value.trim()) } },
            label = { Text("Server public key") },
            placeholder = { Text("64 hex characters") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
            supportingText = { Text("Public key printed by dnstt-server -gen-key.") }
        )
        HorizontalDivider(modifier = Modifier.padding(vertical = 14.dp))
        Text(
            text = "Upstream SOCKS5 proxy",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold
        )
        Spacer(Modifier.height(4.dp))
        Text(
            text = "dnstt-server forwards every tunnel stream to one TCP upstream. Run a SOCKS5 proxy there (for example 127.0.0.1:1080) and point dnstt-server at it; the app sends SOCKS5 CONNECT for each connection.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        Spacer(Modifier.height(10.dp))
        OutlinedTextField(
            value = settings.socksUsername,
            onValueChange = { value -> viewModel.updateSettings { it.copy(socksUsername = value) } },
            label = { Text("SOCKS5 username") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth()
        )
        Spacer(Modifier.height(8.dp))
        OutlinedTextField(
            value = settings.socksPassword,
            onValueChange = { value -> viewModel.updateSettings { it.copy(socksPassword = value) } },
            label = { Text("SOCKS5 password") },
            singleLine = true,
            visualTransformation = PasswordVisualTransformation(),
            modifier = Modifier.fillMaxWidth(),
            supportingText = { Text("Leave both fields empty when the proxy allows no authentication.") }
        )
    }
}

@Composable
private fun DnsSettings(
    settings: AppSettings,
    snapshot: TunnelSnapshot,
    viewModel: DnsttViewModel
) {
    var newResolver by rememberSaveable { mutableStateOf("") }
    val resolvers = SettingsStore.splitResolvers(settings.resolvers)

    SectionCard(title = "DNS resolvers") {
        Text(
            text = "App DNS queries are answered through these servers. The same resolver pool also carries the dnstt tunnel, so every DNS exchange is shared but tracked separately.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        Spacer(Modifier.height(10.dp))
        OutlinedTextField(
            value = newResolver,
            onValueChange = { newResolver = it },
            label = { Text("Add resolver") },
            placeholder = { Text("1.1.1.1, tls://dns.example:853, https://…") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
            supportingText = { Text("Accepts host[:port], udp://, tcp://, tls://, or https:// URLs.") }
        )
        Spacer(Modifier.height(8.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            TextButton(onClick = viewModel::resetResolverHealth) {
                Text("Reset health")
            }
            Button(
                onClick = {
                    if (viewModel.addResolver(newResolver)) {
                        newResolver = ""
                    }
                },
                enabled = newResolver.isNotBlank()
            ) {
                Icon(Icons.Filled.Add, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
                Text("Add")
            }
        }
        HorizontalDivider(modifier = Modifier.padding(vertical = 10.dp))
        if (resolvers.isEmpty()) {
            Text(
                text = "No resolvers configured.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        } else {
            resolvers.forEach { resolver ->
                val health = snapshot.resolvers.firstOrNull { it.address == resolver }
                Surface(
                    shape = androidx.compose.foundation.shape.RoundedCornerShape(12.dp),
                    color = MaterialTheme.colorScheme.surface,
                    modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp)
                ) {
                    Row(
                        modifier = Modifier.padding(start = 12.dp, end = 4.dp, top = 8.dp, bottom = 8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = resolver,
                                style = MaterialTheme.typography.bodyMedium,
                                fontWeight = FontWeight.Medium
                            )
                            if (health != null) {
                                val rate = String.format(Locale.US, "%.0f%%", health.successRate * 100.0)
                                val cooldown = if (health.cooldownMs > 0) " · cooldown ${health.cooldownMs} ms" else ""
                                Text(
                                    text = "Success $rate · avg ${formatRtt(health.avgRttMs)} · ${health.consecutiveErrors} errors$cooldown",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        }
                        IconButton(onClick = { viewModel.removeResolver(resolver) }) {
                            Icon(Icons.Filled.Delete, contentDescription = "Remove $resolver")
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun RoutingSettings(settings: AppSettings, viewModel: DnsttViewModel) {
    val isSplit = settings.routeMode == "split"
    SectionCard(title = "VPN routing") {
        Text("Routing mode", style = MaterialTheme.typography.labelLarge)
        Spacer(Modifier.height(6.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            FilterChip(
                selected = !isSplit,
                onClick = { viewModel.updateSettings { it.copy(routeMode = "full") } },
                label = { Text("All traffic") }
            )
            FilterChip(
                selected = isSplit,
                onClick = { viewModel.updateSettings { it.copy(routeMode = "split") } },
                label = { Text("Split tunnel") }
            )
        }
        Spacer(Modifier.height(10.dp))
        SwitchRow(
            title = "Bypass LAN",
            subtitle = "Keep private and link-local destinations outside the VPN.",
            checked = settings.bypassLan,
            onCheckedChange = { value -> viewModel.updateSettings { it.copy(bypassLan = value) } }
        )
        if (isSplit) {
            HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp))
            Text("App policy", style = MaterialTheme.typography.labelLarge)
            Spacer(Modifier.height(6.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(
                    selected = settings.splitMode != "include",
                    onClick = { viewModel.updateSettings { it.copy(splitMode = "exclude") } },
                    label = { Text("Exclude listed") }
                )
                FilterChip(
                    selected = settings.splitMode == "include",
                    onClick = { viewModel.updateSettings { it.copy(splitMode = "include") } },
                    label = { Text("Only listed") }
                )
            }
            Spacer(Modifier.height(8.dp))
            OutlinedTextField(
                value = settings.splitApps,
                onValueChange = { value -> viewModel.updateSettings { it.copy(splitApps = value) } },
                label = { Text("App packages") },
                placeholder = { Text("com.example.browser, com.example.chat") },
                modifier = Modifier.fillMaxWidth(),
                maxLines = 4,
                supportingText = {
                    Text(
                        if (settings.splitMode == "include") {
                            "Only installed apps listed here use the VPN. Leave empty to include all apps."
                        } else {
                            "Listed apps bypass the VPN. Leave empty to route all apps."
                        }
                    )
                }
            )
            Spacer(Modifier.height(8.dp))
            OutlinedTextField(
                value = settings.splitCidrs,
                onValueChange = { value -> viewModel.updateSettings { it.copy(splitCidrs = value) } },
                label = { Text("Destination CIDRs") },
                placeholder = { Text("10.0.0.0/8, 2001:db8::/32") },
                modifier = Modifier.fillMaxWidth(),
                maxLines = 4,
                supportingText = { Text("Optional. Leave empty to use the full routing policy above.") }
            )
        }
    }
}

@Composable
private fun EngineSettings(settings: AppSettings, viewModel: DnsttViewModel) {
    SectionCard(title = "Tunnel engine") {
        IntSettingField(
            label = "Max outstanding queries",
            value = settings.maxOutstanding,
            min = 1,
            max = 1024,
            supportingText = "Concurrent DNS exchanges carrying the tunnel (1–1024).",
            onChange = { value -> viewModel.updateSettings { it.copy(maxOutstanding = value) } }
        )
        Spacer(Modifier.height(8.dp))
        IntSettingField(
            label = "Query interval (ms)",
            value = settings.queryIntervalMs,
            min = 0,
            max = 60000,
            supportingText = "Fixed minimum spacing between exchanges. 0 disables pacing.",
            onChange = { value -> viewModel.updateSettings { it.copy(queryIntervalMs = value) } }
        )
        Spacer(Modifier.height(8.dp))
        IntSettingField(
            label = "Query timeout (ms)",
            value = settings.queryTimeoutMs,
            min = 1000,
            max = 120000,
            supportingText = "Per-exchange timeout.",
            onChange = { value -> viewModel.updateSettings { it.copy(queryTimeoutMs = value) } }
        )
        Spacer(Modifier.height(8.dp))
        IntSettingField(
            label = "Handshake timeout (ms)",
            value = settings.connectTimeoutMs,
            min = 1000,
            max = 300000,
            supportingText = "Maximum time for the dnstt Noise session handshake.",
            onChange = { value -> viewModel.updateSettings { it.copy(connectTimeoutMs = value) } }
        )
        HorizontalDivider(modifier = Modifier.padding(vertical = 12.dp))
        SwitchRow(
            title = "Adaptive pacing",
            subtitle = "Client-side AIMD spacing when queries fail.",
            checked = settings.adaptivePacing,
            onCheckedChange = { value -> viewModel.updateSettings { it.copy(adaptivePacing = value) } }
        )
        Spacer(Modifier.height(6.dp))
        SwitchRow(
            title = "Auto-retry",
            subtitle = "Retry failed connection attempts every 5 seconds while the VPN service is active.",
            checked = settings.autoReconnect,
            onCheckedChange = { value -> viewModel.updateSettings { it.copy(autoReconnect = value) } }
        )
    }
}

@Composable
private fun SwitchRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit
) {
    Row(
        modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.bodyLarge)
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
        Spacer(Modifier.width(12.dp))
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}

@Composable
private fun IntSettingField(
    label: String,
    value: Int,
    min: Int,
    max: Int,
    supportingText: String,
    onChange: (Int) -> Unit
) {
    var text by remember(value) { mutableStateOf(value.toString()) }
    OutlinedTextField(
        value = text,
        onValueChange = { raw ->
            val filtered = raw.filter { it.isDigit() }.take(7)
            text = filtered
            val parsed = filtered.toIntOrNull()
            if (parsed != null) {
                onChange(parsed.coerceIn(min, max))
            }
        },
        label = { Text(label) },
        singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
        modifier = Modifier.fillMaxWidth(),
        supportingText = { Text(supportingText) }
    )
}
