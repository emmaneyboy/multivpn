package com.multvpn

import android.app.Activity
import android.content.Intent
import android.net.VpnService
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import com.multvpn.battery.BatteryOptimizationHelper
import com.multvpn.model.CloneHealth
import com.multvpn.model.CloneManagerState
import com.multvpn.model.CloneStatus
import com.multvpn.ui.clones.ClonesScreen
import com.multvpn.ui.dashboard.DashboardScreen
import com.multvpn.ui.dashboard.PerCloneStatsViewModel
import com.multvpn.ui.profiles.AddProfileDialog
import com.multvpn.ui.profiles.ProfileManagerState
import com.multvpn.ui.profiles.ProfileUIState
import com.multvpn.ui.profiles.ProfilesScreen
import com.multvpn.ui.resolvers.AddResolverDialog
import com.multvpn.ui.resolvers.ResolverState
import com.multvpn.ui.resolvers.ResolverUIState
import com.multvpn.ui.resolvers.ResolversScreen
import com.multvpn.ui.settings.SettingsScreen
import com.multvpn.ui.splittunnel.SplitTunnelScreen
import com.multvpn.ui.splittunnel.SplitTunnelState
import com.multvpn.vpn.MultVPNVpnService

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            MultiVpnApp()
        }
    }
}

private data class Destination(val label: String, val icon: ImageVector)

