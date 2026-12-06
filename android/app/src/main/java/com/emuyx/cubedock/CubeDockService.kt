package com.emuyx.cubedock

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.wifi.WifiManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import mobile.Mobile
import java.io.File

/**
 * Keeps the embedded Go engine and loopback console alive while the app is in
 * the background. MainActivity only renders the WebView.
 */
class CubeDockService : Service() {
    companion object {
        const val ACTION_START = "com.emuyx.cubedock.START"
        const val ACTION_STOP = "com.emuyx.cubedock.STOP"

        private const val CHANNEL_ID = "cubedock-engine"
        private const val NOTIFICATION_ID = 4101

        @Volatile var port: Int = 0
            private set
        @Volatile var lastError: String = ""
            private set
        @Volatile var starting: Boolean = false
            private set
    }

    private var wakeLock: PowerManager.WakeLock? = null
    private var wifiLock: WifiManager.WifiLock? = null

    override fun onCreate() {
        super.onCreate()
        createChannel()
        startForegroundCompat(notification("正在启动 CubeDock…"))
        acquireLocks()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopEngine()
                stopSelf()
                return START_NOT_STICKY
            }
            else -> startEngine()
        }
        return START_STICKY
    }

    private fun startEngine() {
        if (starting || port > 0) return
        starting = true
        lastError = ""
        Thread({
            try {
                val dataDir = filesDir.absolutePath
                val logDir = File(cacheDir, "logs").apply { mkdirs() }.absolutePath
                Mobile.startWithSecretStore(
                    dataDir,
                    logDir,
                    "",
                    BuildConfig.VERSION_NAME,
                    KeystoreSecretStore(),
                )
                val nextPort = Mobile.port().toInt()
                if (nextPort <= 0) throw IllegalStateException("引擎未返回控制台端口")
                port = nextPort
                updateNotification("控制台已就绪 · 127.0.0.1:$nextPort")
            } catch (failure: Throwable) {
                lastError = failure.message ?: "引擎启动失败"
                port = 0
                updateNotification("启动失败：$lastError")
            } finally {
                starting = false
            }
        }, "cubedock-engine-start").start()
    }

    private fun stopEngine() {
        port = 0
        releaseLocks()
        try {
            Mobile.stop()
        } catch (_: Throwable) {
            // Best effort; the process may already be shutting down.
        }
    }

    private fun acquireLocks() {
        if (wakeLock == null) {
            val power = getSystemService(PowerManager::class.java)
            wakeLock = power.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "CubeDock:engine").apply {
                setReferenceCounted(false)
                acquire()
            }
        }
        if (wifiLock == null) {
            val wifi = applicationContext.getSystemService(WifiManager::class.java)
            wifiLock = wifi.createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "CubeDock:engine").apply {
                setReferenceCounted(false)
                acquire()
            }
        }
    }

    private fun releaseLocks() {
        wakeLock?.let { if (it.isHeld) it.release() }
        wakeLock = null
        wifiLock?.let { if (it.isHeld) it.release() }
        wifiLock = null
    }

    override fun onDestroy() {
        stopEngine()
        releaseLocks()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun createChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(
                CHANNEL_ID,
                "CubeDock 引擎",
                NotificationManager.IMPORTANCE_LOW,
            ).apply {
                description = "保持 CubeDock 房间在后台运行"
            }
            getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
        }
    }

    private fun startForegroundCompat(notification: Notification) {
        val type = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
        } else {
            0
        }
        ServiceCompat.startForeground(this, NOTIFICATION_ID, notification, type)
    }

    private fun notification(text: String): Notification {
        val open = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val stop = PendingIntent.getService(
            this,
            1,
            Intent(this, CubeDockService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setContentTitle("CubeDock")
            .setContentText(text)
            .setSmallIcon(R.drawable.ic_stat_cubedock)
            .setContentIntent(open)
            .setOngoing(true)
            .addAction(android.R.drawable.ic_menu_close_clear_cancel, "停止", stop)
            .build()
    }

    private fun updateNotification(text: String) {
        getSystemService(NotificationManager::class.java).notify(NOTIFICATION_ID, notification(text))
    }
}
