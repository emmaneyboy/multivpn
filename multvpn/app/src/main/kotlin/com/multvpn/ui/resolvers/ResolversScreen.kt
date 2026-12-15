package com.multvpn.ui.resolvers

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

data class ResolverState(val resolvers: List<ResolverUIState> = emptyList())

data class ResolverUIState(
    val id: String = "",
    val endpoint: String = "",
    val publicKey: String = "",
    val clonesAssigned: Int = 0,
    val assignedCloneID: String = ""
)

@Composable
fun ResolversScreen(
    resolverState: ResolverState,
    onAddResolver: () -> Unit,
    onEditResolver: (resolverID: String) -> Unit,
    onDeleteResolver: (resolverID: String) -> Unit,
    onAssignToClone: (resolverID: String, cloneID: String) -> Unit
) {
    Column(
        modifier = Modifier.fillMaxSize().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Text("Resolvers", style = MaterialTheme.typography.titleLarge)
            Button(onClick = onAddResolver) { Text("Add") }
        }
        ResolverList(
            resolvers = resolverState.resolvers,
            onEdit = onEditResolver,
            onDelete = onDeleteResolver,
            onAssign = onAssignToClone
        )
    }
}

@Composable
fun ResolverList(
    resolvers: List<ResolverUIState>,
    onEdit: (String) -> Unit,
    onDelete: (String) -> Unit,
    onAssign: (String, String) -> Unit
) {
    if (resolvers.isEmpty()) {
        Text("No resolvers yet. Add a resolver to assign to clones.")
        return
    }

    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        resolvers.forEachIndexed { index, resolver ->
            ResolverListItem(
                index = index,
                resolver = resolver,
                onEdit = { onEdit(resolver.id) },
                onDelete = { onDelete(resolver.id) },
                onAssign = { onAssign(resolver.id, resolver.assignedCloneID) }
            )
        }
    }
}

@Composable
fun ResolverListItem(
    index: Int,
    resolver: ResolverUIState,
    onEdit: () -> Unit,
    onDelete: () -> Unit,
    onAssign: () -> Unit
) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        color = MaterialTheme.colorScheme.surface,
        tonalElevation = 2.dp
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().padding(12.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            Text(resolver.endpoint.ifBlank { "Resolver ${index + 1}" })
            Text("Public key: ${resolver.publicKey}", style = MaterialTheme.typography.bodySmall)
            Text("${resolver.clonesAssigned} clones assigned", style = MaterialTheme.typography.bodySmall)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = onAssign) { Text("Assign") }
                OutlinedButton(onClick = onEdit) { Text("Edit") }
                OutlinedButton(onClick = onDelete) { Text("Delete") }
            }
        }
    }
}

@Composable
fun AddResolverDialog(
    isVisible: Boolean,
    onSave: (ResolverUIState) -> Unit,
    onCancel: () -> Unit,
    initialState: ResolverUIState? = null
) {
    if (!isVisible) return

    var endpoint by remember(initialState) { mutableStateOf(initialState?.endpoint.orEmpty()) }
    var publicKey by remember(initialState) { mutableStateOf(initialState?.publicKey.orEmpty()) }

    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text(if (initialState == null) "Add Resolver" else "Edit Resolver") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = endpoint,
                    onValueChange = { endpoint = it },
                    label = { Text("Resolver Endpoint") }
                )
                OutlinedTextField(
                    value = publicKey,
                    onValueChange = { publicKey = it },
                    label = { Text("Public Key") }
                )
            }
        },
        confirmButton = {
            TextButton(onClick = {
                onSave(
                    ResolverUIState(
                        id = initialState?.id.orEmpty(),
                        endpoint = endpoint,
                        publicKey = publicKey,
                        clonesAssigned = initialState?.clonesAssigned ?: 0,
                        assignedCloneID = initialState?.assignedCloneID.orEmpty()
                    )
                )
            }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } }
    )
}
