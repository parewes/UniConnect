package com.parewes.uniconnect

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.net.ConnectivityManager
import android.os.Build
import android.util.Base64
import android.webkit.JavascriptInterface
import android.widget.Toast
import org.json.JSONArray
import org.json.JSONObject
import ucmobile.Ucmobile
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.RandomAccessFile
import java.util.concurrent.Callable
import java.util.concurrent.Executors
import java.util.concurrent.FutureTask
import java.util.zip.Inflater

/** Мост для JS (window.UCAndroid). Долгие операции отвечают через MainActivity.callback. */
class Bridge(private val act: MainActivity) {
    private val ctx = act.applicationContext
    private val io = Executors.newCachedThreadPool()
    private val stateFile get() = File(ctx.filesDir, "state.json")
    private val coreDir get() = File(ctx.filesDir, "core").also { it.mkdirs() }
    private val cm get() = ctx.getSystemService(ConnectivityManager::class.java)

    private fun err(e: Throwable) = JSONObject().put("error", e.message ?: e.toString()).toString()
    private fun async(id: String, work: () -> String) {
        io.execute { act.callback(id, try { work() } catch (e: Throwable) { err(e) }) }
    }
    private fun <T> onUi(work: () -> T): T {
        val task = FutureTask(Callable { work() })
        act.runOnUiThread(task)
        return task.get()
    }

    @JavascriptInterface
    fun load(): String = try { stateFile.readText() } catch (_: Exception) { "" }

    @JavascriptInterface
    fun save(json: String) {
        try {
            val tmp = File(ctx.filesDir, "state.json.tmp")
            tmp.writeText(json)
            if (!tmp.renameTo(stateFile)) stateFile.writeText(json)
        } catch (_: Exception) {
        }
    }

    /** zlib (как inflateSync в Node) для ключей Amnezia vpn:// */
    @JavascriptInterface
    fun inflate(b64: String): String = try {
        val inf = Inflater()
        inf.setInput(Base64.decode(b64, Base64.DEFAULT))
        val out = ByteArrayOutputStream()
        val buf = ByteArray(8192)
        while (!inf.finished()) {
            val n = inf.inflate(buf)
            if (n == 0 && (inf.needsInput() || inf.needsDictionary())) break
            out.write(buf, 0, n)
        }
        inf.end()
        Base64.encodeToString(out.toByteArray(), Base64.NO_WRAP)
    } catch (_: Exception) { "" }

    @JavascriptInterface
    fun http(id: String, url: String, headers: String) = async(id) { Net.get(url, JSONObject(headers)).toString() }

    @JavascriptInterface
    fun ping(id: String, host: String, port: Int, timeoutMs: Int) =
        async(id) { JSONObject().put("ms", Net.ping(host, port, timeoutMs)).toString() }

    @JavascriptInterface
    fun ensureRuleSets(id: String, list: String) =
        async(id) { JSONObject().put("tags", Net.ensureRuleSets(coreDir, JSONArray(list))).toString() }

    @JavascriptInterface
    fun start(id: String, config: String, opts: String) {
        act.withVpnPermission(ok = {
            io.execute {
                try {
                    File(coreDir, "config.json").writeText(config)
                    UcVpnService.lastError = null
                    UcVpnService.starting = true
                    val intent = Intent(ctx, UcVpnService::class.java).setAction(UcVpnService.ACTION_START).putExtra("opts", opts)
                    if (Build.VERSION.SDK_INT >= 26) ctx.startForegroundService(intent) else ctx.startService(intent)
                    val until = System.currentTimeMillis() + 30_000
                    while (UcVpnService.starting && System.currentTimeMillis() < until) Thread.sleep(100)
                    val e = UcVpnService.lastError
                    act.callback(id, when {
                        UcVpnService.running -> JSONObject().put("ok", true).toString()
                        e != null -> JSONObject().put("error", e).toString()
                        else -> JSONObject().put("error", "Ядро не ответило за 30 секунд").toString()
                    })
                } catch (e: Throwable) {
                    UcVpnService.starting = false
                    act.callback(id, err(e))
                }
            }
        }, fail = { msg -> act.callback(id, JSONObject().put("error", msg).toString()) })
    }

    @JavascriptInterface
    fun stop() {
        try {
            ctx.startService(Intent(ctx, UcVpnService::class.java).setAction(UcVpnService.ACTION_STOP))
        } catch (_: Exception) {
        }
    }

    @JavascriptInterface
    fun status(): String = JSONObject()
        .put("running", UcVpnService.running)
        .put("starting", UcVpnService.starting)
        .put("since", UcVpnService.since)
        .put("error", UcVpnService.lastError ?: JSONObject.NULL)
        .toString()

    /** Последние ~64 КБ журнала ядра. */
    @JavascriptInterface
    fun log(): String = try {
        val f = File(coreDir, "core.log")
        if (!f.exists()) "" else RandomAccessFile(f, "r").use { r ->
            val n = minOf(r.length(), 65536L)
            r.seek(r.length() - n)
            val b = ByteArray(n.toInt())
            r.readFully(b)
            String(b, Charsets.UTF_8)
        }
    } catch (_: Exception) { "" }

    @JavascriptInterface
    fun apps(id: String) = async(id) {
        val pm = ctx.packageManager
        val out = JSONArray()
        @Suppress("DEPRECATION")
        val list = pm.getInstalledApplications(0)
        for (a in list.sortedBy { pm.getApplicationLabel(it).toString().lowercase() }) {
            if (a.packageName == ctx.packageName) continue
            val system = a.flags and ApplicationInfo.FLAG_SYSTEM != 0
            if (system && pm.getLaunchIntentForPackage(a.packageName) == null) continue
            out.put(JSONObject().put("pkg", a.packageName).put("label", pm.getApplicationLabel(a).toString()))
        }
        out.toString()
    }

    @JavascriptInterface
    fun clipboard(): String = try {
        onUi {
            val cb = ctx.getSystemService(ClipboardManager::class.java)
            cb.primaryClip?.getItemAt(0)?.coerceToText(ctx)?.toString() ?: ""
        }
    } catch (_: Exception) { "" }

    @JavascriptInterface
    fun copy(text: String) {
        act.runOnUiThread {
            ctx.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("UniConnect", text))
        }
    }

    @JavascriptInterface
    fun qrFromImage(id: String) {
        act.pickQrImage { text ->
            act.callback(id, if (text.isNullOrEmpty()) JSONObject().put("error", "QR-код на картинке не найден").toString()
            else JSONObject().put("text", text).toString())
        }
    }

    @JavascriptInterface
    fun systemDns(): String = try { Net.systemDns(cm).toString() } catch (_: Exception) { "[]" }

    @JavascriptInterface
    fun version(): String {
        val app = try { ctx.packageManager.getPackageInfo(ctx.packageName, 0).versionName ?: "" } catch (_: Exception) { "" }
        val core = try { Ucmobile.version() } catch (e: Throwable) { "ошибка: ${e.message}" }
        return JSONObject().put("app", app).put("core", core).put("android", Build.VERSION.SDK_INT)
            .put("model", "${Build.MANUFACTURER} ${Build.MODEL}").toString()
    }

    @JavascriptInterface
    fun toast(text: String) {
        act.runOnUiThread { Toast.makeText(ctx, text, Toast.LENGTH_SHORT).show() }
    }
}
