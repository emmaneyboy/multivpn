package com.multvpn.ui.profiles

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

data class ProfileManagerState(val profiles: List<ProfileUIState> = emptyList())

data class ProfileUIState(
    val id: String = "",
    val name: String = "",
    val domain: String = "",
    val publicKey: String = "",
    val sshHost: String = "",
    val sshUser: String = "",
    val sshKey: String = "",
    val cloneCount: Int = 0
)

@Composable
fun ProfilesScreen(
    profileManager: ProfileManagerState,
    onAddProfile: () -> Unit,
    onEditProfile: (profileID: String) -> Unit,
    onDeleteProfile: (profileID: String) -> Unit,
    onSelectProfile: (profileID: String) -> Unit,
    onMergeProfiles: (selectedProfileIDs: List<String>) -> Unit,
    onExport: () -> Unit,
    onImport: () -> Unit,
    onRestoreDefaults: () -> Unit
) {
    Column(
        modifier = Modifier.fillMaxSize().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text("Profiles", style = MaterialTheme.typography.titleLarge)
            Button(onClick = onAddProfile) { Text("Add") }
            OutlinedButton(onClick = onExport) { Text("Export") }
            OutlinedButton(onClick = onImport) { Text("Import") }
            OutlinedButton(onClick = onRestoreDefaults) { Text("Restore defaults") }
            OutlinedButton(onClick = {
                onMergeProfiles(profileManager.profiles.map { it.id })
            }) { Text("Merge") }
        }

        ProfileList(
            profiles = profileManager.profiles,
            onSelect = onSelectProfile,
            onEdit = onEditProfile,
            onDelete = onDeleteProfile
        )
    }
}

@Composable
fun ProfileList(
    profiles: List<ProfileUIState>,
    onSelect: (String) -> Unit,
    onEdit: (String) -> Unit,
    onDelete: (String) -> Unit
) {
    if (profiles.isEmpty()) {
        Text("No profiles yet. Add a profile to get started.")
        return
    }

    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        profiles.forEachIndexed { index, profile ->
            ProfileListItem(
                index = index,
                profile = profile,
                onSelect = { onSelect(profile.id) },
                onEdit = { onEdit(profile.id) },
                onDelete = { onDelete(profile.id) }
            )
        }
    }
}

@Composable
fun ProfileListItem(
    index: Int,
    profile: ProfileUIState,
    onSelect: () -> Unit,
    onEdit: () -> Unit,
    onDelete: () -> Unit
) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = 2.dp
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(profile.name.ifBlank { "Profile ${index + 1}" })
                Text(
                    "${profile.cloneCount} clones · ${profile.domain}",
                    style = MaterialTheme.typography.bodySmall
                )
            }
            OutlinedButton(onClick = onSelect) { Text("Select") }
            OutlinedButton(onClick = onEdit) { Text("Edit") }
            OutlinedButton(onClick = onDelete) { Text("Delete") }
        }
    }
}

@Composable
fun AddProfileDialog(
    isVisible: Boolean,
    onSave: (ProfileUIState) -> Unit,
    onCancel: () -> Unit,
    initialState: ProfileUIState? = null
) {
    if (!isVisible) return

    var name by remember(initialState) { mutableStateOf(initialState?.name.orEmpty()) }
    var domain by remember(initialState) { mutableStateOf(initialState?.domain.orEmpty()) }
    var publicKey by remember(initialState) { mutableStateOf(initialState?.publicKey.orEmpty()) }
    var sshHost by remember(initialState) { mutableStateOf(initialState?.sshHost.orEmpty()) }
    var sshUser by remember(initialState) { mutableStateOf(initialState?.sshUser.orEmpty()) }
    var sshKey by remember(initialState) { mutableStateOf(initialState?.sshKey.orEmpty()) }

    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text(if (initialState == null) "Add Profile" else "Edit Profile") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(name, { name = it }, label = { Text("Profile Name") })
                OutlinedTextField(domain, { domain = it }, label = { Text("Domain") })
                OutlinedTextField(publicKey, { publicKey = it }, label = { Text("Public Key") })
                OutlinedTextField(sshHost, { sshHost = it }, label = { Text("SSH Host") })
                OutlinedTextField(sshUser, { sshUser = it }, label = { Text("SSH User") })
                OutlinedTextField(sshKey, { sshKey = it }, label = { Text("SSH Key") })
            }
        },
        confirmButton = {
            TextButton(onClick = {
                onSave(
                    ProfileUIState(
                        id = initialState?.id.orEmpty(),
                        name = name,
                        domain = domain,
                        publicKey = publicKey,
                        sshHost = sshHost,
                        sshUser = sshUser,
                        sshKey = sshKey,
                        cloneCount = initialState?.cloneCount ?: 0
                    )
                )
            }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } }
    )
}
