package com.multvpn.ui.resolvers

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
import androidx.compose.ui.unit.dp
import com.multvpn.R
import com.multvpn.model.Resolver
import com.multvpn.model.ResolverJSON
import com.multvpn.ui.common.DeleteConfirmationDialog

@Composable
fun ResolversScreen(
    resolverState: ResolverState,
    onAddResolver: () -> Unit,
    onEditResolver: (resolverID: String) -> Unit,
    onDeleteResolver: (resolverID: String) -> Unit,
    onAssignToClone: (resolverID: String, cloneID: String) -> Unit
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
                title = "Resolvers",
                onAdd = { onAddResolver() }
            )

            // Resolvers list
            ResolverList(
                resolvers = resolverState.resolvers,
                onEdit = { onEditResolver(it) },
                onDelete = { onDeleteResolver(it) },
                onAssign = { onAssignToClone(it, it) }
            )
        }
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
        EmptyState(
            icon = Icons.FolderOutline,
            text = "No resolvers yet",
            subtitle = "Add resolvers to assign to clones"
        )
        return
    }

    resolvers.forEachIndexed { index, resolver ->
        ResolverListItem(
            index = index,
            resolver = resolver,
            onEdit = { onEdit(resolver.id) },
            onDelete = { onDelete(resolver.id) }
        )

        if (index < resolvers.size - 1) {
            Divider(modifier = Modifier.padding(4.dp))
        }
    }
}

@Composable
fun ResolverListItem(
    index: Int,
    resolver: ResolverUIState,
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
            // Resolver endpoint
            Box(
                contentAlignment = Alignment.CenterStart,
                modifier = Modifier
                    .width(120.dp)
                    .padding(8.dp)
            ) {
                Text(
                    text = resolver.endpoint,
                    style = MaterialTheme.typography.bodyMedium,
                    overflow = androidx.compose.ui.text.Overflow.Ellipsis,
                    maxLines = 1
                )
                Text(
                    text = "(${resolver.clonesAssigned} clones)",
                    style = MaterialTheme.typography.caption,
                    modifier = Modifier.padding(StartOffset(4.dp))
                )
            }

            // Public key (truncated)
            Box(
                contentAlignment = Alignment.Center,
                modifier = Modifier
                    .width(160.dp)
                    .padding(8.dp)
            ) {
                Text(
                    text = "PK: ${resolver.publicKey.substring(0, if (resolver.publicKey.length > 12) 12 else resolver.publicKey.length)}...",
                    style = MaterialTheme.typography.caption,
                    overflow = androidx.compose.ui.text.Overflow.Ellipsis,
                    maxLines = 1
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
                    contentDescription = "Edit resolver",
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
                    contentDescription = "Delete resolver",
                    tint = MaterialTheme.colorScheme.error
                )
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
    var endpoint by rememberSaveString(initialState?.endpoint ?: "")
    var pubKey by rememberSaveString(initialState?.publicKey ?: "")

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
                text = if (initialState != null) "Edit Resolver" : "Add Resolver",
                style = MaterialTheme.typography.titleMedium,
                modifier = Modifier.padding(bottom = 16.dp)
            )

            outlinedTextField(
                value = endpoint,
                onValueChange = { endpoint = it },
                label = { Text("Resolver Endpoint") },
                modifier = Modifier.fillMaxWidth(),
                keyboardOptions = KeyboardOptions(keyboardType = androidx.compose.ui.input.keyboard.KeyboardType.Text)
            )

            outlinedTextField(
                value = pubKey,
                onValueChange = { pubKey = it },
                label = { Text("Public Key") },
                modifier = Modifier.fillMaxWidth()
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
                    onClick = { onSave(ResolverUIState(
                        endpoint = endpoint,
                        publicKey = pubKey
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
fun ResolverUIState(
    id: String,
    endpoint: String,
    publicKey: String,
    clonesAssigned: Int
) {
    // Data holder for resolver state
}