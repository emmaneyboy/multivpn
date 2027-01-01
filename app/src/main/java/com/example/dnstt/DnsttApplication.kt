package com.example.dnstt

import android.app.Application
import com.example.dnstt.tunnel.TunnelManager

class DnsttApplication : Application() {
    override fun onCreate() {
        super.onCreate()
        TunnelManager.init(this)
    }
}
