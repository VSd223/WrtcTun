package com.wrtctun.client

import android.content.Context
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.net.HttpURLConnection
import java.net.Inet4Address
import java.net.InetAddress
import java.net.URL
import java.security.MessageDigest
import java.util.concurrent.Callable
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

object RuBlocklistManager {
    private const val URL_BASE =
        "https://raw.githubusercontent.com/UnRKN/ru-blocklist/refs/heads/main/ru-blocklist.txt"
    private const val URL_EXT =
        "https://raw.githubusercontent.com/UnRKN/ru-blocklist/refs/heads/main/ru-blocklist-ext.txt"

    private const val PREFS = "wrtctun_prefs"
    private const val KEY_LAST_CHECK = "ru_list_last_check_ms"
    private const val KEY_HASH = "ru_list_sha256"
    private const val KEY_CIDR_VER = "ru_list_cidr_ver"
    private const val CIDR_CACHE_VERSION = 2
    private const val AUTO_CHECK_INTERVAL_MS = 6L * 3600L * 1000L

    private const val FILE_DOMAINS = "ru_blocklist.txt"
    private const val FILE_CIDRS = "ru_blocklist_cidrs.txt"

    private val bgResolveStarted = AtomicBoolean(false)
    private val bgSyncStarted = AtomicBoolean(false)

    fun loadDomains(context: Context): List<String> {
        val local = File(context.filesDir, FILE_DOMAINS)
        val lines = if (local.exists() && local.length() > 0L) {
            runCatching { local.readLines() }.getOrDefault(emptyList())
        } else {
            runCatching {
                context.assets.open(FILE_DOMAINS).bufferedReader().readLines()
            }.getOrDefault(emptyList())
        }
        return lines
            .map { it.trim().lowercase() }
            .filter { it.isNotEmpty() && !it.startsWith("#") }
            .distinct()
    }

    fun getDomainCount(context: Context): Int = loadDomains(context).size

    fun loadCachedCidrs(context: Context): List<String> {
        val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (sp.getInt(KEY_CIDR_VER, 0) != CIDR_CACHE_VERSION) {
            return emptyList()
        }
        val f = File(context.filesDir, FILE_CIDRS)
        if (!f.exists() || f.length() == 0L) return emptyList()
        return runCatching {
            f.readLines()
                .map { it.trim() }
                .filter { it.isNotEmpty() }
                .distinct()
        }.getOrDefault(emptyList())
    }

    fun ensureCidrsCachedAsync(context: Context) {
        val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val verOk = sp.getInt(KEY_CIDR_VER, 0) == CIDR_CACHE_VERSION
        val f = File(context.filesDir, FILE_CIDRS)
        if (verOk && f.exists() && f.length() > 0L) return
        if (!bgResolveStarted.compareAndSet(false, true)) return
        val appCtx = context.applicationContext
        Thread {
            try {
                val domains = loadDomains(appCtx)
                if (domains.isNotEmpty()) {
                    resolveAndCacheCidrs(appCtx, domains, timeoutMs = 8000L)
                }
            } finally {
                bgResolveStarted.set(false)
            }
        }.start()
    }

    fun autoSyncInBackground(context: Context) {
        val appCtx = context.applicationContext
        val cfg = TunnelManager.loadConfig(appCtx)
        if (!cfg.excludeRuPack) return

        val sp = appCtx.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val lastCheck = sp.getLong(KEY_LAST_CHECK, 0L)
        val now = System.currentTimeMillis()
        val cidrsFile = File(appCtx.filesDir, FILE_CIDRS)
        if (now - lastCheck < AUTO_CHECK_INTERVAL_MS && cidrsFile.exists() && cidrsFile.length() > 0L) {
            return
        }
        if (!bgSyncStarted.compareAndSet(false, true)) return
        Thread {
            try {
                val res = syncIfChangedSync(appCtx, forceResolve = false)
                res.onSuccess { (changed, domCount, cidrCount) ->
                    if (changed) {
                        TunnelManager.addLog("[RU-LIST] Автообновление UnRKN: $domCount доменов ($cidrCount подсетей)")
                    }
                }
            } finally {
                bgSyncStarted.set(false)
            }
        }.start()
    }

    private fun isProtectedGlobalDomain(host: String): Boolean {
        val h = host.lowercase()
        return h == "googleapis.com" || h.endsWith(".googleapis.com") ||
            h == "google.com" || h.endsWith(".google.com") ||
            h == "gstatic.com" || h.endsWith(".gstatic.com") ||
            h == "youtube.com" || h.endsWith(".youtube.com") ||
            h == "googlevideo.com" || h.endsWith(".googlevideo.com") ||
            h == "ytimg.com" || h.endsWith(".ytimg.com") ||
            h == "ggpht.com" || h.endsWith(".ggpht.com") ||
            h == "cloudflare.com" || h.endsWith(".cloudflare.com") ||
            h == "akamaized.net" || h.endsWith(".akamaized.net") ||
            h == "fastly.net" || h.endsWith(".fastly.net") ||
            h == "amazonaws.com" || h.endsWith(".amazonaws.com")
    }

