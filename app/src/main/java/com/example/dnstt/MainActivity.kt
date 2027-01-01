package com.example.dnstt

import android.Manifest
import android.app.Activity
import android.content.pm.PackageManager
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.core.app.ActivityCompat
import androidx.core.content.ContextCompat
import com.example.dnstt.ui.DnsttApp
import com.example.dnstt.ui.DnsttTheme
import com.example.dnstt.ui.DnsttViewModel

class MainActivity : ComponentActivity() {
    private val viewModel: DnsttViewModel by viewModels()

    private val vpnPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.StartActivityForResult()
    ) { result ->
        if (result.resultCode == Activity.RESULT_OK) {
            viewModel.startTunnelService()
        } else {
            viewModel.reportMessage("VPN permission denied")
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            ActivityCompat.requestPermissions(
                this,
                arrayOf(Manifest.permission.POST_NOTIFICATIONS),
                1001
            )
        }
        setContent {
            DnsttTheme {
                DnsttApp(
                    viewModel = viewModel,
                    onRequestStart = { requestStartTunnel() }
                )
            }
        }
    }

    private fun requestStartTunnel() {
        val current = viewModel.settings.value
        if (current.routeMode == "full" || current.routeMode == "split") {
            val prepareIntent = VpnService.prepare(this)
            if (prepareIntent != null) {
                vpnPermissionLauncher.launch(prepareIntent)
                return
            }
        }
        viewModel.startTunnelService()
    }
}
