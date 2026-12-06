package com.emuyx.cubedock

import android.webkit.JavascriptInterface

/** JavaScript bridge exposed to the loopback WebUI as `window.CubeDockNative`. */
class WebAppBridge(private val activity: MainActivity) {
    @JavascriptInterface
    fun platform(): String = "android"

    @JavascriptInterface
    fun importPacks(profileId: String) {
        activity.runOnUiThread { activity.startPackImport(profileId) }
    }
}
