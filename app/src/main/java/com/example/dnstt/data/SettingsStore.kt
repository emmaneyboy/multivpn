package com.example.dnstt.data

import android.content.Context
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID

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
    val clientKey: String = "",
    val routeMode: String = "full",
    val splitMode: String = "exclude",
    val splitApps: String = "",
    val splitCidrs: String = "",
    val bypassLan: Boolean = true
)

enum class ClonePreset(val label: String) {
    EXACT("Exact copy"),
    FULL_ROUTE("Full route"),
    SPLIT_BYPASS_LAN("Split (bypass LAN)"),
    HIGH_CONCURRENCY("High concurrency"),
    CONSERVATIVE("Conservative");

    fun apply(base: AppSettings): AppSettings = when (this) {
        EXACT -> base
        FULL_ROUTE -> base.copy(routeMode = "full")
        SPLIT_BYPASS_LAN -> base.copy(
            routeMode = "split",
            splitMode = "exclude",
            bypassLan = true
        )
        HIGH_CONCURRENCY -> base.copy(maxOutstanding = 32, adaptivePacing = true)
        CONSERVATIVE -> base.copy(maxOutstanding = 8, queryIntervalMs = 50, adaptivePacing = false)
    }
}

data class TunnelProfile(
    val id: String = UUID.randomUUID().toString(),
    val name: String = "",
    val clonedFrom: String = "",
    val settings: AppSettings = AppSettings()
)

/** Persistent app configuration and profile store backed by SharedPreferences. */
class SettingsStore(context: Context) {
    private val prefs = context.getSharedPreferences("dnstt_settings", Context.MODE_PRIVATE)
    private val _settings = MutableStateFlow(load())
    val settings: StateFlow<AppSettings> = _settings.asStateFlow()

    private val _profiles = MutableStateFlow(loadProfiles())
    val profiles: StateFlow<List<TunnelProfile>> = _profiles.asStateFlow()

