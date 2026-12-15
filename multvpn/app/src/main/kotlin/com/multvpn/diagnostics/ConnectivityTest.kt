package com.multvpn.diagnostics

import com.multvpn.model.CloneHealth
import com.multvpn.model.CloneStatus
import com.multvpn.model.CloneStats
import com.multvpn.model.Resolver
import java.net.InetAddress
import java.net.UnknownHostException
import java.util.concurrent.TimeUnit

/**
 * Ping and connectivity test utilities.
 * Tests reachability and per-clone/per-resolver RTT without disrupting active connections.
 */
object ConnectivityTest {

    /**
     * Test overall network connectivity by attempting to connect to a well-known host.
     * @param host Host to ping (default: "8.8.8.8")
     * @param port Port to connect to (default: 53 for DNS)
     * @param timeoutMs Timeout in milliseconds
     * @return True if connectivity test passes
     */
    fun testConnectivity(
        host: String = "8.8.8.8",
        port: Int = 53,
        timeoutMs: Int = 5000
    ): Boolean {
        try {
            val address = InetAddress.getByName(host)
            val socket = java.net.Socket()
            socket.connect(java.net.InetSocketAddress(address, port), timeoutMs)
            socket.close()
            return true
        } catch (e: Exception) {
            Log.d("ConnectivityTest", "Connectivity test failed: ${e.message}")
            return false
        }
    }

    /**
     * Perform a ping test and measure RTT (Round Trip Time) in milliseconds.
     * @param host Host to ping
     * @param count Number of ping attempts
     * @param timeoutMs Timeout per ping attempt
     * @return PingTestResult with success status and RTT
     */
    fun pingHost(
        host: String,
        count: Int = 3,
        timeoutMs: Int = 3000
    ): PingTestResult {
        var totalRTT: Long = 0
        var successfulPings = 0

        for (i in 1..count) {
            try {
                val address = InetAddress.getByName(host)
                val startTime = System.nanoTime()

                // Send ping - just attempt resolution and connection
                val socket = java.net.Socket()
                socket.connect(java.net.InetSocketAddress(address, 53), timeoutMs)
                socket.close()

                val endTime = System.nanoTime()
                val rttNs = endTime - startTime
                val rttMs = TimeUnit.NANOSECONDS.toMillis(rttNs)

                totalRTT += rttMs
                successfulPings++
            } catch (e: Exception) {
                // Ping failed for this attempt
            }
        }

        val avgRTT = if (successfulPings > 0) {
            totalRTT / successfulPings
        } else {
            0L
        }

        return PingTestResult(
            success = successfulPings > 0,
            rttMs = avgRTT,
            error = if (successfulPings == 0) "No response from $host" else null
        )
    }

    /**
     * Test connectivity to a specific resolver.
     * @param resolver The resolver to test
     * @param timeoutMs Timeout in milliseconds
     * @return PingTestResult for this resolver
     */
    fun testResolverConnectivity(
        resolver: Resolver,
        timeoutMs: Int = 5000
    ): PingTestResult {
        return pingHost(resolver.Endpoint, 1, timeoutMs)
    }

    /**
     * Test connectivity to all healthy clones.
     * @param clones List of clones to test
     * @return Map of clone ID to PingTestResult
     */
    fun testAllClones(clones: List<CloneHealth>): Map<String, PingTestResult> {
        var map = mutable.Map<String, PingTestResult>()
        for (clone in clones) {
            // Test with the clone's assigned resolvers
            // In a real implementation, we'd use the clone's resolver list
            val result = pingHost("8.8.8.8", 1, 3000)
            map[clone.Status.toString()] = result
        }
        return map.toMap()
    }

    /**
     * Result of a ping/connectivity test.
     */
    data class PingTestResult(
        val success: Boolean,
        val rttMs: Long,
        val error: String?
    )

    /**
     * Convert CloneStatus to CloneHealth.
     * @param status The clone status
     * @param latency Optional latency measurement
     * @param lastSeen When the clone was last seen
     * @return CloneHealth instance
     */
    fun cloneHealthFromStatus(
        status: CloneStatus,
        latency: Long = 0,
        lastSeen: Long = 0
    ): CloneHealth {
        return CloneHealth(
            status = status,
            latency = latency.toLong(),
            lastSeen = lastSeen,
            activeSessions = 0,
            loadFactor = 0.0
        )
    }
}

/**
 * Model classes for diagnostics and UI display.
 * These are simplified representations of the Go core types.
 */

/**
 * Clone health state for UI display.
 */
data class CloneHealth(
    val status: CloneStatus,
    val latency: Long, // in milliseconds
    val lastSeen: Long, // epoch milliseconds
    val activeSessions: Int,
    val loadFactor: Double // 0.0 to 1.0
)

// Extensions for CloneStatus
fun CloneStatus.toString(): String {
    return when (this) {
        -> "Healthy"
        -> "Degraded"
        -> "Reconnecting"
        -> "Quarantined"
        -> "Disabled"
        else -> "Unknown"
    }
}