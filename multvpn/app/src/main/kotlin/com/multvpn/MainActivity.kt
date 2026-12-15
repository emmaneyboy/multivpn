package com.multvpn

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContextReference
import androidx.compose.ui.samples.BasicSample
import androidx.compose.ui.unit.dp

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            MultiVPNTheme {
                // Box to host the main UI
                Box(modifier = Modifier.fillMaxSize()) {
                    Text(
                        text = "MultiVPN - VPN Client",
                        color = MaterialTheme.colorScheme.primary,
                        fontSize = 24.sp,
                        modifier = Modifier.align(center)
                    )
                }
            }
        }
    }
}

// Material 3 theme composable
@Composable
fun MultiVPNTheme(content: @Composable () -> Unit) {
    MaterialTheme {
        content()
    }
}