    private fun isProtectedGlobalIp(b: ByteArray): Boolean {
        val o0 = b[0].toInt() and 0xFF
        val o1 = b[1].toInt() and 0xFF
        val o2 = b[2].toInt() and 0xFF
        return when {
            // Google / YouTube anycast & cloud
            o0 == 142 && (o1 == 250 || o1 == 251) -> true
            o0 == 172 && o1 == 217 -> true
            o0 == 216 && o1 == 58 && o2 >= 192 -> true
            o0 == 74 && o1 == 125 -> true
            o0 == 173 && o1 == 194 -> true
            o0 == 209 && o1 == 85 && o2 >= 128 -> true
            o0 == 64 && o1 == 233 && o2 in 160..191 -> true
            o0 == 108 && o1 == 177 && o2 < 128 -> true
            o0 == 34 -> true
            o0 == 35 && o1 >= 184 -> true
            // Cloudflare
            o0 == 104 && o1 in 16..31 -> true
            o0 == 172 && o1 in 64..71 -> true
            o0 == 162 && (o1 == 158 || o1 == 159) -> true
            o0 == 188 && o1 == 114 && o2 in 96..111 -> true
            o0 == 198 && o1 == 41 && o2 >= 128 -> true
            o0 == 141 && o1 == 101 && o2 in 64..127 -> true
            else -> false
        }
    }

    fun resolveAndCacheCidrs(
        context: Context,
        domains: List<String>,
        timeoutMs: Long = 10000L,
    ): List<String> {
        val cidrs = LinkedHashSet<String>()
        val pool = Executors.newFixedThreadPool(24)
        try {
            val tasks = domains
                .filterNot { isProtectedGlobalDomain(it) }
                .map { host ->
                    Callable {
                        runCatching {
                            InetAddress.getAllByName(host)
                                .filterIsInstance<Inet4Address>()
                                .filterNot { isProtectedGlobalIp(it.address) }
                                .map { addr ->
                                    val b = addr.address
                                    "${b[0].toInt() and 0xFF}.${b[1].toInt() and 0xFF}.${b[2].toInt() and 0xFF}.${b[3].toInt() and 0xFF}/32"
                                }
                        }.getOrDefault(emptyList())
                    }
                }
            val futures = pool.invokeAll(tasks, timeoutMs, TimeUnit.MILLISECONDS)
            futures.forEach { f ->
                if (f.isDone && !f.isCancelled) {
                    runCatching { f.get() }.getOrNull()?.forEach { cidrs.add(it) }
                }
            }
        } catch (_: Exception) {
        } finally {
            pool.shutdownNow()
        }
        val sorted = cidrs.sorted()
        if (sorted.isNotEmpty()) {
            runCatching {
                File(context.filesDir, FILE_CIDRS).writeText(sorted.joinToString("\n"))
                context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
                    .edit()
                    .putInt(KEY_CIDR_VER, CIDR_CACHE_VERSION)
                    .apply()
            }
        }
        return sorted
    }

    private fun sha256Hex(text: String): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(text.toByteArray(Charsets.UTF_8))
        return digest.joinToString("") { "%02x".format(it) }
    }

    private fun syncIfChangedSync(context: Context, forceResolve: Boolean): Result<Triple<Boolean, Int, Int>> =
        runCatching {
            val set = LinkedHashSet<String>()
            for (u in listOf(URL_BASE, URL_EXT)) {
                val conn = (URL(u).openConnection() as HttpURLConnection).apply {
                    connectTimeout = 10_000
                    readTimeout = 15_000
                    requestMethod = "GET"
                }
                try {
                    val code = conn.responseCode
                    if (code !in 200..299) {
                        error("HTTP $code при загрузке $u")
                    }
                    conn.inputStream.bufferedReader().forEachLine { line ->
                        val clean = line.trim().lowercase()
                        if (clean.isNotEmpty() && !clean.startsWith("#")) {
                            set.add(clean)
                        }
                    }
                } finally {
                    conn.disconnect()
                }
            }
            if (set.isEmpty()) {
                error("Получен пустой список доменов")
            }
            val merged = set.sorted()
            val content = merged.joinToString("\n")
            val newHash = sha256Hex(content)

            val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            val oldHash = sp.getString(KEY_HASH, "") ?: ""
            val cidrsFile = File(context.filesDir, FILE_CIDRS)
            val changed = newHash != oldHash || !File(context.filesDir, FILE_DOMAINS).exists()

            sp.edit().putLong(KEY_LAST_CHECK, System.currentTimeMillis()).apply()

            if (changed || forceResolve || !cidrsFile.exists() || cidrsFile.length() == 0L) {
                File(context.filesDir, FILE_DOMAINS).writeText(content)
                val cidrs = resolveAndCacheCidrs(context.applicationContext, merged, timeoutMs = 12_000L)
                sp.edit().putString(KEY_HASH, newHash).apply()
                Triple(changed, merged.size, cidrs.size)
            } else {
                Triple(false, merged.size, loadCachedCidrs(context).size)
            }
        }

    suspend fun updateFromGitHub(context: Context): Result<Pair<Int, Int>> =
        withContext(Dispatchers.IO) {
            syncIfChangedSync(context.applicationContext, forceResolve = true)
                .map { (_, domCount, cidrCount) -> domCount to cidrCount }
        }
}
