package com.parewes.uniconnect

import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.NetworkInterface
import java.net.Socket
import java.net.URL

/** Сеть для интерфейса: загрузка подписок, пинг серверов, наборы правил, список интерфейсов для ядра. */
object Net {
    private fun open(url: String, headers: JSONObject?, timeoutMs: Int): HttpURLConnection {
        var u = URL(url)
        repeat(6) {
            val c = u.openConnection() as HttpURLConnection
            c.instanceFollowRedirects = false
            c.connectTimeout = timeoutMs
            c.readTimeout = timeoutMs
            c.setRequestProperty("Accept-Encoding", "identity")
            if (headers != null) for (k in headers.keys()) c.setRequestProperty(k, headers.optString(k))
            val code = c.responseCode
            if (code in 300..399) {
                val loc = c.getHeaderField("Location")
                c.disconnect()
                if (loc.isNullOrEmpty()) throw Exception("Перенаправление без адреса")
                u = URL(u, loc)
            } else {
                return c
            }
        }
        throw Exception("Слишком много перенаправлений")
    }

    /** GET → { status, text, headers }. */
    fun get(url: String, headers: JSONObject?): JSONObject {
        val c = open(url, headers, 20000)
        try {
            val status = c.responseCode
            val stream = if (status in 200..399) c.inputStream else c.errorStream
            val text = stream?.use { it.readBytes().toString(Charsets.UTF_8) } ?: ""
            val h = JSONObject()
            for ((k, v) in c.headerFields) if (k != null && v != null && v.isNotEmpty()) h.put(k, v[0])
            return JSONObject().put("status", status).put("text", text).put("headers", h)
        } finally {
            c.disconnect()
        }
    }

    /** Время TCP-подключения к серверу, мс (-1 — не отвечает). */
    fun ping(host: String, port: Int, timeoutMs: Int): Int {
        return try {
            val addr = InetAddress.getByName(host)
            Socket().use { s ->
                val t0 = System.nanoTime()
                s.connect(InetSocketAddress(addr, port), timeoutMs)
                ((System.nanoTime() - t0) / 1_000_000).toInt().coerceAtLeast(1)
            }
        } catch (_: Exception) {
            -1
        }
    }

    /** Скачивает наборы правил (.srs) в папку ядра; возвращает теги, которые есть на диске. */
    fun ensureRuleSets(dir: File, list: JSONArray): JSONArray {
        val ok = JSONArray()
        for (i in 0 until list.length()) {
            val item = list.getJSONObject(i)
            val file = File(dir, item.getString("file"))
            val fresh = file.exists() && file.length() > 0 && System.currentTimeMillis() - file.lastModified() < 3L * 24 * 3600 * 1000
            if (!fresh) {
                val urls = item.optJSONArray("urls") ?: JSONArray()
                for (j in 0 until urls.length()) {
                    try {
                        val c = open(urls.getString(j), null, 20000)
                        try {
                            if (c.responseCode != 200) continue
                            file.parentFile?.mkdirs()
                            val tmp = File(file.path + ".tmp")
                            c.inputStream.use { input -> tmp.outputStream().use { input.copyTo(it) } }
                            if (tmp.length() > 0 && tmp.renameTo(file)) break
                        } finally {
                            c.disconnect()
                        }
                    } catch (_: Exception) {
                    }
                }
            }
            if (file.exists() && file.length() > 0) ok.put(item.getString("tag"))
        }
        return ok
    }

    /** Сетевые интерфейсы телефона для ядра (без самого VPN). */
    @Suppress("DEPRECATION")
    fun interfaces(cm: ConnectivityManager): String {
        val out = JSONArray()
        for (n in cm.allNetworks) {
            val lp = cm.getLinkProperties(n) ?: continue
            val nc = cm.getNetworkCapabilities(n) ?: continue
            if (nc.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) continue
            val name = lp.interfaceName ?: continue
            val ni = try { NetworkInterface.getByName(name) } catch (_: Exception) { null } ?: continue
            val addrs = JSONArray()
            for (la in lp.linkAddresses) {
                val host = la.address.hostAddress?.substringBefore('%') ?: continue
                addrs.put("$host/${la.prefixLength}")
            }
            val dns = JSONArray()
            for (d in lp.dnsServers) d.hostAddress?.substringBefore('%')?.let { dns.put(it) }
            val type = when {
                nc.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "wifi"
                nc.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "cellular"
                nc.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "ethernet"
                else -> "other"
            }
            out.put(
                JSONObject().put("name", name).put("index", ni.index).put("mtu", ni.mtu.takeIf { it > 0 } ?: 1500)
                    .put("addresses", addrs).put("type", type).put("dns", dns)
                    .put("metered", !nc.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED))
            )
        }
        return out.toString()
    }

    /** DNS-серверы текущей сети (для начального DNS ядра). */
    fun systemDns(cm: ConnectivityManager): JSONArray {
        val out = JSONArray()
        val n = cm.activeNetwork ?: return out
        val lp = cm.getLinkProperties(n) ?: return out
        for (d in lp.dnsServers) d.hostAddress?.substringBefore('%')?.let { out.put(it) }
        return out
    }
}
