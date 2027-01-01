package com.example.dnstt.ui

import android.app.Application
import android.content.Intent
import androidx.core.content.ContextCompat
import androidx.lifecycle.AndroidViewModel
import com.example.dnstt.data.AppSettings
import com.example.dnstt.service.DnsttVpnService
import com.example.dnstt.tunnel.TunnelManager
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

class DnsttViewModel(application: Application) : AndroidViewModel(application) {
    private val manager = TunnelManager.apply { init(application) }

    val settings: StateFlow<AppSettings> = manager.store.settings
    val snapshot = manager.snapshot

    private val _actionMessage = MutableStateFlow<String?>(null)
    val actionMessage: StateFlow<String?> = _actionMessage.asStateFlow()

    fun updateSettings(transform: (AppSettings) -> AppSettings) {
        manager.store.update(transform)
    }

    fun startTunnel() {
        val current = settings.value
        if (current.domain.isBlank() || current.publicKey.isBlank() ||
            current.resolvers.isBlank()
        ) {
            _actionMessage.value =
                "Enter a tunnel domain, server public key, and at least one DNS resolver first."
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
        app.stopService(Intent(app, DnsttVpnService::class.java))
        manager.stop()
    }

    fun restartTunnel() {
        stopTunnel()
        startTunnel()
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
