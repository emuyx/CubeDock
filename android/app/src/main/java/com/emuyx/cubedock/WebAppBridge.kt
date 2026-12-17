package com.emuyx.cubedock

import android.view.HapticFeedbackConstants
import android.webkit.JavascriptInterface

/** JavaScript bridge exposed to the loopback WebUI as `window.CubeDockNative`. */
class WebAppBridge(private val activity: MainActivity) {
    @JavascriptInterface
    fun platform(): String = "android"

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

    @JavascriptInterface
    fun openBatterySettings() {
        activity.runOnUiThread { activity.openBatterySettings() }
    }
}
