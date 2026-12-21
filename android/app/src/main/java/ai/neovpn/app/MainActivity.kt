package ai.neovpn.app

import android.app.Activity
import android.content.Intent
import android.net.VpnService
import android.os.Bundle
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView

/**
 * NeoVPN main activity — skeleton UI.
 * The tunnel runs in NeoVpnService (a VpnService hosting the official
 * WireGuard tunnel library); this activity just starts/stops it and
 * shows status. See docs/ROADMAP.md phase P3.
 */
class MainActivity : Activity() {

    private lateinit var status: TextView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        val pad = (16 * resources.displayMetrics.density).toInt()
        val layout = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(pad, pad, pad, pad)
        }

        layout.addView(TextView(this).apply {
            text = getString(R.string.app_name)
            textSize = 24f
        })

        status = TextView(this).apply { text = "Idle" }
        layout.addView(status)

        layout.addView(Button(this).apply {
            text = "Connect"
            setOnClickListener { connect() }
        })

        layout.addView(Button(this).apply {
            text = "Disconnect"
            setOnClickListener {
                startService(Intent(this@MainActivity, NeoVpnService::class.java)
                    .setAction(NeoVpnService.ACTION_DISCONNECT))
                status.text = "Disconnected"
            }
        })

        setContentView(layout)
    }

    private fun connect() {
        val intent = VpnService.prepare(this)
        if (intent != null) {
            startActivityForResult(intent, 1)
        } else {
            onVpnPermissionGranted()
        }
    }

    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == 1) {
            if (resultCode == RESULT_OK) onVpnPermissionGranted()
            else status.text = "VPN permission denied"
        }
    }

    private fun onVpnPermissionGranted() {
        startService(Intent(this, NeoVpnService::class.java)
            .setAction(NeoVpnService.ACTION_CONNECT))
        status.text = "Connecting…"
    }
}
