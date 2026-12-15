package com.multvpn.ui.profiles

import androidx.compose.foundation.Button
import androidx.compose.foundation.layout.Arrangement.Align
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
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
import com.multvpn.model.Profile
import com.multvpn.model.ProfileJSON
import com.multvpn.ui.common.DeleteConfirmationDialog
import com.multvpn.ui.common.ImportExportDialog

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
                title = "Profiles",
                onAdd = { onAddProfile() },
                onExport = { onExport() },
                onImport = { onImport() }
            )

            // Profiles list
            ProfileList(
                profiles = profileManager.profiles,
                onSelect = { onSelectProfile(it) },
                onEdit = { onEditProfile(it) },
                onDelete = { onDeleteProfile(it) },
                onRestoreDefaults = { onRestoreDefaults() }
            )
        }
    }
}

@Composable
fun ProfileList(
    profiles: List<ProfileUIState>,
    onSelect: (String) -> Unit,
    onEdit: (String) -> Unit,
    onDelete: (String) -> Unit,
    onRestoreDefaults: () -> Unit
) {
    if (profiles.isEmpty()) {
        EmptyState(
            icon = Icons.FolderOutline,
            text = "No profiles yet",
            subtitle = "Add a new profile to start creating clones"
        )
        return
    }

    profiles.forEachIndexed { index, profile ->
        ProfileListItem(
            index = index,
            profile = profile,
            onSelect = { onSelect(profile.id) },
            onEdit = { onEdit(profile.id) },
            onDelete = { onDelete(profile.id) }
        )

        if (index < profiles.size - 1) {
            Divider(modifier = Modifier.padding(4.dp))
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
        modifier = Modifier
            .fillMaxWidth()
            .padding(8.dp),
        color = MaterialTheme.colorScheme.surface,
        elevation = 2.dp
    ) {
        Row(
            modifier = Modifier.fillMaxSize(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            // Profile name and info
            Box(
                contentAlignment = Alignment.CenterStart,
                modifier = Modifier
                    .weight(1f)
                    .padding(8.dp)
            ) {
                Text(
                    text = profile.name,
                    style = MaterialTheme.typography.bodyMedium,
                    overflow = androidx.compose.ui.text.Overflow.Ellipsis,
                    maxLines = 1
                )
                Text(
                    text = "(${profile.cloneCount} clones)",
                    style = MaterialTheme.typography.caption,
                    modifier = Modifier.padding(StartOffset(4.dp))
                )
            }

            // Arrow
            Icon(
                imageVector = Icons.Filled.OpenInNew,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .padding(4.dp)
            )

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
                    contentDescription = "Edit profile",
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
                    contentDescription = "Delete profile",
                    tint = MaterialTheme.colorScheme.error
                )
            }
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
    var name by rememberSaveString(initialState?.name ?: "")
    var domain by rememberSaveString(initialState?.domain ?: "")
    var pubKey by rememberSaveString(initialState?.publicKey ?: "")
    var sshHost by rememberSaveString(initialState?.sshHost ?: "")
    var sshUser by rememberSaveString(initialState?.sshUser ?: "")
    var sshKey by rememberSaveString(initialState?.sshKey ?: "")

    Surface(
        modifier = Modifier.fillMaxSize(),
        color = MaterialTheme.colorScheme.background
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth(0.9f)
                .padding(24.dp),
            verticalArrangement = Arrangement.SpaceEvenly,
            horizontalAlignment = Alignment.Start
        ) {
            Text(
                text = if (initialState != null) "Edit Profile" : "Add Profile",
                style = MaterialTheme.typography.titleMedium,
                modifier = Modifier.padding(bottom = 16.dp)
            )

            outlinedTextField(
                value = name,
                onValueChange = { name = it },
                label = { Text("Profile Name") },
                modifier = Modifier.fillMaxWidth(),
                keyboardOptions = KeyboardOptions(keyboardType = androidx.compose.ui.input.keyboard.KeyboardType.Text)
            )

            outlinedTextField(
                value = domain,
                onValueChange = { domain = it },
                label = { Text("Domain") },
                modifier = Modifier.fillMaxWidth(),
                keyboardOptions = KeyboardOptions(keyboardType = androidx.compose.ui.input.keyboard.KeyboardType.Text)
            )

            outlinedTextField(
                value = pubKey,
                onValueChange = { pubKey = it },
                label = { Text("Public Key") },
                modifier = Modifier.fillMaxWidth()
            )

            outlinedTextField(
                value = sshHost,
                onValueChange = { sshHost = it },
                label = { Text("SSH Host") },
                modifier = Modifier.fillMaxWidth(),
                keyboardOptions = KeyboardOptions(keyboardType = androidx.compose.ui.input.keyboard.KeyboardType.Text)
            )

            outlinedTextField(
                value = sshUser,
                onValueChange = { sshUser = it },
                label = { Text("SSH User") },
                modifier = Modifier.fillMaxWidth(),
                keyboardOptions = KeyboardOptions(keyboardType = androidx.compose.ui.input.keyboard.KeyboardType.Text)
            )

            outlinedTextField(
                value = sshKey,
                onValueChange = { sshKey = it },
                label = { Text("SSH Key") },
                modifier = Modifier.fillMaxWidth(),
                keyboardActions = KeyboardActions(enter = { onSave(ProfileUIState(
                    name = name,
                    domain = domain,
                    publicKey = pubKey,
                    sshHost = sshHost,
                    sshUser = sshUser,
                    sshKey = sshKey
                )) })
            )

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End
            ) {
                TextButton(
                    onClick = onCancel,
                    style = MaterialTheme.buttonStyleSmall
                ) {
                    Text("Cancel")
                }

                TextButton(
                    onClick = { onSave(ProfileUIState(
                        name = name,
                        domain = domain,
                        publicKey = pubKey,
                        sshHost = sshHost,
                        sshUser = sshUser,
                        sshKey = sshKey
                    )) },
                    style = MaterialTheme.buttonStyleSmall,
                    colors = MaterialTheme.colors.secondary
                ) {
                    Text("Save")
                }
            }
        }
    }
}

@Composable
fun ProfileUIState(
    id: String,
    name: String,
    domain: String,
    publicKey: String,
    sshHost: String,
    sshUser: String,
    cloneCount: Int
) {
    // This would be a proper ViewModel state in a real app
    // For now, just a data holder
}

private fun outlinedTextField(
    value: String,
    onValueChange: (String) -> Unit,
    label: @Composable (() -> Unit),
    modifier: Modifier = Modifier,
    keyboardOptions: KeyboardOptions = KeyboardOptions(keyboardType = androidx.compose.ui.input.keyboard.KeyboardType.Text),
    keyboardActions: KeyboardActions = KeyboardActions.Default,
    enableInteractively: Boolean = true
) {
    androidx.compose.material3.OutlinedTextField(
        value = value,
        onValueChange = onValueChange,
        label = label,
        modifier = modifier,
        keyboardOptions = keyboardOptions,
        keyboardActions = keyboardActions
    )
}