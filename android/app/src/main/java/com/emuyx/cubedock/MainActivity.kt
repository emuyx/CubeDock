package com.emuyx.cubedock

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.text.Html
import android.view.View
import android.view.ViewGroup
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat

/**
 * Renders the existing WebUI from the loopback console. The Go engine lives in
 * CubeDockService and owns all room/auth state.
 */
class MainActivity : ComponentActivity() {
    private lateinit var webView: WebView
    private val handler = Handler(Looper.getMainLooper())
    private var loaded = false

    private val notificationPermission =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        webView = buildWebView()
        setContentView(webView)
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

    private fun buildWebView(): WebView {
        return WebView(this).apply {
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
            overScrollMode = View.OVER_SCROLL_NEVER
            isVerticalScrollBarEnabled = false
            isHorizontalScrollBarEnabled = false
            isLongClickable = false
            setOnLongClickListener { true }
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
            }
            webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                    val host = request.url.host
                    if (host == "127.0.0.1" || host == "localhost") return false
                    runCatching { startActivity(Intent(Intent.ACTION_VIEW, request.url)) }
                    return true
                }
            }
        }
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

    override fun onDestroy() {
        handler.removeCallbacksAndMessages(null)
        webView.destroy()
        super.onDestroy()
    }
}
