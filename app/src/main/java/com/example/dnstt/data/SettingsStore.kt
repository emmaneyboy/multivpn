package com.example.dnstt.data

import android.content.Context
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

data class AppSettings(
    val domain: String = "",
    val publicKey: String = "",
    val resolvers: String = "1.1.1.1, 8.8.8.8",
    val maxOutstanding: Int = 16,
    val queryIntervalMs: Int = 0,
    val adaptivePacing: Boolean = false,
    val queryTimeoutMs: Int = 20000,
    val connectTimeoutMs: Int = 30000,
    val listenPort: Int = 7000,
    val autoReconnect: Boolean = true,
    val authMode: String = "none",
    val username: String = "",
    val password: String = "",
    val authToken: String = "",
    val clientKey: String = ""
)

/** Persistent app configuration backed by SharedPreferences. */
class SettingsStore(context: Context) {
    private val prefs = context.getSharedPreferences("dnstt_settings", Context.MODE_PRIVATE)
    private val _settings = MutableStateFlow(load())
    val settings: StateFlow<AppSettings> = _settings.asStateFlow()

    private fun load(): AppSettings = AppSettings(
        domain = prefs.getString("domain", "") ?: "",
        publicKey = prefs.getString("publicKey", "") ?: "",
        resolvers = prefs.getString("resolvers", "1.1.1.1, 8.8.8.8") ?: "1.1.1.1, 8.8.8.8",
        maxOutstanding = prefs.getInt("maxOutstanding", 16),
        queryIntervalMs = prefs.getInt("queryIntervalMs", 0),
        adaptivePacing = prefs.getBoolean("adaptivePacing", false),
        queryTimeoutMs = prefs.getInt("queryTimeoutMs", 20000),
        connectTimeoutMs = prefs.getInt("connectTimeoutMs", 30000),
        listenPort = prefs.getInt("listenPort", 7000),
        autoReconnect = prefs.getBoolean("autoReconnect", true),
        authMode = prefs.getString("authMode", "none") ?: "none",
        username = prefs.getString("username", "") ?: "",
        password = prefs.getString("password", "") ?: "",
        authToken = prefs.getString("authToken", "") ?: "",
        clientKey = prefs.getString("clientKey", "") ?: ""
    )

    @Synchronized
    fun update(transform: (AppSettings) -> AppSettings) {
        val next = transform(_settings.value)
        prefs.edit()
            .putString("domain", next.domain)
            .putString("publicKey", next.publicKey)
            .putString("resolvers", next.resolvers)
            .putInt("maxOutstanding", next.maxOutstanding)
            .putInt("queryIntervalMs", next.queryIntervalMs)
            .putBoolean("adaptivePacing", next.adaptivePacing)
            .putInt("queryTimeoutMs", next.queryTimeoutMs)
            .putInt("connectTimeoutMs", next.connectTimeoutMs)
            .putInt("listenPort", next.listenPort)
            .putBoolean("autoReconnect", next.autoReconnect)
            .putString("authMode", next.authMode)
            .putString("username", next.username)
            .putString("password", next.password)
            .putString("authToken", next.authToken)
            .putString("clientKey", next.clientKey)
            .apply()
        _settings.value = next
    }

    companion object {
        fun splitResolvers(csv: String): List<String> =
            csv.split(',', '\n', '\r', ';')
                .map { it.trim() }
                .filter { it.isNotEmpty() }
                .distinct()
    }
}
