package com.parewes.uniconnect

import android.Manifest
import android.app.Activity
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.webkit.WebViewAssetLoader
import org.json.JSONObject

/** Окно приложения: интерфейс — веб-страница из assets/web, всё системное — через [Bridge]. */
class MainActivity : Activity() {
    lateinit var web: WebView
    private var vpnOk: (() -> Unit)? = null
    private var vpnFail: ((String) -> Unit)? = null
    private var qrCallback: ((String?) -> Unit)? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val loader = WebViewAssetLoader.Builder()
            .addPathHandler("/assets/", WebViewAssetLoader.AssetsPathHandler(this))
            .build()
        web = WebView(this)
        web.setBackgroundColor(BG)
        web.settings.javaScriptEnabled = true
        web.settings.domStorageEnabled = true
        web.webViewClient = object : WebViewClient() {
            override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? =
                loader.shouldInterceptRequest(request.url)

            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                if (request.url.host == "appassets.androidplatform.net") return false
                try { startActivity(Intent(Intent.ACTION_VIEW, request.url)) } catch (_: Exception) {}
                return true
            }
        }
        web.webChromeClient = WebChromeClient()
        web.addJavascriptInterface(Bridge(this), "UCAndroid")
        setContentView(web)
        web.loadUrl("https://appassets.androidplatform.net/assets/web/index.html")
        if (Build.VERSION.SDK_INT >= 33) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQ_NOTIFY)
        }
    }

    /** «Назад» сначала закрывает шторку или вкладку в интерфейсе, на главном экране сворачивает приложение (VPN продолжает работать). */
    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        web.evaluateJavascript("window.ucBack ? window.ucBack() : false") { r ->
            if (r != "true") moveTaskToBack(true)
        }
    }

    /** Ответ на асинхронный вызов из JS: window.__uc.cb(id, json). */
    fun callback(id: String, json: String) {
        runOnUiThread {
            web.evaluateJavascript("window.__uc && window.__uc.cb(${JSONObject.quote(id)}, ${JSONObject.quote(json)})", null)
        }
    }

    /** Системный запрос «Разрешить VPN?» — один раз, дальше Android помнит. */
    fun withVpnPermission(ok: () -> Unit, fail: (String) -> Unit) {
        runOnUiThread {
            val intent = try { VpnService.prepare(this) } catch (e: Exception) { fail(e.message ?: "VPN недоступен"); return@runOnUiThread }
            if (intent == null) {
                ok()
            } else {
                vpnOk = ok
                vpnFail = fail
                @Suppress("DEPRECATION")
                startActivityForResult(intent, REQ_VPN)
            }
        }
    }

    fun pickQrImage(cb: (String?) -> Unit) {
        qrCallback = cb
        runOnUiThread {
            val i = Intent(Intent.ACTION_GET_CONTENT).setType("image/*").addCategory(Intent.CATEGORY_OPENABLE)
            try {
                @Suppress("DEPRECATION")
                startActivityForResult(Intent.createChooser(i, "Картинка с QR-кодом"), REQ_QR)
            } catch (e: Exception) {
                qrCallback = null
                cb(null)
            }
        }
    }

    @Deprecated("Activity API")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        @Suppress("DEPRECATION")
        super.onActivityResult(requestCode, resultCode, data)
        when (requestCode) {
            REQ_VPN -> {
                val ok = vpnOk
                val fail = vpnFail
                vpnOk = null
                vpnFail = null
                if (resultCode == RESULT_OK) ok?.invoke() else fail?.invoke("Нет разрешения на VPN")
            }
            REQ_QR -> {
                val cb = qrCallback ?: return
                qrCallback = null
                val uri = data?.data
                if (resultCode != RESULT_OK || uri == null) { cb(null); return }
                Thread { cb(Qr.decode(this, uri)) }.start()
            }
        }
    }

    companion object {
        const val BG = 0xFF0A120B.toInt()
        const val REQ_VPN = 1
        const val REQ_NOTIFY = 2
        const val REQ_QR = 3
    }
}
