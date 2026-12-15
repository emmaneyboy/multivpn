package com.multvpn.model

enum class CloneStatus {
    CloneHealthy,
    CloneDegraded,
    CloneReconnecting,
    CloneQuarantined,
    CloneDisabled;

    override fun toString(): String = when (this) {
        CloneHealthy -> "Healthy"
        CloneDegraded -> "Degraded"
        CloneReconnecting -> "Reconnecting"
        CloneQuarantined -> "Quarantined"
        CloneDisabled -> "Disabled"
    }
}

data class CloneHealth(
    val cloneID: String = "",
    val status: CloneStatus,
    val latency: Long = 0,
    val lastSeen: Long = 0,
    val activeSessions: Int = 0,
    val loadFactor: Double = 0.0
)

data class CloneManagerState(
    val healthyClones: List<CloneHealth> = emptyList(),
    val degradedClones: List<CloneHealth> = emptyList(),
    val totalTx: Long = 0,
    val totalRx: Long = 0
)

data class Resolver(
    val id: String = "",
    val endpoint: String,
    val publicKey: String = "",
    val clonesAssigned: Int = 0
)
