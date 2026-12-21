package ai.neovpn.app

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor

/**
 * NeoVpnService — Android VpnService skeleton.
 *
 * Planned implementation (docs/ROADMAP.md phase P3):
 *  - Host the official WireGuard tunnel library (com.wireguard.android:tunnel)
 *  - Read the same config.toml profiles as the CLI (shared formats)
 *  - Per-app split tunneling via Builder.addAllowedApplication / addDisallowedApplication
 *  - Foreground notification with connection status and blocked-domain counters
 */
class NeoVpnService : VpnService() {

    companion object {
        const val CHANNEL_ID = "neovpn_status"
        const val NOTIFICATION_ID = 42
        const val ACTION_CONNECT = "ai.neovpn.app.CONNECT"
        const val ACTION_DISCONNECT = "ai.neovpn.app.DISCONNECT"

        /** apps excluded from the VPN (per-app split tunneling) */
        val DISALLOWED_APPS = mutableListOf<String>()
    }

    private var tun: ParcelFileDescriptor? = null
    @Volatile private var running = false

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_DISCONNECT -> { stopVpn(); return START_NOT_STICKY }
            ACTION_CONNECT -> { startVpn(); return START_STICKY }
            else -> return START_NOT_STICKY
        }
    }

    private fun startVpn() {
        if (running) return
        startForeground(NOTIFICATION_ID, buildNotification("Starting…"))
        running = true

        val builder = Builder()
            .setSession("NeoVPN")
            .setMtu(1500)
            .addAddress("10.111.0.2", 32)
            .addRoute("0.0.0.0", 0)
            .addDnsServer("1.1.1.1")
        DISALLOWED_APPS.forEach { builder.addDisallowedApplication(it) }

        tun = builder.establish()
        // Phase P3: hand the tun fd to the WireGuard tunnel library and manage
        // the tunnel lifecycle; wire the blocklist/split rules from config.toml.
        updateNotification("Connected (skeleton — tunnel wiring in P3)")
    }

    private fun stopVpn() {
        running = false
        try { tun?.close() } catch (_: Throwable) {}
        tun = null
        stopForeground(true)
        stopSelf()
    }

    private fun buildNotification(text: String): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= 26) {
            nm.createNotificationChannel(
                NotificationChannel(CHANNEL_ID, "NeoVPN status",
                    NotificationManager.IMPORTANCE_LOW))
        }
        val pi = android.app.PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java),
            android.app.PendingIntent.FLAG_IMMUTABLE)
        return Notification.Builder(this, CHANNEL_ID)
            .setContentTitle("NeoVPN")
            .setContentText(text)
            .setOngoing(true)
            .setContentIntent(pi)
            .build()
    }

    private fun updateNotification(text: String) {
        val nm = getSystemService(NotificationManager::class.java)
        nm.notify(NOTIFICATION_ID, buildNotification(text))
    }

    override fun onRevoke() { stopVpn(); super.onRevoke() }
    override fun onDestroy() { stopVpn(); super.onDestroy() }
}
