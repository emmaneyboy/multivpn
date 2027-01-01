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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.example.dnstt.tunnel.ResolverSnapshot
import com.example.dnstt.tunnel.TunnelSnapshot
import java.util.Locale

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun StatusScreen(
    snapshot: TunnelSnapshot,
    viewModel: DnsttViewModel
) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Column {
            Text(
                text = "Status",
                style = MaterialTheme.typography.headlineSmall,
                fontWeight = FontWeight.SemiBold
            )
            Text(
                text = "Live tunnel statistics and diagnostic logs",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
        Row(
            modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            FilterChip(
                selected = tab == 0,
                onClick = { tab = 0 },
                label = { Text("Statistics") }
            )
            FilterChip(
                selected = tab == 1,
                onClick = { tab = 1 },
                label = { Text("Logs (${snapshot.logs.size})") }
            )
        }
        if (tab == 0) {
            StatsContent(snapshot, viewModel)
        } else {
            LogsContent(snapshot, viewModel)
        }
        Spacer(Modifier.height(8.dp))
    }
}

@Composable
private fun StatsContent(snapshot: TunnelSnapshot, viewModel: DnsttViewModel) {
    SectionCard(title = "Tunnel") {
        InfoRow("State", if (snapshot.vpnActive) "VPN active" else phaseLabel(snapshot.phase))
        InfoRow("Tunnel domain", snapshot.domain.ifBlank { "—" })
        InfoRow("Connected since", snapshot.connectedAt.ifBlank { "—" })
        InfoRow("Uptime", formatDuration(snapshot.uptimeMs))
        InfoRow("Active connections", snapshot.activeConnections.toString())
        InfoRow("Bridge streams", snapshot.activeStreams.toString())
        InfoRow("Max in-flight", snapshot.maxInFlight.toString())
    }
    Spacer(Modifier.height(12.dp))
    SectionCard(title = "DNS transport") {
        InfoRow("Queries queued", snapshot.queriesQueued.toString())
        InfoRow("Queries attempted", snapshot.queriesAttempted.toString())
        InfoRow("Responses received", snapshot.responsesReceived.toString())
        InfoRow("Exchange errors", snapshot.exchangeErrors.toString())
        InfoRow("Timeouts", snapshot.timeouts.toString())
        InfoRow("Queue dropped", snapshot.queueDropped.toString())
        InfoRow("Response dropped", snapshot.responseDropped.toString())
    }
    Spacer(Modifier.height(12.dp))
    SectionCard(title = "Traffic and latency") {
        InfoRow("Query bytes", formatBytes(snapshot.bytesQuery))
        InfoRow("Response bytes", formatBytes(snapshot.bytesResponse))
        InfoRow("Last RTT", formatRtt(snapshot.lastRttMs))
        InfoRow("Average RTT", formatRtt(snapshot.avgRttMs))
        InfoRow("Pacer interval", formatRtt(snapshot.pacerIntervalMs))
    }
    Spacer(Modifier.height(12.dp))
    if (snapshot.resolvers.isNotEmpty()) {
        SectionCard(title = "Resolver health") {
            snapshot.resolvers.forEach { resolver ->
                ResolverHealthRow(resolver)
            }
            TextButton(onClick = viewModel::resetResolverHealth) {
                Text("Reset resolver health")
            }
        }
    }
}

@Composable
private fun ResolverHealthRow(resolver: ResolverSnapshot) {
    Column(modifier = Modifier.fillMaxWidth().padding(vertical = 5.dp)) {
        Text(
            text = resolver.address,
            style = MaterialTheme.typography.bodyMedium,
            fontWeight = FontWeight.Medium
        )
        val rate = String.format(Locale.US, "%.0f%%", resolver.successRate * 100.0)
        val parts = buildList {
            add("success $rate")
            add("avg ${formatRtt(resolver.avgRttMs)}")
            add("last ${formatRtt(resolver.lastRttMs)}")
            add("${resolver.successes} ok / ${resolver.failures} fail / ${resolver.timeouts} timeout")
            if (resolver.consecutiveErrors > 0) add("${resolver.consecutiveErrors} consecutive errors")
            if (resolver.cooldownMs > 0) add("cooldown ${resolver.cooldownMs} ms")
        }
        Text(
            text = parts.joinToString(" · "),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
    }
}

@Composable
private fun LogsContent(snapshot: TunnelSnapshot, viewModel: DnsttViewModel) {
    SectionCard(title = "Diagnostic logs") {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.End,
            verticalAlignment = Alignment.CenterVertically
        ) {
            TextButton(onClick = viewModel::clearLogs) {
                Text("Clear logs")
            }
        }
        if (snapshot.logs.isEmpty()) {
            Text(
                text = "No log entries yet.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        } else {
            snapshot.logs.asReversed().forEachIndexed { index, entry ->
                if (index > 0) {
                    HorizontalDivider(modifier = Modifier.padding(vertical = 6.dp))
                }
                val isError = entry.level.equals("error", ignoreCase = true)
                Row(verticalAlignment = Alignment.Top) {
                    Text(
                        text = shortLogTime(entry.time),
                        style = MaterialTheme.typography.labelSmall,
                        fontFamily = FontFamily.Monospace,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(end = 8.dp)
                    )
                    Surface(
                        shape = RoundedCornerShape(6.dp),
                        color = if (isError) {
                            MaterialTheme.colorScheme.errorContainer
                        } else {
                            MaterialTheme.colorScheme.secondaryContainer
                        },
                        contentColor = if (isError) {
                            MaterialTheme.colorScheme.onErrorContainer
                        } else {
                            MaterialTheme.colorScheme.onSecondaryContainer
                        }
                    ) {
                        Text(
                            text = entry.level.ifBlank { "info" },
                            style = MaterialTheme.typography.labelSmall,
                            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }
                    Text(
                        text = entry.message,
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(start = 8.dp).weight(1f)
                    )
                }
            }
        }
    }
}

private fun shortLogTime(time: String): String {
    if (time.isBlank()) return "--:--:--"
    val afterT = time.substringAfter('T', time)
    return afterT.take(8)
}
