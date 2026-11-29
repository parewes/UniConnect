package com.parewes.uniconnect

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.drawable.Icon
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.ParcelFileDescriptor
import org.json.JSONObject
import ucmobile.Platform
import ucmobile.Ucmobile
import java.io.File
import java.net.NetworkInterface
import java.util.concurrent.Executors

/**
 * VPN: Android даёт TUN-интерфейс, по нему работает UniConnect Core (sing-box + Xray + mihomo).
 * Само приложение UniConnect в VPN не входит: его соединения (к серверу, подписки, пинг) идут напрямую.
 */
class UcVpnService : VpnService() {
    companion object {
        const val ACTION_START = "com.parewes.uniconnect.START"
        const val ACTION_STOP = "com.parewes.uniconnect.STOP"
        private const val CHANNEL = "vpn"
        private const val NOTIFY_ID = 1

        @Volatile var running = false
        @Volatile var starting = false
        @Volatile var since = 0L
        @Volatile var lastError: String? = null
    }

    private val worker = Executors.newSingleThreadExecutor()
    private val cm by lazy { getSystemService(ConnectivityManager::class.java) }
    private var tun: ParcelFileDescriptor? = null
    private var appsMode = "all"
    private var apps = emptyList<String>()
    private var serverName = ""
    private var monitorThread: HandlerThread? = null
    private var netCallback: ConnectivityManager.NetworkCallback? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_START -> {
                val opts = try { JSONObject(intent.getStringExtra("opts") ?: "{}") } catch (_: Exception) { JSONObject() }
                appsMode = opts.optString("appsMode", "all")
                apps = opts.optJSONArray("apps")?.let { a -> (0 until a.length()).map { a.getString(it) } } ?: emptyList()
                serverName = opts.optString("serverName", "")
                starting = true
                lastError = null
                startForegroundCompat("Подключаю…")
                worker.execute { startCore() }
            }
            ACTION_STOP -> worker.execute { stopCore() }
            else -> if (!running) stopSelf()
        }
        return START_NOT_STICKY
    }

    private fun startCore() {
        try {
            if (Ucmobile.running()) Ucmobile.stop()
            closeTun()
            val dir = File(filesDir, "core").also { it.mkdirs() }
            File(dir, "core.log").let { if (it.length() > 2_000_000) it.delete() }
            val config = File(dir, "config.json").readText()
            Ucmobile.start(config, dir.absolutePath, platform)
            running = true
            since = System.currentTimeMillis()
            updateNotification("Подключено: $serverName")
        } catch (e: Throwable) {
            lastError = e.message ?: e.toString()
            running = false
            try { Ucmobile.stop() } catch (_: Throwable) {}
            closeTun()
            stopForegroundCompat()
            stopSelf()
        } finally {
            starting = false
        }
    }

    private fun stopCore() {
        try { Ucmobile.stop() } catch (_: Throwable) {}
        closeTun()
        running = false
        since = 0L
        stopForegroundCompat()
        stopSelf()
    }

    override fun onRevoke() {
        // VPN выключили в настройках Android или включили другой VPN
        worker.execute { stopCore() }
    }

    override fun onDestroy() {
        if (running) {
            try { Ucmobile.stop() } catch (_: Throwable) {}
            closeTun()
            running = false
        }
        super.onDestroy()
    }

    private fun closeTun() {
        try { tun?.close() } catch (_: Exception) {}
        tun = null
    }

    private val platform = object : Platform {
        override fun openTun(optionsJSON: String): Int {
            val o = JSONObject(optionsJSON)
            val b = this@UcVpnService.Builder().setSession("UniConnect")
            val mtu = o.optInt("mtu", 1500)
            b.setMtu(if (mtu in 1280..9000) mtu else 1500)
            var v6 = false
            o.optJSONArray("address")?.let { a ->
                for (i in 0 until a.length()) {
                    val (ip, len) = prefix(a.getString(i))
                    b.addAddress(ip, len)
                    if (ip.contains(':')) v6 = true
                }
            }
            val routes = o.optJSONArray("route")
            if (routes != null && routes.length() > 0) {
                for (i in 0 until routes.length()) {
                    val (ip, len) = prefix(routes.getString(i))
                    if (ip.contains(':') && !v6) continue
                    b.addRoute(ip, len)
                }
            } else {
                b.addRoute("0.0.0.0", 0)
                if (v6) b.addRoute("::", 0)
            }
            o.optJSONArray("dns")?.let { for (i in 0 until it.length()) b.addDnsServer(it.getString(i)) }
            if (appsMode == "only") {
                var n = 0
                for (p in apps) try { b.addAllowedApplication(p); n++ } catch (_: Exception) {}
                if (n == 0) b.addDisallowedApplication(packageName)
            } else {
                b.addDisallowedApplication(packageName)
                if (appsMode == "except") for (p in apps) try { b.addDisallowedApplication(p) } catch (_: Exception) {}
            }
            if (Build.VERSION.SDK_INT >= 29) b.setMetered(false)
            val pfd = b.establish() ?: throw Exception("Android не дал VPN-интерфейс: нет разрешения на VPN")
            closeTun()
            tun = pfd
            return pfd.fd
        }

        override fun protect(fd: Int): Boolean = this@UcVpnService.protect(fd)

        override fun interfaces(): String = Net.interfaces(cm)

        override fun startMonitor() {
            val t = HandlerThread("uc-net").also { it.start() }
            monitorThread = t
            val handler = Handler(t.looper)
            val cb = object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) { report(network) }
                override fun onLinkPropertiesChanged(network: Network, linkProperties: LinkProperties) { report(network) }
                override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) { report(network) }
                override fun onLost(network: Network) {
                    handler.postDelayed({
                        val now = cm.activeNetwork
                        if (now == null) Ucmobile.updateDefaultInterface("", -1, false) else report(now)
                    }, 300)
                }
            }
            netCallback = cb
            if (Build.VERSION.SDK_INT >= 26) cm.registerDefaultNetworkCallback(cb, handler) else cm.registerDefaultNetworkCallback(cb)
            handler.post { cm.activeNetwork?.let { report(it) } }
        }

        override fun stopMonitor() {
            netCallback?.let { try { cm.unregisterNetworkCallback(it) } catch (_: Exception) {} }
            netCallback = null
            monitorThread?.quitSafely()
            monitorThread = null
        }
    }

    private fun report(network: Network) {
        val lp = cm.getLinkProperties(network) ?: return
        val name = lp.interfaceName ?: return
        val idx = try { NetworkInterface.getByName(name)?.index ?: -1 } catch (_: Exception) { -1 }
        if (idx < 0) return
        val metered = cm.getNetworkCapabilities(network)?.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED) == false
        Ucmobile.updateDefaultInterface(name, idx, metered)
    }

    private fun prefix(s: String): Pair<String, Int> {
        val i = s.lastIndexOf('/')
        if (i < 0) return s to (if (s.contains(':')) 128 else 32)
        return s.substring(0, i) to s.substring(i + 1).toInt()
    }

    private fun buildNotification(text: String): Notification {
        val nm = getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= 26) {
            nm.createNotificationChannel(NotificationChannel(CHANNEL, "VPN", NotificationManager.IMPORTANCE_LOW))
        }
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val stop = PendingIntent.getService(this, 1, Intent(this, UcVpnService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE)
        @Suppress("DEPRECATION")
        val b = if (Build.VERSION.SDK_INT >= 26) Notification.Builder(this, CHANNEL) else Notification.Builder(this)
        return b.setSmallIcon(R.drawable.ic_stat)
            .setContentTitle("UniConnect")
            .setContentText(text)
            .setContentIntent(open)
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null as Icon?, "Отключить", stop).build())
            .build()
    }

    private fun startForegroundCompat(text: String) {
        val n = buildNotification(text)
        if (Build.VERSION.SDK_INT >= 34) startForeground(NOTIFY_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        else startForeground(NOTIFY_ID, n)
    }

    private fun updateNotification(text: String) {
        try { getSystemService(NotificationManager::class.java).notify(NOTIFY_ID, buildNotification(text)) } catch (_: Exception) {}
    }

    private fun stopForegroundCompat() {
        stopForeground(STOP_FOREGROUND_REMOVE) // minSdk 24
    }
}
