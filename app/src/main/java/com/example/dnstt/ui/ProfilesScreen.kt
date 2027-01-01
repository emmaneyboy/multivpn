package com.example.dnstt.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.example.dnstt.data.AppSettings
import com.example.dnstt.data.ClonePreset
import com.example.dnstt.data.SettingsStore
import com.example.dnstt.data.TunnelProfile

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ProfilesScreen(
    profiles: List<TunnelProfile>,
    activeProfileId: String,
    settings: AppSettings,
    viewModel: DnsttViewModel
) {
    var showCreate by remember { mutableStateOf(false) }
    var renameTarget by remember { mutableStateOf<TunnelProfile?>(null) }
    var deleteTarget by remember { mutableStateOf<TunnelProfile?>(null) }
    var cloneTarget by remember { mutableStateOf<TunnelProfile?>(null) }
    val activeProfile = profiles.firstOrNull { it.id == activeProfileId }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "Profiles",
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.SemiBold
                )
                Text(
                    text = "Saved server and routing configurations",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
            Button(onClick = { showCreate = true }) {
                Icon(Icons.Filled.Add, contentDescription = null)
                Spacer(Modifier.width(6.dp))
                Text("New")
            }
        }

        if (activeProfile != null) {
            FilledTonalButton(
                onClick = { viewModel.saveCurrentToProfile(activeProfile.id) },
                modifier = Modifier.fillMaxWidth()
            ) {
                Text("Save current settings to \"${activeProfile.name}\"")
            }
        }

        if (profiles.isEmpty()) {
            Card(
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f)
                ),
                shape = RoundedCornerShape(18.dp)
            ) {
                Column(
                    modifier = Modifier.padding(18.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text("No profiles yet", style = MaterialTheme.typography.titleMedium)
                    Text(
                        "Create a profile to save the server, DNS resolvers, routing rules, and engine settings you are using now.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }
        }

        profiles.forEach { profile ->
            ProfileCard(
                profile = profile,
                isActive = profile.id == activeProfileId,
                onActivate = { viewModel.activateProfile(profile.id) },
                onSave = { viewModel.saveCurrentToProfile(profile.id) },
                onClone = { cloneTarget = profile },
                onRename = { renameTarget = profile },
                onDelete = { deleteTarget = profile }
            )
        }
        Spacer(Modifier.height(8.dp))
    }

    if (showCreate) {
        NameDialog(
            title = "New profile",
            initial = "Profile ${profiles.size + 1}",
            confirmLabel = "Create",
            onDismiss = { showCreate = false },
            onConfirm = { name ->
                viewModel.createProfile(name)
                showCreate = false
            }
        )
    }

    renameTarget?.let { target ->
        NameDialog(
            title = "Rename profile",
            initial = target.name,
            confirmLabel = "Rename",
            onDismiss = { renameTarget = null },
            onConfirm = { name ->
                viewModel.renameProfile(target.id, name)
                renameTarget = null
            }
        )
    }

    deleteTarget?.let { target ->
        AlertDialog(
            onDismissRequest = { deleteTarget = null },
            title = { Text("Delete profile?") },
            text = { Text("\"${target.name}\" will be removed from this device.") },
            confirmButton = {
                TextButton(onClick = {
                    viewModel.deleteProfile(target.id)
                    deleteTarget = null
                }) {
                    Text("Delete")
                }
            },
            dismissButton = {
                TextButton(onClick = { deleteTarget = null }) {
                    Text("Cancel")
                }
            }
        )
    }

    cloneTarget?.let { target ->
        CloneDialog(
            profile = target,
            onDismiss = { cloneTarget = null },
            onClone = { preset, name ->
                viewModel.cloneProfile(target.id, preset, name)
                cloneTarget = null
            }
        )
    }
}

@Composable
private fun ProfileCard(
    profile: TunnelProfile,
    isActive: Boolean,
    onActivate: () -> Unit,
    onSave: () -> Unit,
    onClone: () -> Unit,
    onRename: () -> Unit,
    onDelete: () -> Unit
) {
    val s = profile.settings
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        colors = CardDefaults.cardColors(
            containerColor = if (isActive) {
                MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f)
            } else {
                MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f)
            }
        )
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = profile.name,
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.weight(1f)
                )
                if (isActive) {
                    Surface(
                        shape = RoundedCornerShape(50),
                        color = MaterialTheme.colorScheme.primary,
                        contentColor = MaterialTheme.colorScheme.onPrimary
                    ) {
                        Text(
                            text = "Active",
                            style = MaterialTheme.typography.labelSmall,
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp)
                        )
                    }
                }
            }
            Spacer(Modifier.height(4.dp))
            Text(
                text = s.domain.ifBlank { "Domain not set" },
                style = MaterialTheme.typography.bodyMedium
            )
            Text(
                text = "${routeSummary(s)} · " +
                    "${SettingsStore.splitResolvers(s.resolvers).size} resolvers · " +
                    "concurrency ${s.maxOutstanding}",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            if (profile.clonedFrom.isNotBlank()) {
                Text(
                    text = "Cloned from ${profile.clonedFrom}",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
            Spacer(Modifier.height(10.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                if (!isActive) {
                    Button(onClick = onActivate, modifier = Modifier.weight(1f)) {
                        Text("Activate")
                    }
                }
                FilledTonalButton(onClick = onSave, modifier = Modifier.weight(1f)) {
                    Text("Save current")
                }
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End
            ) {
                TextButton(onClick = onClone) { Text("Clone") }
                TextButton(onClick = onRename) { Text("Rename") }
                TextButton(onClick = onDelete) { Text("Delete") }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun NameDialog(
    title: String,
    initial: String,
    confirmLabel: String,
    onDismiss: () -> Unit,
    onConfirm: (String) -> Unit
) {
    var name by remember(initial) { mutableStateOf(initial) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            OutlinedTextField(
                value = name,
                onValueChange = { name = it },
                label = { Text("Profile name") },
                singleLine = true,
                modifier = Modifier.fillMaxWidth()
            )
        },
        confirmButton = {
            TextButton(
                onClick = { onConfirm(name) },
                enabled = name.isNotBlank()
            ) {
                Text(confirmLabel)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Cancel") }
        }
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun CloneDialog(
    profile: TunnelProfile,
    onDismiss: () -> Unit,
    onClone: (ClonePreset, String?) -> Unit
) {
    var preset by remember { mutableStateOf(ClonePreset.EXACT) }
    var name by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Clone profile") },
        text = {
            Column(
                modifier = Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(
                    "Copy \"${profile.name}\" with an optional preset adjustment.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                OutlinedTextField(
                    value = name,
                    onValueChange = { name = it },
                    label = { Text("New name (optional)") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
                Spacer(Modifier.height(4.dp))
                ClonePreset.values().forEach { option ->
                    FilterChip(
                        selected = preset == option,
                        onClick = { preset = option },
                        label = { Text(option.label) }
                    )
                }
            }
        },
        confirmButton = {
            TextButton(onClick = { onClone(preset, name.trim().ifEmpty { null }) }) {
                Text("Clone")
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Cancel") }
        }
    )
}
