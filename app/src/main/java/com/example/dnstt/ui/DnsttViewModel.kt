package com.example.dnstt.ui

import android.app.Application
import android.content.Intent
import androidx.core.content.ContextCompat
import androidx.lifecycle.AndroidViewModel
import com.example.dnstt.data.AppSettings
import com.example.dnstt.data.ClonePreset
import com.example.dnstt.data.SettingsStore
import com.example.dnstt.data.TunnelProfile
import com.example.dnstt.service.DnsttVpnService
import com.example.dnstt.tunnel.TunnelManager
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

class DnsttViewModel(application: Application) : AndroidViewModel(application) {
    private val manager = TunnelManager.apply { init(application) }

    val settings: StateFlow<AppSettings> = manager.store.settings
    val profiles: StateFlow<List<TunnelProfile>> = manager.store.profiles
    val activeProfileId: StateFlow<String> = manager.store.activeProfileId
    val snapshot = manager.snapshot

    private val _actionMessage = MutableStateFlow<String?>(null)
    val actionMessage: StateFlow<String?> = _actionMessage.asStateFlow()

    fun updateSettings(transform: (AppSettings) -> AppSettings) {
        manager.store.update(transform)
    }

    fun createProfile(name: String) {
        val created = manager.store.createProfile(name, settings.value, activate = true)
        _actionMessage.value = "Created profile \"${created.name}\""
    }

    fun saveCurrentToProfile(id: String) {
        if (manager.store.updateProfile(id, settings = settings.value)) {
            _actionMessage.value = "Profile updated with current settings"
        }
    }

    fun renameProfile(id: String, name: String) {
        val trimmed = name.trim()
        if (trimmed.isEmpty()) {
            _actionMessage.value = "Profile name cannot be empty"
            return
        }
        if (manager.store.updateProfile(id, name = trimmed)) {
            _actionMessage.value = "Renamed profile to \"$trimmed\""
        }
    }

    fun deleteProfile(id: String) {
        if (manager.store.deleteProfile(id)) {
            _actionMessage.value = "Profile deleted"
        }
    }

    fun cloneProfile(sourceId: String, preset: ClonePreset, newName: String? = null) {
        val cloned = manager.store.cloneProfile(sourceId, preset, newName)
        if (cloned != null) {
            _actionMessage.value = "Cloned \"${cloned.name}\""
        }
    }

    fun activateProfile(id: String) {
        if (manager.store.activateProfile(id)) {
            _actionMessage.value = "Loaded profile settings"
        }
    }

    fun reportMessage(message: String) {
        _actionMessage.value = message
    }

    private fun validationError(current: AppSettings): String? {
        if (current.domain.isBlank() || current.publicKey.isBlank() ||
            current.resolvers.isBlank()
        ) {
            return "Enter a tunnel domain, server public key, and at least one DNS resolver first."
        }
        if ((current.socksUsername.isBlank()) != (current.socksPassword.isBlank())) {
            return "Enter both SOCKS5 username and password, or leave both empty."
        }
        val cidrs = SettingsStore.splitEntries(current.splitCidrs)
        if (current.routeMode == "split" && cidrs.isNotEmpty()) {
            // Detailed CIDR validation happens when building the interface;
            // reject obvious empty entries early.
            if (cidrs.any { !it.contains('/') }) {
                return "Split routes must use CIDR notation (for example 1.1.1.1/32)."
            }
        }
        return null
    }

    fun startTunnel() {
        val error = validationError(settings.value)
        if (error != null) {
            _actionMessage.value = error
            return
        }
        startTunnelService()
    }

    fun startTunnelService() {
        val error = validationError(settings.value)
        if (error != null) {
            _actionMessage.value = error
            return
        }
        val app = getApplication<Application>()
        manager.noteStartRequested()
        try {
            ContextCompat.startForegroundService(
                app,
                Intent(app, DnsttVpnService::class.java)
            )
        } catch (t: Throwable) {
            manager.stop()
            _actionMessage.value = "Unable to start tunnel service: ${t.message}"
        }
    }

    fun stopTunnel() {
        val app = getApplication<Application>()
        manager.stop()
        app.stopService(Intent(app, DnsttVpnService::class.java))
    }

    fun restartTunnel() {
        val error = validationError(settings.value)
        if (error != null) {
            _actionMessage.value = error
            return
        }
        // Keep the foreground service alive while replacing the Go handle and
        // TUN interface; startTunnelService() sends a fresh start command.
        manager.stop()
        startTunnelService()
    }

    fun addResolver(address: String): Boolean {
        val err = manager.addResolver(address)
        _actionMessage.value = err
        return err == null
    }

    fun removeResolver(address: String) {
        _actionMessage.value = manager.removeResolver(address)
    }

    fun resetResolverHealth() {
        manager.resetResolverHealth()
        _actionMessage.value = "Resolver health reset"
    }

    fun clearLogs() {
        manager.clearLogs()
    }

    fun refresh() {
        manager.refresh()
    }

    fun clearActionMessage() {
        _actionMessage.value = null
    }
}
