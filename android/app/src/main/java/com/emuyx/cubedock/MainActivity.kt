package com.emuyx.cubedock

import android.Manifest
import android.content.ComponentName
import android.content.Intent
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.drawable.ColorDrawable
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.provider.OpenableColumns
import android.provider.Settings
import android.text.Html
import android.view.View
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import mobile.Mobile
import java.io.File

private const val LIGHT_BACKGROUND = "#f6f6f8"
private const val DARK_BACKGROUND = "#0c0c0f"

/**
 * Renders the existing WebUI from the loopback console. The Go engine lives in
 * CubeDockService and owns all room/auth state.
 */
class MainActivity : ComponentActivity() {
    private lateinit var webView: WebView
    private val handler = Handler(Looper.getMainLooper())
    private var loaded = false

    // System night mode from Configuration.uiMode. WebView's
    // prefers-color-scheme follows the app theme's isLightTheme, not this, so
    // the WebUI reads the real system state through the CubeDockNative bridge.
    @Volatile
    private var systemLight = false
    private var insetTopDp = 0f
    private var insetBottomDp = 0f
    private var insetLeftDp = 0f
    private var insetRightDp = 0f

    private val notificationPermission =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { }

    private var pendingPackProfile: String? = null
    private val packPicker =
        registerForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
            val profileId = pendingPackProfile
            pendingPackProfile = null
            if (!profileId.isNullOrBlank() && uris.isNotEmpty()) {
                importPacks(profileId, uris)
            }
        }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        systemLight = systemIsLight(resources.configuration)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        window.statusBarColor = Color.TRANSPARENT
        window.navigationBarColor = Color.TRANSPARENT
        webView = buildWebView()
        setContentView(webView)
        applyInsets()
        applyTheme(if (systemLight) LIGHT_BACKGROUND else DARK_BACKGROUND, systemLight)
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                // Let the WebUI close dialogs, leave the account dashboard or
                // return to the home tab before falling back to WebView history.
                webView.evaluateJavascript(
                    "(window.cubedockHandleBack && window.cubedockHandleBack()) === true",
                ) { handled ->
                    if (handled == "true") return@evaluateJavascript
                    if (webView.canGoBack()) {
                        webView.goBack()
                    } else {
                        moveTaskToBack(true)
                    }
                }
            }
        })
        ContextCompat.startForegroundService(
            this,
            Intent(this, CubeDockService::class.java).setAction(CubeDockService.ACTION_START),
        )
        requestNotifications()
        waitForEngine()
    }

    private fun applyInsets() {
        // Edge-to-edge: expose the system bar/IME insets to the WebUI as CSS
        // custom properties. The app bar and bottom navigation then extend
        // their own backgrounds under the system bars, so the status bar and
        // gesture bar blend with the app instead of sitting on a separate
        // window-background strip.
        ViewCompat.setOnApplyWindowInsetsListener(webView) { _, insets ->
            val bars = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout(),
            )
            val ime = insets.getInsets(WindowInsetsCompat.Type.ime())
            val density = resources.displayMetrics.density
            val gap = 8 * density
            insetTopDp = (bars.top + gap) / density
            insetBottomDp = (maxOf(bars.bottom, ime.bottom) + gap) / density
            insetLeftDp = bars.left / density
            insetRightDp = bars.right / density
            applyCssInsets()
            WindowInsetsCompat.CONSUMED
        }
    }

    internal fun applyCssInsets() {
        if (!::webView.isInitialized) return
        val script = """
            document.documentElement.style.setProperty('--cd-inset-top', '${insetTopDp}px');
            document.documentElement.style.setProperty('--cd-inset-bottom', '${insetBottomDp}px');
            document.documentElement.style.setProperty('--cd-inset-left', '${insetLeftDp}px');
            document.documentElement.style.setProperty('--cd-inset-right', '${insetRightDp}px');
        """.trimIndent()
        webView.evaluateJavascript(script, null)
    }

    internal fun applyTheme(background: String, light: Boolean) {
        val color = runCatching { Color.parseColor(background) }
            .getOrDefault(Color.rgb(20, 22, 37))
        window.setBackgroundDrawable(ColorDrawable(color))
        window.statusBarColor = color
        window.navigationBarColor = color
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            window.isStatusBarContrastEnforced = false
            window.isNavigationBarContrastEnforced = false
        }
        WindowInsetsControllerCompat(window, window.decorView).apply {
            isAppearanceLightStatusBars = light
            isAppearanceLightNavigationBars = light
        }
    }

    private fun buildWebView(): WebView {
        return WebView(this).apply {
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            setBackgroundColor(Color.parseColor(if (systemLight) LIGHT_BACKGROUND else DARK_BACKGROUND))
            overScrollMode = View.OVER_SCROLL_NEVER
            isVerticalScrollBarEnabled = false
            isHorizontalScrollBarEnabled = false
            isLongClickable = false
            setOnLongClickListener { true }
            addJavascriptInterface(WebAppBridge(this@MainActivity), "CubeDockNative")
            settings.apply {
                javaScriptEnabled = true
                domStorageEnabled = true
                allowFileAccess = false
                allowContentAccess = false
                builtInZoomControls = false
                displayZoomControls = false
                setSupportZoom(false)
                javaScriptCanOpenWindowsAutomatically = false
                setSupportMultipleWindows(false)
                mediaPlaybackRequiresUserGesture = true
                mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                // The WebUI uses this token to select MobileAppShell even
                // after /login redirects drop the ?app=1 query parameter.
                userAgentString = userAgentString + " CubeDockApp/1.0"
                // The WebUI applies its own light/dark theme; never let
                // WebView algorithmically darken the page.
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    setAlgorithmicDarkeningAllowed(false)
                } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    @Suppress("DEPRECATION")
                    forceDark = WebSettings.FORCE_DARK_OFF
                }
            }
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView, url: String) {
                    applyCssInsets()
                }

                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                    val uri = request.url
                    if (isConsoleUrl(uri)) return false
                    val host = uri.host
                    // Never load another loopback port in the app WebView: it
                    // could belong to a dev server or another app and would
                    // receive the CubeDockNative bridge and loopback cookies.
                    if (host == "127.0.0.1" || host == "localhost") return true
                    if (uri.scheme == "http" || uri.scheme == "https") {
                        runCatching { startActivity(Intent(Intent.ACTION_VIEW, uri)) }
                    }
                    return true
                }
            }
        }
    }

    private fun isConsoleUrl(uri: Uri): Boolean {
        val host = uri.host ?: return false
        val port = CubeDockService.port
        return port > 0 && uri.scheme == "http" &&
            (host == "127.0.0.1" || host == "localhost") && uri.port == port
    }

    private fun requestNotifications() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    private fun waitForEngine() {
        val startedAt = System.currentTimeMillis()
        val poll = object : Runnable {
            override fun run() {
                if (isFinishing || isDestroyed) return
                val port = CubeDockService.port
                if (port > 0) {
                    if (!loaded) {
                        loaded = true
                        // The host owns console auth on Android: inject the
                        // per-process session cookie into our own WebView and
                        // open the console without setup/login.
                        val cookie = Mobile.sessionCookie()
                        if (cookie.isNotBlank()) {
                            val cookies = CookieManager.getInstance()
                            cookies.setAcceptCookie(true)
                            cookies.setCookie("http://127.0.0.1:$port", cookie)
                            cookies.flush()
                        }
                        webView.loadUrl("http://127.0.0.1:$port/?app=1")
                    }
                    return
                }
                if (CubeDockService.lastError.isNotEmpty()) {
                    showMessage("CubeDock 启动失败", CubeDockService.lastError)
                    return
                }
                if (System.currentTimeMillis() - startedAt > 30_000) {
                    showMessage("CubeDock 启动超时", "请检查通知栏或日志后重试。")
                    return
                }
                handler.postDelayed(this, 200)
            }
        }
        handler.post(poll)
    }

    private fun showMessage(title: String, message: String) {
        val safeTitle = Html.escapeHtml(title)
        val safeMessage = Html.escapeHtml(message)
        val html = """<!doctype html>
            <meta name="viewport" content="width=device-width, initial-scale=1">
            <body style="font-family:sans-serif;padding:32px;background:#141625;color:#f4eef5">
            <h2>$safeTitle</h2><p>$safeMessage</p>
            <p><a style="color:#f2a7c3" href="javascript:location.reload()">重试</a></p>
            </body>"""
        webView.loadDataWithBaseURL(null, html, "text/html", "utf-8", null)
    }

    internal fun isIgnoringBatteryOptimizations(): Boolean {
        val power = getSystemService(PowerManager::class.java) ?: return false
        return power.isIgnoringBatteryOptimizations(packageName)
    }

    /** Detects vendor ROMs that apply their own background limits besides Doze. */
    internal fun batteryRomName(): String = detectedBatteryRom

    private val detectedBatteryRom: String by lazy { detectBatteryRom() }

    private fun detectBatteryRom(): String {
        val id = "${Build.MANUFACTURER} ${Build.BRAND}".lowercase()
        return when {
            systemProperty("ro.miui.ui.version.name").isNotBlank() ||
                systemProperty("ro.mi.os.version.name").isNotBlank() ||
                id.contains("xiaomi") || id.contains("redmi") || id.contains("poco") -> "MIUI / HyperOS"
            systemProperty("ro.build.version.emui").isNotBlank() ||
                systemProperty("ro.build.version.harmony").isNotBlank() ||
                id.contains("huawei") || id.contains("honor") -> "EMUI / HarmonyOS"
            systemProperty("ro.build.version.opporom").isNotBlank() ||
                systemProperty("ro.build.version.oplusrom").isNotBlank() ||
                id.contains("oppo") || id.contains("realme") || id.contains("oneplus") -> "ColorOS"
            systemProperty("ro.vivo.os.version").isNotBlank() ||
                id.contains("vivo") || id.contains("iqoo") -> "OriginOS / Funtouch"
            systemProperty("ro.flyme.version").isNotBlank() || id.contains("meizu") -> "Flyme"
            id.contains("samsung") -> "One UI"
            else -> ""
        }
    }

    private fun systemProperty(name: String): String = runCatching {
        val properties = Class.forName("android.os.SystemProperties")
        val get = properties.getMethod("get", String::class.java)
        (get.invoke(null, name) as? String).orEmpty()
    }.getOrDefault("")

    internal fun openBatterySettings() {
        // Prefer the direct "allow background" prompt; fall back to the system
        // battery-optimization list on devices that do not expose it.
        val direct = Intent(
            Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
            Uri.parse("package:$packageName"),
        )
        val fallback = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
        runCatching { startActivity(direct) }
            .onFailure {
                runCatching { startActivity(fallback) }
                    .onFailure { openAppDetailsSettings() }
            }
    }

    internal fun openBackgroundSettings() {
        // Doze whitelist is not enough on vendor ROMs that have their own
        // autostart/background managers. Try the known ROM pages first and
        // fall back to the app details page.
        for (intent in backgroundSettingsIntents()) {
            if (runCatching { startActivity(intent) }.isSuccess) return
        }
        openAppDetailsSettings()
    }

    private fun backgroundSettingsIntents(): List<Intent> {
        val id = "${Build.MANUFACTURER} ${Build.BRAND}".lowercase()
        val intents = mutableListOf<Intent>()
        if (id.contains("xiaomi") || id.contains("redmi") || id.contains("poco")) {
            intents += Intent().setComponent(
                ComponentName("com.miui.securitycenter", "com.miui.permcenter.autostart.AutoStartManagementActivity"),
            )
            intents += Intent().setComponent(
                ComponentName("com.miui.securitycenter", "com.miui.powerkeeper.ui.HiddenAppsContainerManagementActivity"),
            )
        }
        if (id.contains("huawei") || id.contains("honor")) {
            intents += Intent().setComponent(
                ComponentName("com.huawei.systemmanager", "com.huawei.systemmanager.startupmgr.ui.StartupNormalAppListActivity"),
            )
            intents += Intent().setComponent(
                ComponentName("com.huawei.systemmanager", "com.huawei.systemmanager.optimize.process.ProtectActivity"),
            )
        }
        if (id.contains("oppo") || id.contains("realme") || id.contains("oneplus")) {
            intents += Intent().setComponent(
                ComponentName("com.coloros.safecenter", "com.coloros.safecenter.permission.startup.StartupAppListActivity"),
            )
            intents += Intent().setComponent(
                ComponentName("com.oplus.safecenter", "com.oplus.safecenter.permission.startup.StartupAppListActivity"),
            )
            intents += Intent().setComponent(
                ComponentName("com.coloros.oppoguardelf", "com.coloros.powermanager.fuelgaue.PowerUsageModelActivity"),
            )
        }
        if (id.contains("vivo") || id.contains("iqoo")) {
            intents += Intent().setComponent(
                ComponentName("com.iqoo.secure", "com.iqoo.secure.ui.phoneoptimize.BgStartUpManager"),
            )
            intents += Intent().setComponent(
                ComponentName("com.vivo.permissionmanager", "com.vivo.permissionmanager.activity.BgStartUpManagerActivity"),
            )
        }
        if (id.contains("meizu")) {
            intents += Intent().setComponent(
                ComponentName("com.meizu.safe", "com.meizu.safe.permission.SmartBGActivity"),
            )
        }
        if (id.contains("samsung")) {
            intents += Intent().setComponent(
                ComponentName("com.samsung.android.lool", "com.samsung.android.sm.ui.battery.BatteryActivity"),
            )
        }
        return intents
    }

    private fun openAppDetailsSettings() {
        val details = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$packageName"))
        runCatching { startActivity(details) }
            .onFailure {
                runCatching { startActivity(Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)) }
            }
    }

    internal fun startPackImport(profileId: String) {
        if (profileId.isBlank()) {
            Toast.makeText(this, "请先选择配置方案", Toast.LENGTH_SHORT).show()
            return
        }
        pendingPackProfile = profileId
        packPicker.launch(arrayOf("*/*"))
    }

    private fun importPacks(profileId: String, uris: List<Uri>) {
        Thread({
            val dirPath = Mobile.packDir(profileId)
            if (dirPath.isBlank()) {
                runOnUiThread {
                    Toast.makeText(this, "引擎尚未就绪，无法导入资源包", Toast.LENGTH_LONG).show()
                }
                return@Thread
            }
            val dir = File(dirPath).apply { mkdirs() }
            var imported = 0
            var failed = 0
            uris.forEach { uri ->
                val target = File(dir, packName(uri))
                try {
                    contentResolver.openInputStream(uri)?.use { input ->
                        target.outputStream().use { output -> input.copyTo(output) }
                    } ?: error("无法读取所选文件")
                    imported += 1
                } catch (_: Throwable) {
                    failed += 1
                    target.delete()
                }
            }
            runOnUiThread {
                val message = if (failed == 0) {
                    "已导入 $imported 个资源包"
                } else {
                    "导入完成：成功 $imported，失败 $failed"
                }
                Toast.makeText(this, message, Toast.LENGTH_LONG).show()
                webView.evaluateJavascript(
                    "window.cubedockPacksChanged && window.cubedockPacksChanged()",
                    null,
                )
            }
        }, "cubedock-pack-import").start()
    }

    private fun packName(uri: Uri): String {
        var name = uri.lastPathSegment ?: "pack-${System.currentTimeMillis()}.mcpack"
        contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
            if (cursor.moveToFirst()) {
                val index = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (index >= 0) cursor.getString(index)?.let { name = it }
            }
        }
        val base = name.substringAfterLast('/').substringAfterLast('\\')
        val cleaned = base.replace(Regex("[^\\p{L}\\p{N}._-]"), "_").trim('_', '.')
        return if (cleaned.isBlank()) "pack-${System.currentTimeMillis()}.mcpack" else cleaned.take(120)
    }

    // True only for an affirmative light system theme; UI_MODE_NIGHT_UNDEFINED
    // is treated as dark, matching the WebUI default.
    private fun systemIsLight(configuration: Configuration): Boolean =
        (configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_NO

    internal val systemThemeIsLight: Boolean
        get() = systemLight

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        val light = systemIsLight(newConfig)
        if (light == systemLight) return
        systemLight = light
        // Let the WebUI decide: it re-applies the effective theme (manual
        // light/dark or system) through setTheme, so native bars stay in sync
        // without overriding an explicit in-app choice.
        if (::webView.isInitialized) {
            webView.evaluateJavascript(
                "window.cubedockSystemThemeChanged && window.cubedockSystemThemeChanged($light)",
                null,
            )
        }
    }

    override fun onDestroy() {
        handler.removeCallbacksAndMessages(null)
        webView.destroy()
        super.onDestroy()
    }
}