private val destinations = listOf(
    Destination("Dashboard", Icons.Filled.Home),
    Destination("Clones", Icons.Filled.Build),
    Destination("Profiles", Icons.Filled.Person),
    Destination("Resolvers", Icons.Filled.List),
    Destination("Split Tunnel", Icons.Filled.Share),
    Destination("Settings", Icons.Filled.Settings),
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun MultiVpnApp() {
    var themeMode by remember { mutableStateOf("system") }
    val darkTheme = when (themeMode) {
        "dark" -> true
        "light" -> false
        else -> androidx.compose.foundation.isSystemInDarkTheme()
    }

    MaterialTheme(
        colorScheme = if (darkTheme) darkColorScheme() else lightColorScheme()
    ) {
        val context = LocalContext.current
        var selectedTab by remember { mutableStateOf(0) }
        var vpnActive by remember { mutableStateOf(false) }
        var totalRx by remember { mutableStateOf(0L) }
        var totalTx by remember { mutableStateOf(0L) }
        var totalPackets by remember { mutableStateOf(0L) }
        var keepAliveSec by remember { mutableStateOf(30) }
        var splitState by remember { mutableStateOf(SplitTunnelState()) }

        val clones = remember {
            mutableStateListOf(
                CloneHealth(cloneID = "clone-1", status = CloneStatus.CloneHealthy, latency = 42),
                CloneHealth(cloneID = "clone-2", status = CloneStatus.CloneDegraded, latency = 210),
            )
        }
        val profiles = remember {
            mutableStateListOf(
                ProfileUIState(id = "profile-1", name = "Default", domain = "example.com", cloneCount = 2),
            )
        }
        val resolvers = remember {
            mutableStateListOf(
                ResolverUIState(id = "resolver-1", endpoint = "8.8.8.8:53", clonesAssigned = 1),
            )
        }

        var showProfileDialog by remember { mutableStateOf(false) }
        var editingProfile by remember { mutableStateOf<ProfileUIState?>(null) }
        var showResolverDialog by remember { mutableStateOf(false) }
        var editingResolver by remember { mutableStateOf<ResolverUIState?>(null) }

        fun startVpnService() {
            ContextCompat.startForegroundService(
                context,
                Intent(context, MultVPNVpnService::class.java),
            )
            vpnActive = true
        }

        val vpnPermissionLauncher = rememberLauncherForActivityResult(
            ActivityResultContracts.StartActivityForResult(),
        ) { result ->
            if (result.resultCode == Activity.RESULT_OK) {
                startVpnService()
            }
        }

        fun connectVpn() {
            val permissionIntent = VpnService.prepare(context)
            if (permissionIntent != null) {
                vpnPermissionLauncher.launch(permissionIntent)
            } else {
                startVpnService()
            }
        }

        fun disconnectVpn() {
            context.stopService(Intent(context, MultVPNVpnService::class.java))
            vpnActive = false
        }

        fun restoreDefaults() {
            themeMode = "system"
            keepAliveSec = 30
            splitState = SplitTunnelState()
            totalRx = 0L
            totalTx = 0L
            totalPackets = 0L
        }

        Scaffold(
            topBar = {
                TopAppBar(
                    title = { Text("MultiVPN") },
                    actions = {
                        TextButton(onClick = { if (vpnActive) disconnectVpn() else connectVpn() }) {
                            Text(if (vpnActive) "Disconnect" else "Connect")
                        }
                    },
                )
            },
            bottomBar = {
                NavigationBar {
                    destinations.forEachIndexed { index, destination ->
                        NavigationBarItem(
                            selected = selectedTab == index,
                            onClick = { selectedTab = index },
                            icon = { Icon(destination.icon, contentDescription = destination.label) },
                            label = { Text(destination.label) },
                        )
                    }
                }
            },
        ) { padding ->
            Box(modifier = Modifier.padding(padding).fillMaxSize()) {
                when (selectedTab) {
                    0 -> DashboardScreen(
                        vpnActive = vpnActive,
                        onResetStats = {
                            totalRx = 0L
                            totalTx = 0L
                            totalPackets = 0L
                        },
                        cloneHealths = clones.filter { it.status != CloneStatus.CloneDisabled },
                        onCloneSelected = { selectedTab = 1 },
                        totalRx = totalRx,
                        totalTx = totalTx,
                        totalPackets = totalPackets,
                        perCloneStats = clones.map { PerCloneStatsViewModel(rxTx = "${it.latency} ms") },
                    )

                    1 -> ClonesScreen(
                        cloneManagerState = CloneManagerState(
                            healthyClones = clones.filter { it.status == CloneStatus.CloneHealthy },
                            degradedClones = clones.filter { it.status == CloneStatus.CloneDegraded },
                            totalTx = totalTx,
                            totalRx = totalRx,
                        ),
                        onAddClone = { clones.add(nextClone(clones.size)) },
                        onEditClone = { cloneID ->
                            val index = clones.indexOfFirst { it.cloneID == cloneID }
                            if (index >= 0) {
                                val cycle = listOf(
                                    CloneStatus.CloneHealthy,
                                    CloneStatus.CloneDegraded,
                                    CloneStatus.CloneReconnecting,
                                    CloneStatus.CloneQuarantined,
                                )
                                val current = clones[index].status
                                val next = cycle[(cycle.indexOf(current).coerceAtLeast(0) + 1) % cycle.size]
                                clones[index] = clones[index].copy(status = next)
                            }
                        },
                        onDeleteClone = { cloneID -> clones.removeAll { it.cloneID == cloneID } },
                        onToggleClone = { cloneID ->
                            val index = clones.indexOfFirst { it.cloneID == cloneID }
                            if (index >= 0) {
                                val newStatus = if (clones[index].status == CloneStatus.CloneDisabled) {
                                    CloneStatus.CloneHealthy
                                } else {
                                    CloneStatus.CloneDisabled
                                }
                                clones[index] = clones[index].copy(status = newStatus)
                            }
                        },
                        onQuickAddClones = { count -> repeat(count) { clones.add(nextClone(clones.size)) } },
                        onCloneHealthChanged = { cloneID, health ->
                            val index = clones.indexOfFirst { it.cloneID == cloneID }
                            if (index >= 0) clones[index] = health
                        },
                    )

                    2 -> ProfilesScreen(
                        profileManager = ProfileManagerState(profiles.toList()),
                        onAddProfile = {
                            editingProfile = null
                            showProfileDialog = true
                        },
                        onEditProfile = { profileID ->
                            editingProfile = profiles.firstOrNull { it.id == profileID }
                            showProfileDialog = true
                        },
                        onDeleteProfile = { profileID -> profiles.removeAll { it.id == profileID } },
                        onSelectProfile = { selectedTab = 1 },
                        onMergeProfiles = { profileIDs ->
                            profileIDs.forEach {
                                clones.add(nextClone(clones.size))
                                selectedTab = 1
                            }
                        },
                        onExport = { },
                        onImport = { },
                        onRestoreDefaults = { restoreDefaults() },
                    )

                    3 -> ResolversScreen(
                        resolverState = ResolverState(resolvers.toList()),
                        onAddResolver = {
                            editingResolver = null
                            showResolverDialog = true
                        },
                        onEditResolver = { resolverID ->
                            editingResolver = resolvers.firstOrNull { it.id == resolverID }
                            showResolverDialog = true
                        },
                        onDeleteResolver = { resolverID -> resolvers.removeAll { it.id == resolverID } },
                        onAssignToClone = { _, _ -> },
                    )

                    4 -> SplitTunnelScreen(
                        splitTunnelState = splitState,
                        onModeChanged = { splitState = splitState.copy(mode = it) },
                        onAllowedAppAdded = { packageName ->
                            if (packageName !in splitState.allowedApps) {
                                splitState = splitState.copy(allowedApps = splitState.allowedApps + packageName)
                            }
                        },
                        onAllowedAppRemoved = { packageName ->
                            splitState = splitState.copy(
                                allowedApps = splitState.allowedApps - packageName,
                                disallowedApps = splitState.disallowedApps - packageName,
                            )
                        },
                        onLBStrategyChanged = { splitState = splitState.copy(lbStrategy = it) },
                    )

                    else -> SettingsScreen(
                        isVisible = true,
                        onClose = { selectedTab = 0 },
                        onRestoreDefaults = { restoreDefaults() },
                        vpnActive = vpnActive,
                        onToggleBatteryOptimization = {
                            (context as? Activity)?.let {
                                BatteryOptimizationHelper.openBatteryOptimizationSettings(it)
                            }
                        },
                        keepAliveSec = keepAliveSec,
                        onKeepAliveChanged = { keepAliveSec = it },
                        selectedTheme = themeMode,
                        onThemeChanged = { themeMode = it },
                    )
                }

                AddProfileDialog(
                    isVisible = showProfileDialog,
                    onSave = { saved ->
                        val withId = if (saved.id.isBlank()) {
                            saved.copy(id = "profile-${profiles.size + 1}-${System.currentTimeMillis()}")
                        } else {
                            saved
                        }
                        val index = profiles.indexOfFirst { it.id == withId.id }
                        if (index >= 0) {
                            profiles[index] = withId
                        } else {
                            profiles.add(withId)
                        }
                        showProfileDialog = false
                        editingProfile = null
                    },
                    onCancel = {
                        showProfileDialog = false
                        editingProfile = null
                    },
                    initialState = editingProfile,
                )

                AddResolverDialog(
                    isVisible = showResolverDialog,
                    onSave = { saved ->
                        val withId = if (saved.id.isBlank()) {
                            saved.copy(id = "resolver-${resolvers.size + 1}-${System.currentTimeMillis()}")
                        } else {
                            saved
                        }
                        val index = resolvers.indexOfFirst { it.id == withId.id }
                        if (index >= 0) {
                            resolvers[index] = withId
                        } else {
                            resolvers.add(withId)
                        }
                        showResolverDialog = false
                        editingResolver = null
                    },
                    onCancel = {
                        showResolverDialog = false
                        editingResolver = null
                    },
                    initialState = editingResolver,
                )
            }
        }
    }
}

private fun nextClone(existingCount: Int): CloneHealth = CloneHealth(
    cloneID = "clone-${existingCount + 1}-${System.currentTimeMillis()}",
    status = CloneStatus.CloneHealthy,
    latency = 40L + existingCount * 7L,
)
