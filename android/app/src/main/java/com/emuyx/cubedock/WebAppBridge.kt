package com.emuyx.cubedock

import android.view.HapticFeedbackConstants
import android.webkit.JavascriptInterface

/** JavaScript bridge exposed to the loopback WebUI as `window.CubeDockNative`. */
class WebAppBridge(private val activity: MainActivity) {
    @JavascriptInterface
    fun platform(): String = "android"

    /**
     * Current system night-mode state ("light" or "dark") from
     * Configuration.uiMode. WebView's prefers-color-scheme follows the app
     * theme, so the WebUI asks the host for the real system setting instead.
     */
    @JavascriptInterface
    fun systemTheme(): String = if (activity.systemThemeIsLight) "light" else "dark"

    @JavascriptInterface
    fun importPacks(profileId: String) {
        activity.runOnUiThread { activity.startPackImport(profileId) }
    }

    /** Keeps the system bars and window background in sync with the WebUI theme. */
    @JavascriptInterface
    fun setTheme(background: String, light: Boolean) {
        activity.runOnUiThread { activity.applyTheme(background, light) }
    }

    @JavascriptInterface
    fun haptic() {
        activity.runOnUiThread {
            activity.window.decorView.performHapticFeedback(HapticFeedbackConstants.CONTEXT_CLICK)
        }
    }

    @JavascriptInterface
    fun isIgnoringBatteryOptimizations(): Boolean = activity.isIgnoringBatteryOptimizations()

    /** Vendor ROM name (e.g. "MIUI / HyperOS") or "" on stock-like systems. */
    @JavascriptInterface
    fun batteryRomName(): String = activity.batteryRomName()

    @JavascriptInterface
    fun openBatterySettings() {
        activity.runOnUiThread { activity.openBatterySettings() }
    }

    /** Opens the vendor autostart/background manager, or app details as fallback. */
    @JavascriptInterface
    fun openBackgroundSettings() {
        activity.runOnUiThread { activity.openBackgroundSettings() }
    }
}
