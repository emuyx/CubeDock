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
import org.json.JSONObject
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
        private const val PREFS = "cubedock-engine"
        private const val KEY_RESUME_ROOMS = "resume_rooms"

        @Volatile var port: Int = 0
            private set
        @Volatile var lastError: String = ""
            private set
        @Volatile var starting: Boolean = false
            private set
    }

    private var wakeLock: PowerManager.WakeLock? = null
    private var wifiLock: WifiManager.WifiLock? = null
    private val monitorLock = Any()
    @Volatile private var monitoring = false
    private var monitorThread: Thread? = null
    @Volatile private var lastNotificationText = ""

    override fun onCreate() {
        super.onCreate()
        createChannel()
        startForegroundCompat(notification("正在启动 CubeDock…"))
        acquireLocks()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopMonitor()
                getSharedPreferences(PREFS, MODE_PRIVATE).edit().putBoolean(KEY_RESUME_ROOMS, false).apply()
                stopEngine()
                stopSelf()
                return START_NOT_STICKY
            }
            else -> {
                acquireLocks()
                startEngine()
                startMonitor()
            }
        }
        return START_STICKY
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        // Keep the foreground engine alive when the task is swiped away; the
        // notification and its Stop action remain the explicit exit path.
        super.onTaskRemoved(rootIntent)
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
                // Read the resume flag before the monitor can update it.
                val shouldResume = getSharedPreferences(PREFS, MODE_PRIVATE)
                    .getBoolean(KEY_RESUME_ROOMS, false)
                port = nextPort
                updateNotification("服务正在运行")
                if (shouldResume) {
                    // If the process was restarted by the OS while rooms were
                    // running, resume them automatically.
                    runCatching { Mobile.call("start", "") }
                }
                startMonitor()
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
        stopMonitor()
        releaseLocks()
        try {
            Mobile.stop()
        } catch (_: Throwable) {
            // Best effort; the process may already be shutting down.
        }
    }

    private fun acquireLocks() {
        runCatching {
            if (wakeLock == null) {
                val power = getSystemService(PowerManager::class.java)
                wakeLock = power.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "CubeDock:engine").apply {
                    setReferenceCounted(false)
                    acquire()
                }
            }
        }
        runCatching {
            if (wifiLock == null) {
                val wifi = applicationContext.getSystemService(WifiManager::class.java)
                wifiLock = wifi.createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "CubeDock:engine").apply {
                    setReferenceCounted(false)
                    acquire()
                }
            }
        }
    }

    private fun releaseLocks() {
        runCatching { wakeLock?.let { if (it.isHeld) it.release() } }
        wakeLock = null
        runCatching { wifiLock?.let { if (it.isHeld) it.release() } }
        wifiLock = null
    }

    override fun onDestroy() {
        stopMonitor()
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
        if (text == lastNotificationText) return
        lastNotificationText = text
        getSystemService(NotificationManager::class.java).notify(NOTIFICATION_ID, notification(text))
    }

    private fun startMonitor() {
        synchronized(monitorLock) {
            if (monitoring) return
            monitoring = true
            monitorThread = Thread({
                while (monitoring) {
                    runCatching {
                        if (port > 0) {
                            updateNotification(refreshStatusText())
                        }
                    }
                    try {
                        Thread.sleep(2000)
                    } catch (_: InterruptedException) {
                        break
                    }
                }
            }, "cubedock-notify").apply {
                isDaemon = true
                start()
            }
        }
    }

    private fun stopMonitor() {
        monitoring = false
        synchronized(monitorLock) {
            monitorThread?.interrupt()
            monitorThread = null
        }
    }

    private fun refreshStatusText(): String {
        val running = runCatching {
            val raw = Mobile.statusJSON()
            val json = JSONObject(raw)
            val rooms = json.optJSONArray("rooms")
            var count = 0
            if (rooms != null) {
                for (index in 0 until rooms.length()) {
                    val phase = rooms.optJSONObject(index)?.optString("phase") ?: ""
                    if (phase.isNotEmpty() && phase != "stopped") count += 1
                }
            }
            count
        }.getOrDefault(0)
        val prefs = getSharedPreferences(PREFS, MODE_PRIVATE)
        val wasRunning = prefs.getBoolean(KEY_RESUME_ROOMS, false)
        if (wasRunning != (running > 0)) {
            prefs.edit().putBoolean(KEY_RESUME_ROOMS, running > 0).apply()
        }
        return if (running > 0) "正在运行 $running 个房间" else "服务正在运行"
    }
}
