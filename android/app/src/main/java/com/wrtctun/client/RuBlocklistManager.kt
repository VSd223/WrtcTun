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
    const val URL_BASE =
        "https://raw.githubusercontent.com/UnRKN/ru-blocklist/refs/heads/main/ru-blocklist.txt"
    const val URL_EXT =
        "https://raw.githubusercontent.com/UnRKN/ru-blocklist/refs/heads/main/ru-blocklist-ext.txt"

    const val SOURCE_UNRKN_FULL = "unrkn_full"
    const val SOURCE_UNRKN_BASE = "unrkn_base"
    const val SOURCE_CUSTOM = "custom"

    private const val PREFS = "wrtctun_prefs"
    private const val KEY_LAST_CHECK = "ru_list_last_check_ms"
    private const val KEY_HASH = "ru_list_sha256"
    private const val KEY_CIDR_VER = "ru_list_cidr_ver"
    private const val KEY_SOURCE_MODE = "ru_list_source_mode"
    private const val KEY_CUSTOM_URLS = "ru_list_custom_urls"
    private const val CIDR_CACHE_VERSION = 2
    private const val AUTO_CHECK_INTERVAL_MS = 6L * 3600L * 1000L

    private const val FILE_DOMAINS = "ru_blocklist.txt"
    private const val FILE_CIDRS = "ru_blocklist_cidrs.txt"

    private val bgResolveStarted = AtomicBoolean(false)
    private val bgSyncStarted = AtomicBoolean(false)

    fun getSourceMode(context: Context): String =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getString(KEY_SOURCE_MODE, SOURCE_UNRKN_FULL) ?: SOURCE_UNRKN_FULL

    fun setSourceMode(context: Context, mode: String) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit().putString(KEY_SOURCE_MODE, mode).commit()
    }

    fun getCustomUrls(context: Context): String =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getString(KEY_CUSTOM_URLS, "") ?: ""

    fun setCustomUrls(context: Context, urls: String) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit().putString(KEY_CUSTOM_URLS, urls.trim()).commit()
    }

    fun getActiveUrls(context: Context): List<String> = when (getSourceMode(context)) {
        SOURCE_UNRKN_BASE -> listOf(URL_BASE)
        SOURCE_CUSTOM -> getCustomUrls(context)
            .split('\n', ',', ';', ' ')
            .map { it.trim() }
            .filter { it.startsWith("http://") || it.startsWith("https://") }
            .distinct()
            .ifEmpty { listOf(URL_BASE) }
        else -> listOf(URL_BASE, URL_EXT)
    }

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
        val domainsFile = File(appCtx.filesDir, FILE_DOMAINS)
        val cidrsFile = File(appCtx.filesDir, FILE_CIDRS)
        if (now - lastCheck < AUTO_CHECK_INTERVAL_MS && domainsFile.exists() && domainsFile.length() > 0L && cidrsFile.exists() && cidrsFile.length() > 0L) {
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

    private fun parseDomainLine(raw: String): String {
        var clean = raw.trim().lowercase()
        if (clean.isEmpty() || clean.startsWith("#") || clean.startsWith("!") || clean.startsWith("//")) return ""
        clean = clean.removePrefix("domain:").removePrefix("full:").removePrefix("regexp:").trim()
        if (clean.contains(" ")) clean = clean.substringBefore(" ").trim()
        if (clean.startsWith("*.")) clean = clean.removePrefix("*.")
        return clean
    }

    private fun syncIfChangedSync(context: Context, forceResolve: Boolean): Result<Triple<Boolean, Int, Int>> =
        runCatching {
            val set = LinkedHashSet<String>()
            for (u in getActiveUrls(context)) {
                val conn = (URL(u).openConnection() as HttpURLConnection).apply {
                    connectTimeout = 8_000
                    readTimeout = 12_000
                    requestMethod = "GET"
                }
                try {
                    val code = conn.responseCode
                    if (code !in 200..299) {
                        error("HTTP $code при загрузке $u")
                    }
                    conn.inputStream.bufferedReader().forEachLine { line ->
                        val clean = parseDomainLine(line)
                        if (clean.isNotEmpty()) {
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
                sp.edit().putString(KEY_HASH, newHash).apply()
                val cidrs = resolveAndCacheCidrs(context.applicationContext, merged, timeoutMs = 4_500L)
                Triple(changed, merged.size, cidrs.size)
            } else {
                Triple(false, merged.size, loadCachedCidrs(context).size)
            }
        }

    suspend fun fetchDomainsFromUrl(rawUrl: String): Result<List<String>> =
        withContext(Dispatchers.IO) {
            runCatching {
                val u = rawUrl.trim()
                require(u.startsWith("http://") || u.startsWith("https://")) { "Укажите http:// или https:// ссылку" }
                val conn = (URL(u).openConnection() as HttpURLConnection).apply {
                    connectTimeout = 8_000
                    readTimeout = 12_000
                    requestMethod = "GET"
                }
                val list = LinkedHashSet<String>()
                try {
                    val code = conn.responseCode
                    if (code !in 200..299) error("HTTP $code")
                    conn.inputStream.bufferedReader().forEachLine { line ->
                        val clean = parseDomainLine(line)
                        if (clean.isNotEmpty()) list.add(clean)
                    }
                } finally {
                    conn.disconnect()
                }
                list.toList()
            }
        }

    suspend fun updateFromGitHub(context: Context): Result<Pair<Int, Int>> =
        withContext(Dispatchers.IO) {
            syncIfChangedSync(context.applicationContext, forceResolve = true)
                .map { (_, domCount, cidrCount) -> domCount to cidrCount }
        }
}