    private val _activeProfileId = MutableStateFlow(prefs.getString("activeProfileId", "") ?: "")
    val activeProfileId: StateFlow<String> = _activeProfileId.asStateFlow()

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
        clientKey = prefs.getString("clientKey", "") ?: "",
        routeMode = prefs.getString("routeMode", "full") ?: "full",
        splitMode = prefs.getString("splitMode", "exclude") ?: "exclude",
        splitApps = prefs.getString("splitApps", "") ?: "",
        splitCidrs = prefs.getString("splitCidrs", "") ?: "",
        bypassLan = prefs.getBoolean("bypassLan", true)
    )

    @Synchronized
    fun update(transform: (AppSettings) -> AppSettings) {
        val next = transform(_settings.value)
        saveActiveSettings(next)
    }

    private fun saveActiveSettings(next: AppSettings) {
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
            .putString("routeMode", next.routeMode)
            .putString("splitMode", next.splitMode)
            .putString("splitApps", next.splitApps)
            .putString("splitCidrs", next.splitCidrs)
            .putBoolean("bypassLan", next.bypassLan)
            .apply()
        _settings.value = next
    }

    private fun loadProfiles(): List<TunnelProfile> {
        val raw = prefs.getString("profiles_json", null) ?: return emptyList()
        return runCatching {
            val arr = JSONArray(raw)
            buildList {
                for (i in 0 until arr.length()) {
                    val obj = arr.optJSONObject(i) ?: continue
                    val id = obj.optString("id").ifBlank { UUID.randomUUID().toString() }
                    val name = obj.optString("name").ifBlank { "Profile ${i + 1}" }
                    val clonedFrom = obj.optString("clonedFrom", "")
                    val s = obj.optJSONObject("settings") ?: JSONObject()
                    add(
                        TunnelProfile(
                            id = id,
                            name = name,
                            clonedFrom = clonedFrom,
                            settings = AppSettings(
                                domain = s.optString("domain", ""),
                                publicKey = s.optString("publicKey", ""),
                                resolvers = s.optString("resolvers", "1.1.1.1, 8.8.8.8"),
                                maxOutstanding = s.optInt("maxOutstanding", 16),
                                queryIntervalMs = s.optInt("queryIntervalMs", 0),
                                adaptivePacing = s.optBoolean("adaptivePacing", false),
                                queryTimeoutMs = s.optInt("queryTimeoutMs", 20000),
                                connectTimeoutMs = s.optInt("connectTimeoutMs", 30000),
                                listenPort = s.optInt("listenPort", 7000),
                                autoReconnect = s.optBoolean("autoReconnect", true),
                                authMode = s.optString("authMode", "none"),
                                username = s.optString("username", ""),
                                password = s.optString("password", ""),
                                authToken = s.optString("authToken", ""),
                                clientKey = s.optString("clientKey", ""),
                                routeMode = s.optString("routeMode", "full"),
                                splitMode = s.optString("splitMode", "exclude"),
                                splitApps = s.optString("splitApps", ""),
                                splitCidrs = s.optString("splitCidrs", ""),
                                bypassLan = s.optBoolean("bypassLan", true)
                            )
                        )
                    )
                }
            }
        }.getOrDefault(emptyList())
    }

    private fun persistProfiles(list: List<TunnelProfile>, activeId: String = _activeProfileId.value) {
        val arr = JSONArray()
        for (p in list) {
            val s = p.settings
            val sObj = JSONObject()
                .put("domain", s.domain)
                .put("publicKey", s.publicKey)
                .put("resolvers", s.resolvers)
                .put("maxOutstanding", s.maxOutstanding)
                .put("queryIntervalMs", s.queryIntervalMs)
                .put("adaptivePacing", s.adaptivePacing)
                .put("queryTimeoutMs", s.queryTimeoutMs)
                .put("connectTimeoutMs", s.connectTimeoutMs)
                .put("listenPort", s.listenPort)
                .put("autoReconnect", s.autoReconnect)
                .put("authMode", s.authMode)
                .put("username", s.username)
                .put("password", s.password)
                .put("authToken", s.authToken)
                .put("clientKey", s.clientKey)
                .put("routeMode", s.routeMode)
                .put("splitMode", s.splitMode)
                .put("splitApps", s.splitApps)
                .put("splitCidrs", s.splitCidrs)
                .put("bypassLan", s.bypassLan)
            arr.put(
                JSONObject()
                    .put("id", p.id)
                    .put("name", p.name)
                    .put("clonedFrom", p.clonedFrom)
                    .put("settings", sObj)
            )
        }
        prefs.edit()
            .putString("profiles_json", arr.toString())
            .putString("activeProfileId", activeId)
            .apply()
        _profiles.value = list
        _activeProfileId.value = activeId
    }

    @Synchronized
    fun createProfile(
        name: String,
        settings: AppSettings = _settings.value,
        clonedFrom: String = "",
        activate: Boolean = true
    ): TunnelProfile {
        val profile = TunnelProfile(
            id = UUID.randomUUID().toString(),
            name = name.trim().ifBlank { "Profile ${_profiles.value.size + 1}" },
            clonedFrom = clonedFrom,
            settings = settings
        )
        val next = _profiles.value + profile
        val activeId = if (activate) profile.id else _activeProfileId.value
        persistProfiles(next, activeId)
        if (activate) saveActiveSettings(settings)
        return profile
    }

    @Synchronized
    fun updateProfile(
        id: String,
        name: String? = null,
        settings: AppSettings? = null
    ): Boolean {
        val current = _profiles.value
        val idx = current.indexOfFirst { it.id == id }
        if (idx < 0) return false
        val existing = current[idx]
        val updated = existing.copy(
            name = name?.trim()?.ifBlank { existing.name } ?: existing.name,
            settings = settings ?: existing.settings
        )
        val next = current.toMutableList().apply { this[idx] = updated }
        persistProfiles(next)
        if (_activeProfileId.value == id && settings != null) {
            saveActiveSettings(settings)
        }
        return true
    }

    @Synchronized
    fun deleteProfile(id: String): Boolean {
        val current = _profiles.value
        val next = current.filterNot { it.id == id }
        if (next.size == current.size) return false
        val activeId = if (_activeProfileId.value == id) "" else _activeProfileId.value
        persistProfiles(next, activeId)
        return true
    }

    @Synchronized
    fun cloneProfile(
        sourceId: String,
        preset: ClonePreset = ClonePreset.EXACT,
        newName: String? = null
    ): TunnelProfile? {
        val source = _profiles.value.firstOrNull { it.id == sourceId } ?: return null
        val cloneName = newName?.trim()?.takeIf { it.isNotEmpty() }
            ?: "${source.name} (${preset.label})"
        return createProfile(
            name = cloneName,
            settings = preset.apply(source.settings),
            clonedFrom = source.name,
            activate = false
        )
    }

    @Synchronized
    fun activateProfile(id: String): Boolean {
        val target = _profiles.value.firstOrNull { it.id == id } ?: return false
        persistProfiles(_profiles.value, id)
        saveActiveSettings(target.settings)
        return true
    }

    companion object {
        fun splitResolvers(csv: String): List<String> =
            csv.split(',', '\n', '\r', ';')
                .map { it.trim() }
                .filter { it.isNotEmpty() }
                .distinct()

        fun splitEntries(raw: String): List<String> =
            raw.split(',', '\n', '\r', ';')
                .map { it.trim() }
                .filter { it.isNotEmpty() }
                .distinct()
    }
}
