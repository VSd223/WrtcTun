package com.wrtctun.client

import android.content.Context
import android.content.Intent
import android.provider.Settings
import android.util.Base64
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Log
import kotlinx.coroutines.withContext
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.io.BufferedReader
import java.io.File
import java.io.InputStreamReader

private const val LEGACY_RU_EXCLUDED_DOMAINS =
    "*.ru, *.рф, *.su, *.vk.com, *.vk.ru, *.vkusercdn.ru, *.userapi.com, *.yandex.ru, *.ya.ru, *.yandex.net, " +
        "*.mail.ru, *.ok.ru, *.mycdn.me, *.gosuslugi.ru, *.sberbank.ru, *.tbank.ru, *.tinkoff.ru, *.alfabank.ru, " +
        "*.vtb.ru, *.ozon.ru, *.wildberries.ru, *.wb.ru, *.avito.ru, *.kinopoisk.ru, *.dzen.ru, *.rutube.ru, " +
        "*.2gis.ru, *.mos.ru, *.nalog.gov.ru, *.pochta.ru, *.rzd.ru, *.ktalk.ru, *.dion.vc"

const val DEFAULT_RU_EXCLUDED_DOMAINS = ""

enum class TunnelStatus {
    DISCONNECTED, CONNECTING, CONNECTED, ERROR
}

data class TunnelConfig(
    val roomUrl: String = "wrtc://n4h2vol5.ktalk.ru/brx1aoj3inyn",
    val password: String = "",
    val wrtcMode: String = "media_video", // media_video | ws | auto | turn_direct | tcp_direct
    val profile: String = "direct",       // direct | warp
    val bweMode: String = "off",          // twcc | rtcp_only | off
    val workers: Int = 1,                 // 1..12 parallel workers
    val useTurn: Boolean = false,         // TURN relay fallback/mode
    val turnProto: String = "auto",       // auto | udp | tcp | both (for turn_direct)
    val serverUdp: String = "",           // ip:port for turn_direct / tcp_direct
    val insecureTls: Boolean = true,      // automatic TLS cert bypass
    val excludeRuPack: Boolean = true,    // bypass RU sites & apps
    val excludedDomains: String = DEFAULT_RU_EXCLUDED_DOMAINS,
    val excludedApps: String = "",
    val appsWhitelistMode: Boolean = false,
    val customDns: String = "77.88.8.8,77.88.8.1",
    val secureDns: Boolean = false,
    val secureDnsUrl: String = "https://dns.google/dns-query",
    val mimicMode: String = "video_audio",
    val activeRoom: String = "",
    val turnBalance: Boolean = true,
    val showTestFeatures: Boolean = false,
    val adBlockEnabled: Boolean = false,
    val autoNewRoomOnStart: Boolean = false,
    val devicePass: String = "",
)

data class ServerDeployConfig(
    val sshHost: String = "",
    val sshPort: String = "22",
    val sshUser: String = "root",
    val sshPass: String = "",
    val sshKey: String = "",
    val roomUrl: String = "wrtc://n4h2vol5.ktalk.ru/brx1aoj3inyn",
    val tunnelPassword: String = "",
    val profile: String = "direct",
    val serverMode: String = "all", // all | turn_direct | sfu
    val deployPanel: Boolean = true,
    val panelUser: String = "",
    val panelPass: String = "",
    val panelUrl: String = "",
    val panelInstalled: Boolean = false,
    val panelDomain: String = "",
    val panelPort: String = "",
)

data class SavedServerEntry(
    val id: String,
    val name: String,
    val config: ServerDeployConfig,
)

data class SavedProfileEntry(
    val id: String,
    val name: String,
    val config: TunnelConfig,
)

data class WorkerStatUi(
    val id: Int,
    val active: Boolean,
    val txBytes: Long,
    val rxBytes: Long,
)

data class DiscoveredDomain(
    val domain: String,
    val roomUrl: String,
    val ms: Long,
)

data class TunnelUiState(
    val status: TunnelStatus = TunnelStatus.DISCONNECTED,
    val statusText: String = "Отключено",
    val tunIp: String = "",
    val mtu: Int = 0,
    val txBytes: Long = 0,
    val rxBytes: Long = 0,
    val txSpeedBps: Long = 0,
    val rxSpeedBps: Long = 0,
    val txPackets: Long = 0,
    val rxPackets: Long = 0,
    val activeWorkers: Int = 0,
    val totalWorkers: Int = 0,
    val workerStats: List<WorkerStatUi> = emptyList(),
    val videoWarmedUp: Boolean = false,
    val fallbackActive: Boolean = false,
    val checkResult: String = "",
    val protocolCheckRunning: Boolean = false,
    val protocolCheckResult: String = "",
    val currentStep: Int = 0,
    val stepLabel: String = "",
    val logs: List<String> = emptyList(),
    val deployRunning: Boolean = false,
    val deployStatus: String = "",
    val deployLogs: List<String> = emptyList(),
    val discoverRunning: Boolean = false,
    val discoverStatus: String = "",
    val discoverChecked: Int = 0,
    val discoverTotal: Int = 0,
    val discoveredDomains: List<DiscoveredDomain> = emptyList(),
    val autoGenRunning: Boolean = false,
    val generatedRooms: List<String> = emptyList(),
    val genLogs: List<String> = emptyList(),
    val profilesVersion: Long = 0L,
    val serverConfigVersion: Long = 0L,
    val reconnectCooldownSec: Int = 0,
    val pingRunning: Boolean = false,
    val activePingId: String? = null,
    val pingResults: Map<String, Long> = emptyMap(),
)

object TunnelManager {
    private const val PREFS = "wrtctun_prefs"
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _state = MutableStateFlow(TunnelUiState())
    val state: StateFlow<TunnelUiState> = _state.asStateFlow()

    @Volatile
    private var process: Process? = null

    @Volatile
    private var sessionGen: Long = 0

    @Volatile
    private var lastStopTimeMs: Long = 0L
    private var cooldownJob: kotlinx.coroutines.Job? = null

    @Volatile
    private var pingProcess: Process? = null

    @Volatile
    private var pingCancelled: Boolean = false

    private var pingJob: kotlinx.coroutines.Job? = null

    fun loadConfig(context: Context): TunnelConfig {
        val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val rawMode = sp.getString("wrtcMode", "media_video") ?: "media_video"
        val migratedMode = rawMode
        return TunnelConfig(
            roomUrl = sp.getString("roomUrl", "wrtc://example.ktalk.ru/my-room") ?: "",
            password = sp.getString("password", "") ?: "",
            wrtcMode = migratedMode,
            profile = "direct",
            bweMode = sp.getString("bweMode", "off") ?: "off",
            workers = sp.getInt("workers", 1).coerceIn(1, 36),
            useTurn = sp.getBoolean("useTurn", false),
            turnProto = sp.getString("turnProto", "auto") ?: "auto",
            serverUdp = sp.getString("serverUdp", "") ?: "",
            insecureTls = true,
            devicePass = sp.getString("devicePass", "") ?: "",
            excludeRuPack = sp.getBoolean("excludeRuPack", true),
            excludedDomains = (sp.getString("excludedDomains", "") ?: "").let {
                if (it == LEGACY_RU_EXCLUDED_DOMAINS) "" else it
            },
            excludedApps = sp.getString("excludedApps", "") ?: "",
            appsWhitelistMode = sp.getBoolean("appsWhitelistMode", false),
            customDns = sp.getString("customDns", "77.88.8.8,77.88.8.1") ?: "77.88.8.8,77.88.8.1",
            secureDns = sp.getBoolean("secureDns", false),
            secureDnsUrl = sp.getString("secureDnsUrl", "https://dns.google/dns-query") ?: "https://dns.google/dns-query",
            mimicMode = sp.getString("mimicMode", "video_audio") ?: "video_audio",
            activeRoom = "",
            turnBalance = sp.getBoolean("turnBalance", true),
            showTestFeatures = sp.getBoolean("showTestFeatures", false),
            adBlockEnabled = sp.getBoolean("adBlockEnabled", false),
            autoNewRoomOnStart = sp.getBoolean("autoNewRoomOnStart", false),
        )
    }

    fun saveConfig(context: Context, cfg: TunnelConfig) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putString("roomUrl", cfg.roomUrl)
            .putString("password", cfg.password)
            .putString("wrtcMode", cfg.wrtcMode)
            .putString("profile", cfg.profile)
            .putString("bweMode", cfg.bweMode)
            .putInt("workers", cfg.workers.coerceIn(1, 36))
            .putBoolean("useTurn", cfg.useTurn)
            .putString("turnProto", cfg.turnProto)
            .putString("serverUdp", cfg.serverUdp)
            .putBoolean("insecureTls", cfg.insecureTls)
            .putString("devicePass", cfg.devicePass)
            .putBoolean("excludeRuPack", cfg.excludeRuPack)
            .putString("excludedDomains", cfg.excludedDomains)
            .putString("excludedApps", cfg.excludedApps)
            .putBoolean("appsWhitelistMode", cfg.appsWhitelistMode)
            .putString("customDns", cfg.customDns)
            .putBoolean("secureDns", cfg.secureDns)
            .putString("secureDnsUrl", cfg.secureDnsUrl)
            .putString("mimicMode", cfg.mimicMode)
            .putString("activeRoom", cfg.activeRoom)
            .putBoolean("turnBalance", cfg.turnBalance)
            .putBoolean("showTestFeatures", cfg.showTestFeatures)
            .putBoolean("adBlockEnabled", cfg.adBlockEnabled)
            .apply()
    }

    fun loadServerConfig(context: Context): ServerDeployConfig {
        val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val rawSrvMode = sp.getString("srv_mode", "all") ?: "all"
        val migratedSrvMode = if (rawSrvMode == "turn_direct" || rawSrvMode == "olcrtc") "all" else rawSrvMode
        return ServerDeployConfig(
            sshHost = sp.getString("srv_host", "") ?: "",
            sshPort = sp.getString("srv_port", "22") ?: "22",
            sshUser = sp.getString("srv_user", "root") ?: "root",
            sshPass = sp.getString("srv_pass", "") ?: "",
            sshKey = sp.getString("srv_key", "") ?: "",
            roomUrl = sp.getString("srv_room", "wrtc://example.ktalk.ru/my-room") ?: "",
            tunnelPassword = sp.getString("srv_tun_pass", "") ?: "",
            profile = sp.getString("srv_profile", "direct") ?: "direct",
            serverMode = migratedSrvMode,
            deployPanel = sp.getBoolean("srv_panel", true),
            panelUser = sp.getString("srv_panel_user", "") ?: "",
            panelPass = sp.getString("srv_panel_pass", "") ?: "",
            panelUrl = sp.getString("srv_panel_url", "") ?: "",
            panelInstalled = sp.getBoolean("srv_panel_installed", false),
            panelDomain = sp.getString("srv_panel_domain", "") ?: "",
            panelPort = sp.getString("srv_panel_port", "") ?: "",
        )
    }

    fun saveServerConfig(context: Context, cfg: ServerDeployConfig) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putString("srv_host", cfg.sshHost)
            .putString("srv_port", cfg.sshPort)
            .putString("srv_user", cfg.sshUser)
            .putString("srv_pass", cfg.sshPass)
            .putString("srv_key", cfg.sshKey)
            .putString("srv_room", cfg.roomUrl)
            .putString("srv_tun_pass", cfg.tunnelPassword)
            .putString("srv_profile", cfg.profile)
            .putString("srv_mode", cfg.serverMode)
            .putBoolean("srv_panel", cfg.deployPanel)
            .putString("srv_panel_user", cfg.panelUser)
            .putString("srv_panel_pass", cfg.panelPass)
            .putString("srv_panel_url", cfg.panelUrl)
            .putBoolean("srv_panel_installed", cfg.panelInstalled)
            .putString("srv_panel_domain", cfg.panelDomain)
            .putString("srv_panel_port", cfg.panelPort)
            .apply()
    }

    private fun getOrCreateServerKey(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val existing = ks.getKey("WrtcTunServerKey", null) as? SecretKey
        if (existing != null) return existing
        val kg = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        kg.init(
            KeyGenParameterSpec.Builder(
                "WrtcTunServerKey",
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return kg.generateKey()
    }

    private fun encryptServerStore(plain: String): String {
        return runCatching {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, getOrCreateServerKey())
            val iv = cipher.iv
            val ct = cipher.doFinal(plain.toByteArray(Charsets.UTF_8))
            val combined = ByteArray(1 + iv.size + ct.size)
            combined[0] = iv.size.toByte()
            System.arraycopy(iv, 0, combined, 1, iv.size)
            System.arraycopy(ct, 0, combined, 1 + iv.size, ct.size)
            "enc1:" + Base64.encodeToString(combined, Base64.NO_WRAP)
        }.getOrElse { plain }
    }

    private fun decryptServerStore(raw: String): String {
        if (!raw.startsWith("enc1:")) return raw
        return runCatching {
            val combined = Base64.decode(raw.removePrefix("enc1:"), Base64.NO_WRAP)
            val ivLen = combined[0].toInt() and 0xFF
            val iv = combined.copyOfRange(1, 1 + ivLen)
            val ct = combined.copyOfRange(1 + ivLen, combined.size)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, getOrCreateServerKey(), GCMParameterSpec(128, iv))
            String(cipher.doFinal(ct), Charsets.UTF_8)
        }.getOrDefault("")
    }


    fun hasServerPasscode(context: Context): Boolean {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().remove("srv_lock_hash").apply()
        return false
    }

    private fun hashPasscode(pass: String): String {
        val md = java.security.MessageDigest.getInstance("SHA-256")
        val digest = md.digest(("WrtcTunLock:" + pass).toByteArray(Charsets.UTF_8))
        return Base64.encodeToString(digest, Base64.NO_WRAP)
    }

    fun verifyServerPasscode(context: Context, pass: String): Boolean {
        val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val stored = sp.getString("srv_lock_hash", "") ?: ""
        if (stored.isBlank()) return true
        return stored == hashPasscode(pass)
    }

    fun setServerPasscode(context: Context, newPass: String) {
        val sp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (newPass.isBlank()) {
            sp.edit().remove("srv_lock_hash").apply()
        } else {
            sp.edit().putString("srv_lock_hash", hashPasscode(newPass)).apply()
        }
    }

    fun loadSavedServers(context: Context): List<SavedServerEntry> {
        val rawStored = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getString("saved_servers_json", "") ?: ""
        val raw = decryptServerStore(rawStored)
        if (raw.isBlank()) return emptyList()
        return runCatching {
            val arr = org.json.JSONArray(raw)
            (0 until arr.length()).mapNotNull { i ->
                val o = arr.optJSONObject(i) ?: return@mapNotNull null
                SavedServerEntry(
                    id = o.optString("id").ifBlank { "${o.optString("host")}_$i" },
                    name = o.optString("name").ifBlank { o.optString("host") },
                    config = ServerDeployConfig(
                        sshHost = o.optString("host", ""),
                        sshPort = o.optString("port", "22"),
                        sshUser = o.optString("user", "root"),
                        sshPass = o.optString("pass", ""),
                        sshKey = o.optString("key", ""),
                        roomUrl = o.optString("room", ""),
                        tunnelPassword = o.optString("tpass", ""),
                        profile = o.optString("profile", "direct"),
                        serverMode = o.optString("smode", "all"),
                        deployPanel = o.optBoolean("panel", true),
                        panelUser = o.optString("puser", ""),
                        panelPass = o.optString("ppass", ""),
                        panelUrl = o.optString("purl", ""),
                        panelInstalled = o.optBoolean("pinstalled", false),
                    ),
                )
            }
        }.getOrDefault(emptyList())
    }

    fun saveSavedServers(context: Context, list: List<SavedServerEntry>) {
        val arr = org.json.JSONArray()
        list.forEach { entry ->
            arr.put(JSONObject().apply {
                put("id", entry.id)
                put("name", entry.name)
                put("host", entry.config.sshHost)
                put("port", entry.config.sshPort)
                put("user", entry.config.sshUser)
                put("pass", entry.config.sshPass)
                put("key", entry.config.sshKey)
                put("room", entry.config.roomUrl)
                put("tpass", entry.config.tunnelPassword)
                put("profile", entry.config.profile)
                put("smode", entry.config.serverMode)
                put("panel", entry.config.deployPanel)
                put("puser", entry.config.panelUser)
                put("ppass", entry.config.panelPass)
                put("purl", entry.config.panelUrl)
                put("pinstalled", entry.config.panelInstalled)
            })
        }
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putString("saved_servers_json", encryptServerStore(arr.toString()))
            .apply()
    }

    data class PanelServerStats(
        val ok: Boolean = false,
        val error: String = "",
        val mode: String = "",
        val dionPort: String = "51821",
        val jitsiPort: String = "51823",
        val uptimeSec: Long = 0,
        val cpuPct: Double = 0.0,
        val ramUsedMb: Double = 0.0,
        val ramTotalMb: Double = 0.0,
        val ramPct: Double = 0.0,
        val stabilityPct: Double = 100.0,
        val usersOnline: Int = 0,
        val workersActive: Int = 0,
        val uplinkBytes: Long = 0,
        val downlinkBytes: Long = 0,
        val vpnPaused: Boolean = false,
        val tlsEnabled: Boolean = false,
        val panelDomain: String = "",
        val serverVersion: String = "",
        val autoUpdate: Boolean = false,
        val latencyMs: Long = 0,
        val logs: List<String> = emptyList(),
    )

    data class PanelDeviceItem(
        val id: String,
        val name: String,
        val mode: String,
        val workers: Int,
        val usedBytes: Long,
        val limitGb: Double,
        val maxDevices: Int,
        val subHash: String,
        val status: String,
        val enabled: Boolean,
        val pass: String = "",
        val expiresAt: Long = 0,
        val resetPeriod: String = "never",
        val roomUrl: String = "",
        val logs: List<String> = emptyList(),
    )

    private fun panelRequest(panelUrl: String, panelPass: String, path: String, method: String = "GET", body: String? = null): JSONObject {
        val rawBase = panelUrl.trim().trimEnd('/')
        val base = if (rawBase.startsWith("http://", ignoreCase = true) || rawBase.startsWith("https://", ignoreCase = true)) {
            rawBase
        } else {
            "http://$rawBase"
        }
        val sep = if (path.contains("?")) "&" else "?"
        val tok = URLEncoder.encode(panelPass, "UTF-8")
        val fullUrl = "$base/$path${sep}token=$tok"
        val conn = URL(fullUrl).openConnection() as HttpURLConnection
        conn.connectTimeout = 7000
        conn.readTimeout = 9000
        conn.requestMethod = method
        if (body != null) {
            conn.doOutput = true
            conn.setRequestProperty("Content-Type", "application/json; charset=utf-8")
            conn.outputStream.use { it.write(body.toByteArray(Charsets.UTF_8)) }
        }
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else (conn.errorStream ?: conn.inputStream)
        val txt = stream.bufferedReader().use { it.readText() }
        if (code == 401) throw IllegalStateException("Неверный пароль панели (401)")
        if (code !in 200..299) throw IllegalStateException("HTTP $code")
        return JSONObject(txt)
    }

    suspend fun fetchPanelStats(panelUrl: String, panelPass: String): PanelServerStats = withContext(Dispatchers.IO) {
        runCatching {
            val t0 = System.currentTimeMillis()
            val j = panelRequest(panelUrl, panelPass, "api/stats")
            val lat = (System.currentTimeMillis() - t0).coerceAtLeast(1L)
            val du = j.optJSONObject("direct_udp") ?: JSONObject()
            val lArr = j.optJSONArray("logs")
            val lList = if (lArr != null) (0 until lArr.length()).map { lArr.optString(it) } else emptyList()
            PanelServerStats(
                ok = true,
                mode = j.optString("mode", "all"),
                dionPort = j.optString("dion_port", "51821"),
                jitsiPort = j.optString("jitsi_port", "51823"),
                uptimeSec = j.optLong("uptime_sec", 0L),
                cpuPct = j.optDouble("cpu_pct", 0.0),
                ramUsedMb = j.optDouble("sys_ram_used_mb", 0.0),
                ramTotalMb = j.optDouble("sys_ram_total_mb", 0.0),
                ramPct = j.optDouble("sys_ram_pct", 0.0),
                stabilityPct = j.optDouble("stability_pct", 100.0),
                usersOnline = j.optInt("users_online", 0),
                workersActive = j.optInt("workers_active", 0),
                uplinkBytes = du.optLong("uplink_bytes", 0L),
                downlinkBytes = du.optLong("downlink_bytes", 0L),
                vpnPaused = j.optBoolean("vpn_paused", false),
                tlsEnabled = j.optBoolean("tls_enabled", false),
                panelDomain = j.optString("panel_domain", ""),
                serverVersion = j.optString("server_version", ""),
                autoUpdate = j.optBoolean("auto_update", false),
                latencyMs = lat,
                logs = lList,
            )
        }.getOrElse { PanelServerStats(ok = false, error = it.message ?: "Ошибка подключения") }
    }

    suspend fun fetchPanelClients(panelUrl: String, panelPass: String): Result<List<PanelDeviceItem>> = withContext(Dispatchers.IO) {
        runCatching {
            val j = panelRequest(panelUrl, panelPass, "api/clients")
            val arr = j.optJSONArray("clients") ?: org.json.JSONArray()
            (0 until arr.length()).mapNotNull { i ->
                val o = arr.optJSONObject(i) ?: return@mapNotNull null
                val lArr = o.optJSONArray("logs")
                val lList = if (lArr != null) (0 until lArr.length()).map { lArr.optString(it) } else emptyList()
                PanelDeviceItem(
                    id = o.optString("id"),
                    name = o.optString("name"),
                    mode = o.optString("mode"),
                    workers = o.optInt("workers", 4),
                    usedBytes = o.optLong("used_bytes", 0L),
                    limitGb = o.optDouble("limit_gb", 0.0),
                    maxDevices = o.optInt("max_devices", 0),
                    subHash = o.optString("sub_hash", ""),
                    status = o.optString("status", "active"),
                    enabled = o.optBoolean("enabled", true),
                    pass = o.optString("pass", ""),
                    expiresAt = o.optLong("expires_at", 0L),
                    resetPeriod = o.optString("reset_period", "never"),
                    roomUrl = o.optString("room_url", ""),
                    logs = lList,
                )
            }
        }
    }

    suspend fun createPanelClient(
        panelUrl: String,
        panelPass: String,
        name: String,
        mode: String,
        workers: Int,
        limitGb: Double,
        expiryDays: Int,
        maxDevices: Int,
        resetPeriod: String,
        roomUrl: String = "",
    ): Result<Pair<String, String>> = withContext(Dispatchers.IO) {
        runCatching {
            val payload = JSONObject().apply {
                put("action", "create")
                put("name", name)
                put("mode", mode)
                put("workers", workers)
                put("limit_gb", limitGb)
                put("expiry_days", expiryDays)
                put("max_devices", maxDevices)
                put("reset_period", resetPeriod)
                if (roomUrl.isNotBlank()) put("room_url", roomUrl)
            }
            val cr = panelRequest(panelUrl, panelPass, "api/clients", "POST", payload.toString())
            if (!cr.optBoolean("ok", false)) throw IllegalStateException(cr.optString("error", "Ошибка создания"))
            val id = cr.optJSONObject("client")?.optString("id") ?: ""
            val cfgReq = JSONObject().apply {
                put("action", "config")
                put("id", id)
            }
            val cfgResp = panelRequest(panelUrl, panelPass, "api/clients", "POST", cfgReq.toString())
            Pair(cfgResp.optString("sub_url", ""), cfgResp.optString("config", ""))
        }
    }


    suspend fun editPanelClient(
        panelUrl: String,
        panelPass: String,
        id: String,
        name: String,
        mode: String,
        workers: Int,
        limitGb: Double,
        expiresAt: Long,
        maxDevices: Int,
        resetPeriod: String,
        roomUrl: String = "",
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val payload = JSONObject().apply {
                put("action", "edit")
                put("id", id)
                put("name", name)
                put("mode", mode)
                put("workers", workers)
                put("limit_gb", limitGb)
                put("expires_at", expiresAt)
                put("max_devices", maxDevices)
                put("reset_period", resetPeriod)
                put("room_url", roomUrl)
            }
            val r = panelRequest(panelUrl, panelPass, "api/clients", "POST", payload.toString())
            if (!r.optBoolean("ok", false)) throw IllegalStateException(r.optString("error", "Ошибка сохранения"))
            Unit
        }
    }

    suspend fun genPanelCalls(panelUrl: String, panelPass: String, provider: String, count: Int): Result<List<String>> = withContext(Dispatchers.IO) {
        runCatching {
            val payload = JSONObject().apply {
                put("provider", provider)
                put("count", count)
            }
            val r = panelRequest(panelUrl, panelPass, "api/gen_calls", "POST", payload.toString())
            if (!r.optBoolean("ok", false)) throw IllegalStateException(r.optString("error", "Ошибка генерации"))
            val arr = r.optJSONArray("rooms") ?: org.json.JSONArray()
            (0 until arr.length()).map { arr.optString(it) }
        }
    }

    suspend fun togglePanelVpn(panelUrl: String, panelPass: String, paused: Boolean): Result<Boolean> = withContext(Dispatchers.IO) {
        runCatching {
            val payload = JSONObject().apply { put("paused", paused) }
            val r = panelRequest(panelUrl, panelPass, "api/vpn_control", "POST", payload.toString())
            if (!r.optBoolean("ok", false)) throw IllegalStateException(r.optString("error", "Ошибка"))
            r.optBoolean("vpn_paused", paused)
        }
    }

    suspend fun panelClientAction(panelUrl: String, panelPass: String, action: String, id: String): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val payload = JSONObject().apply {
                put("action", action)
                put("id", id)
            }
            val r = panelRequest(panelUrl, panelPass, "api/clients", "POST", payload.toString())
            if (!r.optBoolean("ok", false)) throw IllegalStateException(r.optString("error", "Ошибка"))
            Unit
        }
    }



    data class ServerUpdateInfo(
        val currentVersion: String,
        val latestVersion: String,
        val hasUpdate: Boolean,
        val autoUpdate: Boolean,
    )

    suspend fun checkPanelServerUpdate(panelUrl: String, panelPass: String): Result<ServerUpdateInfo> = withContext(Dispatchers.IO) {
        runCatching {
            val r = panelRequest(panelUrl, panelPass, "api/server_update", "GET", null)
            ServerUpdateInfo(
                currentVersion = r.optString("current_version", "1.1.7"),
                latestVersion = r.optString("latest_version", ""),
                hasUpdate = r.optBoolean("has_update", false),
                autoUpdate = r.optBoolean("auto_update", false),
            )
        }
    }

    suspend fun triggerPanelServerUpdate(panelUrl: String, panelPass: String): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val r = panelRequest(panelUrl, panelPass, "api/server_update", "POST", """{"action":"update"}""")
            if (!r.optBoolean("ok", false)) throw IllegalStateException(r.optString("error", "Ошибка обновления"))
            r.optString("version", "")
        }
    }

    suspend fun setPanelAutoUpdate(panelUrl: String, panelPass: String, enabled: Boolean): Result<Boolean> = withContext(Dispatchers.IO) {
        runCatching {
            val payload = JSONObject().apply {
                put("action", "set_auto")
                put("auto_update", enabled)
            }
            val r = panelRequest(panelUrl, panelPass, "api/server_update", "POST", payload.toString())
            if (!r.optBoolean("ok", false)) throw IllegalStateException(r.optString("error", "Ошибка"))
            r.optBoolean("auto_update", enabled)
        }
    }

    fun serverUpdateBinary(context: Context, srvCfg: ServerDeployConfig) {
        serverAction(context, srvCfg, "update")
    }

    suspend fun fetchPanelClientConfig(panelUrl: String, panelPass: String, id: String): Result<Pair<String, String>> = withContext(Dispatchers.IO) {
        runCatching {
            val cfgReq = JSONObject().apply {
                put("action", "config")
                put("id", id)
            }
            val cfgResp = panelRequest(panelUrl, panelPass, "api/clients", "POST", cfgReq.toString())
            if (!cfgResp.optBoolean("ok", false)) throw IllegalStateException(cfgResp.optString("error", "Ошибка"))
            Pair(cfgResp.optString("sub_url", ""), cfgResp.optString("config", ""))
        }
    }

    suspend fun fetchPanelClientUri(panelUrl: String, panelPass: String, id: String): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val cfgReq = JSONObject().apply {
                put("action", "config")
                put("id", id)
            }
            val cfgResp = panelRequest(panelUrl, panelPass, "api/clients", "POST", cfgReq.toString())
            if (!cfgResp.optBoolean("ok", false)) throw IllegalStateException(cfgResp.optString("error", "Ошибка"))
            val uri = cfgResp.optString("uri", "")
            if (uri.isNotBlank()) uri else {
                val raw = cfgResp.optString("config", "")
                val b64 = android.util.Base64.encodeToString(raw.toByteArray(Charsets.UTF_8), android.util.Base64.URL_SAFE or android.util.Base64.NO_WRAP or android.util.Base64.NO_PADDING)
                "wrtctun://$b64"
            }
        }
    }

    suspend fun issuePanelTls(panelUrl: String, panelPass: String, domain: String): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val payload = JSONObject().apply { put("domain", domain.trim()) }
            val r = panelRequest(panelUrl, panelPass, "api/panel_tls", "POST", payload.toString())
            if (!r.optBoolean("ok", false)) throw IllegalStateException(r.optString("error", "Ошибка выпуска SSL"))
            r.optString("url", "https://${domain.trim()}:8088")
        }
    }

    fun serverIssueCert(context: Context, srvCfg: ServerDeployConfig, domain: String) {
        if (_state.value.deployRunning) return
        val dom = domain.trim()
        if (dom.isBlank()) return
        val updated = srvCfg.copy(panelDomain = dom)
        saveServerConfig(context, updated)
        val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
        if (!bin.exists()) return
        _state.update {
            it.copy(
                deployRunning = true,
                deployStatus = "Выпуск SSL для $dom на ${srvCfg.sshHost}...",
                deployLogs = emptyList(),
            )
        }
        scope.launch {
            try {
                val cmd = mutableListOf(
                    bin.absolutePath,
                    "-mode", "srv-cert",
                    "-ssh-host", srvCfg.sshHost.trim(),
                    "-ssh-port", srvCfg.sshPort.trim().ifEmpty { "22" },
                    "-ssh-user", srvCfg.sshUser.trim().ifEmpty { "root" },
                    "-ssh-pass", srvCfg.sshPass,
                    "-panel-domain", dom,
                )
                if (srvCfg.sshKey.isNotBlank()) {
                    val keyFile = File(context.filesDir, "ssh_deploy_key.pem")
                    keyFile.writeText(srvCfg.sshKey)
                    cmd.add("-ssh-key")
                    cmd.add(keyFile.absolutePath)
                }
                runDeployProcess(context, cmd)
            } catch (e: Exception) {
                addDeployLog("[ERR] ${e.message}")
                _state.update { it.copy(deployStatus = "Ошибка: ${e.message}") }
            } finally {
                _state.update { it.copy(deployRunning = false) }
            }
        }
    }

    private val protectedKey = byteArrayOf(
        0x57, 0x72, 0x74, 0x63, 0x54, 0x75, 0x6E, 0x2D,
        0x32, 0x30, 0x32, 0x36, 0x2D, 0x53, 0x65, 0x63,
        0x72, 0x65, 0x74, 0x2D, 0x4B, 0x65, 0x79, 0x2D,
        0x56, 0x31, 0x21, 0x40, 0x23, 0x24, 0x25, 0x5E,
    )

    private fun configToJsonObject(cfg: TunnelConfig, fallbackHost: String = ""): JSONObject {
        val host = fallbackHost.trim()
        val udp = cfg.serverUdp.trim().ifBlank {
            if (host.isNotBlank()) "$host:51821" else ""
        }
        return JSONObject().apply {
            put("v", 3)
            put("room", cfg.roomUrl.trim())
            put("pass", cfg.password)
            put("mode", cfg.wrtcMode)
            put("profile", cfg.profile)
            put("bwe", cfg.bweMode)
            put("workers", cfg.workers.coerceIn(1, 36))
            put("turn", cfg.useTurn)
            put("tproto", cfg.turnProto)
            put("insecure", cfg.insecureTls)
            put("ex_ru", cfg.excludeRuPack)
            put("ex_dom", cfg.excludedDomains)
            if (cfg.devicePass.isNotBlank()) put("device_pass", cfg.devicePass)
            if (cfg.excludedApps.isNotBlank()) put("ex_app", cfg.excludedApps)
            if (cfg.appsWhitelistMode) put("app_wl", true)
            if (cfg.customDns.isNotBlank()) put("dns", cfg.customDns)
            put("sec_dns", cfg.secureDns)
            if (cfg.secureDnsUrl.isNotBlank()) put("sec_dns_url", cfg.secureDnsUrl)
            if (cfg.adBlockEnabled) put("ad_block", true)
            if (cfg.mimicMode.isNotBlank()) put("mimic", cfg.mimicMode)
            if (cfg.activeRoom.isNotBlank()) put("active_room", cfg.activeRoom.trim())
            put("turn_bal", cfg.turnBalance)
            if (udp.isNotBlank()) put("udp", udp)
            if (host.isNotBlank()) put("host", host)
        }
    }

    fun decodeConfigToJsonPretty(cfg: TunnelConfig, fallbackHost: String = ""): String =
        configToJsonObject(cfg, fallbackHost).toString(2)

    fun encodeProtectedConfig(cfg: TunnelConfig, fallbackHost: String = ""): String {
        val raw = configToJsonObject(cfg, fallbackHost).toString().toByteArray(Charsets.UTF_8)
        val salt = ByteArray(4)
        java.security.SecureRandom().nextBytes(salt)
        val out = ByteArray(4 + raw.size)
        System.arraycopy(salt, 0, out, 0, 4)
        for (i in raw.indices) {
            val k = protectedKey[i % protectedKey.size].toInt() xor salt[i % 4].toInt() xor (i * 31)
            out[4 + i] = (raw[i].toInt() xor k).toByte()
        }
        val b64 = Base64.encodeToString(out, Base64.URL_SAFE or Base64.NO_WRAP)
        return "wrtctun://wtcfg1:$b64"
    }

    private fun decodeProtectedPayload(b64: String): String? = runCatching {
        val data = Base64.decode(b64.trim(), Base64.URL_SAFE or Base64.NO_WRAP)
        if (data.size <= 4) return null
        val salt = data.sliceArray(0 until 4)
        val plain = ByteArray(data.size - 4)
        for (i in plain.indices) {
            val k = protectedKey[i % protectedKey.size].toInt() xor salt[i % 4].toInt() xor (i * 31)
            plain[i] = (data[4 + i].toInt() xor k).toByte()
        }
        String(plain, Charsets.UTF_8)
    }.getOrNull()

    fun loadSavedProfiles(context: Context): List<SavedProfileEntry> {
        val raw = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getString("saved_profiles_json", "") ?: ""
        if (raw.isBlank()) return emptyList()
        return runCatching {
            val arr = org.json.JSONArray(raw)
            (0 until arr.length()).mapNotNull { i ->
                val o = arr.optJSONObject(i) ?: return@mapNotNull null
                val cfgObj = o.optJSONObject("cfg") ?: return@mapNotNull null
                val parsed = parseJsonObjectToConfig(cfgObj) ?: return@mapNotNull null
                SavedProfileEntry(
                    id = o.optString("id").ifBlank { "prof_$i" },
                    name = o.optString("name").ifBlank { "Профиль ${i + 1}" },
                    config = parsed,
                )
            }
        }.getOrDefault(emptyList())
    }

    fun saveSavedProfiles(context: Context, list: List<SavedProfileEntry>) {
        val arr = org.json.JSONArray()
        list.forEach { entry ->
            arr.put(JSONObject().apply {
                put("id", entry.id)
                put("name", entry.name)
                put("cfg", configToJsonObject(entry.config))
            })
        }
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putString("saved_profiles_json", arr.toString())
            .apply()
        _state.update { it.copy(profilesVersion = it.profilesVersion + 1L) }
    }

    fun loadActiveProfileId(context: Context): String? =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString("active_profile_id", null)

    fun saveActiveProfileId(context: Context, id: String?) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putString("active_profile_id", id)
            .apply()
        _state.update { it.copy(profilesVersion = it.profilesVersion + 1L) }
    }

    val jitsiTurnHosts = listOf(
        "jitsi.postgrespro.ru",
        "meet.pesochnitsa.net",
        "jitsi.4lapy.ru",
        "jitsi.crpt.ru",
        "meetings.iitrust.ru",
        "jitsi.ntv.ru",
        "jitsi.bcs.ru",
        "meet.adengi.tech",
        "conf2.boomstream.com",
        "meet.fst.sh",
    )

    fun isJitsiTurnUrl(url: String): Boolean {
        val low = url.lowercase()
        return listOf(
            "postgrespro.ru", "pesochnitsa.net", "boomstream.com", "4lapy.ru",
            "bcs.ru", "crpt.ru", "ntv.ru", "adengi.tech", "fst.sh", "iitrust.ru",
        ).any { low.contains(it) }
    }

    fun generateJitsiTurnPack(workers: Int = 4): String {
        val count = workers.coerceIn(2, 6)
        val picked = jitsiTurnHosts.shuffled().take(count)
        return picked.joinToString(",") { host ->
            val rnd = (100000..999999).random()
            "wrtc://$host/wt$rnd"
        }
    }

    fun resolveModeForRoom(roomUrl: String, requestedMode: String): String {
        val base = if (requestedMode == "turn_vk") "turn_direct" else requestedMode
        if (base == "turn_postgres" || isJitsiTurnUrl(roomUrl)) {
            return "turn_postgres"
        }
        val hasDion = roomUrl.contains("dion.vc", ignoreCase = true)
        val hasKtalk = roomUrl.contains("ktalk.ru", ignoreCase = true)
        return when {
            hasDion && !hasKtalk -> "turn_direct"
            hasKtalk && !hasDion && base == "turn_direct" -> "media_video"
            else -> base
        }
    }

    private fun parseJsonObjectToConfig(obj: JSONObject): TunnelConfig? = runCatching {
        val host = obj.optString("host", "").trim()
        val udp = obj.optString("udp", "").trim().ifBlank {
            if (host.isNotBlank()) "$host:51821" else ""
        }
        val roomStr = obj.optString("room", "")
        val parsedMode = resolveModeForRoom(roomStr, obj.optString("mode", "media_video"))
        TunnelConfig(
            roomUrl = roomStr,
            password = obj.optString("pass", ""),
            wrtcMode = parsedMode,
            profile = obj.optString("profile", "direct"),
            bweMode = obj.optString("bwe", "off"),
            workers = obj.optInt("workers", 1).coerceIn(1, 36),
            useTurn = obj.optBoolean("turn", false),
            turnProto = obj.optString("tproto", "auto"),
            serverUdp = udp,
            insecureTls = true,
            excludeRuPack = obj.optBoolean("ex_ru", true),
            excludedDomains = obj.optString("ex_dom", DEFAULT_RU_EXCLUDED_DOMAINS),
            devicePass = obj.optString("device_pass", ""),
            excludedApps = obj.optString("ex_app", ""),
            appsWhitelistMode = obj.optBoolean("app_wl", false),
            customDns = obj.optString("dns", "77.88.8.8,77.88.8.1"),
            secureDns = obj.optBoolean("sec_dns", false),
            secureDnsUrl = obj.optString("sec_dns_url", "https://dns.google/dns-query"),
            adBlockEnabled = obj.optBoolean("ad_block", false),
            mimicMode = obj.optString("mimic", "video_audio"),
            activeRoom = obj.optString("active_room", ""),
            turnBalance = obj.optBoolean("turn_bal", true),
        )
    }.getOrNull()

    fun parseMultipleConfigs(raw: String): List<Pair<String, TunnelConfig>> {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return emptyList()
        if (trimmed.startsWith("{")) {
            val obj = runCatching { JSONObject(trimmed) }.getOrNull()
            if (obj != null) {
                val cfg = parseJsonObjectToConfig(obj)
                if (cfg != null) {
                    val name = obj.optString("name").ifBlank { cfg.serverUdp.ifBlank { "Импорт" } }
                    return listOf(name to cfg)
                }
            }
        }
        if (trimmed.startsWith("[")) {
            val arr = runCatching { org.json.JSONArray(trimmed) }.getOrNull()
            if (arr != null) {
                return (0 until arr.length()).mapNotNull { i ->
                    val o = arr.optJSONObject(i) ?: return@mapNotNull null
                    val cfg = parseJsonObjectToConfig(o) ?: return@mapNotNull null
                    val name = o.optString("name").ifBlank { cfg.serverUdp.ifBlank { "Профиль ${i + 1}" } }
                    name to cfg
                }
            }
        }
        val results = mutableListOf<Pair<String, TunnelConfig>>()
        trimmed.lines().map { it.trim() }.filter { it.isNotEmpty() }.forEachIndexed { idx, line ->
            val cfg = parseShareConfigUri(line)
            if (cfg != null) {
                val label = cfg.serverUdp.ifBlank {
                    cfg.roomUrl.lines().firstOrNull()?.take(28) ?: "Конфиг ${idx + 1}"
                }
                results.add(label to cfg)
            }
        }
        if (results.isEmpty()) {
            parseShareConfigUri(trimmed)?.let { cfg ->
                results.add((cfg.serverUdp.ifBlank { "Импорт" }) to cfg)
            }
        }
        return results
    }

    suspend fun importFromUrl(rawInput: String): List<Pair<String, TunnelConfig>> =
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            val clean = rawInput.trim()
            if (clean.startsWith("wrtctun://") || clean.startsWith("wtcfg1:") || clean.startsWith("{") || clean.startsWith("[")) {
                return@withContext parseMultipleConfigs(clean)
            }
            val url = if (clean.startsWith("http://") || clean.startsWith("https://")) clean else "https://$clean"
            runCatching {
                val conn = (java.net.URL(url).openConnection() as java.net.HttpURLConnection).apply {
                    connectTimeout = 8000
                    readTimeout = 8000
                    setRequestProperty("User-Agent", "WrtcTun/1.0")
                }
                val body = conn.inputStream.bufferedReader().use { it.readText() }
                conn.disconnect()
                parseMultipleConfigs(body)
            }.getOrDefault(emptyList())
        }

    fun setPingRunning(running: Boolean) {
        if (running) pingCancelled = false
        _state.update { it.copy(pingRunning = running) }
    }

    fun isPingCancelled(): Boolean = pingCancelled

    fun cancelPing() {
        pingCancelled = true
        pingJob?.cancel()
        pingJob = null
        val p = pingProcess
        pingProcess = null
        if (p != null) {
            runCatching { p.destroy() }
            runCatching { p.destroyForcibly() }
        }
        _state.update { it.copy(pingRunning = false, activePingId = null) }
        addLog("[PING] Пинг-проверка прервана пользователем")
    }

    fun startPingProfile(context: Context, entry: SavedProfileEntry, fallbackHost: String = "") {
        if (_state.value.pingRunning) return
        pingCancelled = false
        val appCtx = context.applicationContext
        _state.update { it.copy(pingRunning = true, activePingId = entry.id) }
        pingJob = scope.launch {
            try {
                val res = pingConfig(appCtx, entry.config, fallbackHost, manageState = false)
                if (!pingCancelled) {
                    _state.update { st ->
                        st.copy(pingResults = st.pingResults + (entry.id to (res ?: -1L)))
                    }
                }
            } finally {
                _state.update { it.copy(pingRunning = false, activePingId = null) }
                pingJob = null
            }
        }
    }

    fun startPingAllProfiles(
        context: Context,
        profiles: List<SavedProfileEntry>,
        fallbackHost: String = "",
    ) {
        if (_state.value.pingRunning || profiles.isEmpty()) return
        pingCancelled = false
        val appCtx = context.applicationContext
        _state.update { it.copy(pingRunning = true, activePingId = null) }
        pingJob = scope.launch {
            try {
                for (entry in profiles) {
                    if (pingCancelled) break
                    _state.update { it.copy(activePingId = entry.id) }
                    val ms = pingConfig(appCtx, entry.config, fallbackHost, manageState = false)
                    if (pingCancelled) break
                    _state.update { st ->
                        st.copy(pingResults = st.pingResults + (entry.id to (ms ?: -1L)))
                    }
                }
            } finally {
                _state.update { it.copy(pingRunning = false, activePingId = null) }
                pingJob = null
            }
        }
    }

    suspend fun pingConfig(
        context: Context,
        cfg: TunnelConfig,
        fallbackHost: String = "",
        manageState: Boolean = true,
    ): Long? =
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            if (!bin.exists()) return@withContext null
            if (manageState) {
                pingCancelled = false
                _state.update { it.copy(pingRunning = true) }
            }
            if (pingCancelled) {
                if (manageState) _state.update { it.copy(pingRunning = false) }
                return@withContext null
            }
            val defaultPort = if (cfg.wrtcMode == "turn_postgres") "51823" else "51821"
            val udp = cfg.serverUdp.trim().ifBlank {
                if (fallbackHost.isNotBlank()) "${fallbackHost.trim()}:$defaultPort" else ""
            }
            val cmd = mutableListOf<String>(
                bin.absolutePath,
                "-mode", "ping-google",
                "-wrtc-mode", cfg.wrtcMode.ifBlank { "media_video" },
                "-profile", cfg.profile.ifBlank { "direct" },
                "-bwe", cfg.bweMode.ifBlank { "off" },
                "-password", cfg.password,
                "-device-id", "android-client",
                "-turn-proto", cfg.turnProto.ifBlank { "auto" },
                "-turn-balance=${cfg.turnBalance}",
                "-turn=${cfg.useTurn}",
                "-insecure-tls=${cfg.insecureTls}",
                "-device-pass", cfg.devicePass,
            )
            if (cfg.roomUrl.isNotBlank()) {
                cmd.add("-room"); cmd.add(cfg.roomUrl.trim())
            }
            if (udp.isNotBlank()) {
                if (cfg.wrtcMode == "tcp_direct") {
                    cmd.add("-server-tcp"); cmd.add(udp)
                } else {
                    cmd.add("-server-udp"); cmd.add(udp)
                }
            }
            try {
                val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                pingProcess = p
                val out = p.inputStream.bufferedReader().readText()
                p.waitFor()
                if (pingCancelled) return@withContext null
                val okLine = out.lines().firstOrNull { it.startsWith("PING|ok|") }
                val ms = okLine?.removePrefix("PING|ok|")?.trim()?.toLongOrNull()
                if (ms == null) {
                    val msg = out.lines().lastOrNull { it.isNotBlank() } ?: "timeout/unknown error"
                    addLog("[PING] ${cfg.wrtcMode} ошибка: $msg")
                } else {
                    addLog("[PING] ${cfg.wrtcMode} -> ${ms}ms")
                }
                ms
            } catch (e: Exception) {
                if (!pingCancelled) {
                    addLog("[PING] ${cfg.wrtcMode} исключение: ${e.message}")
                }
                null
            } finally {
                pingProcess = null
                if (manageState) {
                    _state.update { it.copy(pingRunning = false) }
                }
            }
        }

    fun buildShareConfigUri(cfg: TunnelConfig, fallbackHost: String = ""): String =
        encodeProtectedConfig(cfg, fallbackHost)

    fun buildShareConfigUri(cfg: ServerDeployConfig): String {
        val host = cfg.sshHost.trim()
        val port = when {
            cfg.serverMode == "turn_direct" -> "51821"
            cfg.roomUrl.contains("meet.pesochnitsa.net", ignoreCase = true) && !cfg.roomUrl.contains("ktalk.ru", ignoreCase = true) -> "51823"
            else -> "51820"
        }
        val tCfg = TunnelConfig(
            roomUrl = cfg.roomUrl.trim(),
            password = cfg.tunnelPassword,
            wrtcMode = when (cfg.serverMode) {
                "turn_direct" -> "turn_direct"
                else -> "media_video"
            },
            profile = cfg.profile,
            bweMode = "off",
            serverUdp = if (host.isNotBlank()) "$host:$port" else "",
        )
        return encodeProtectedConfig(tCfg, host)
    }

    fun parseShareConfigUri(raw: String): TunnelConfig? {
        val trimmed = raw.trim()
        val protectedMatch = Regex("(?:wrtctun://)?wtcfg1:([A-Za-z0-9_=-]+)").find(trimmed)
        if (protectedMatch != null) {
            val json = decodeProtectedPayload(protectedMatch.groupValues[1]) ?: return null
            val obj = runCatching { JSONObject(json) }.getOrNull() ?: return null
            return parseJsonObjectToConfig(obj)
        }
        if (trimmed.startsWith("{")) {
            val obj = runCatching { JSONObject(trimmed) }.getOrNull() ?: return null
            return parseJsonObjectToConfig(obj)
        }
        val match = Regex("wrtctun://([A-Za-z0-9_=-]+)").find(trimmed) ?: return null
        return runCatching {
            val b64 = match.groupValues[1]
            val json = String(Base64.decode(b64, Base64.URL_SAFE or Base64.NO_WRAP), Charsets.UTF_8)
            val obj = JSONObject(json)
            parseJsonObjectToConfig(obj)
        }.getOrNull()
    }

    private val timeFmt = java.text.SimpleDateFormat("HH:mm:ss", java.util.Locale.US)
    @Volatile
    private var lastNotifUpdateMs = 0L

    private fun fmtBytesShort(b: Long): String = when {
        b < 1024 -> "$b B"
        b < 1024 * 1024 -> String.format(java.util.Locale.US, "%.1f KB", b / 1024.0)
        b < 1024L * 1024 * 1024 -> String.format(java.util.Locale.US, "%.2f MB", b / (1024.0 * 1024.0))
        else -> String.format(java.util.Locale.US, "%.2f GB", b / (1024.0 * 1024.0 * 1024.0))
    }

    fun addLog(rawLine: String) {
        val ts = synchronized(timeFmt) { timeFmt.format(java.util.Date()) }
        val line = "[$ts] $rawLine"
        if (rawLine.contains("ERR", true) || rawLine.contains("ОШИБКА") || rawLine.contains("error", true)) {
            Log.e("WrtcTunCore", rawLine)
        } else {
            Log.i("WrtcTunCore", rawLine)
        }
        _state.update { s ->
            val next = (s.logs + line).takeLast(250)
            s.copy(logs = next)
        }
    }

    fun generateRandomRoomAndPass(): Pair<String, String> {
        val passChars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
        val room = "wrtc://n4h2vol5.ktalk.ru/brx1aoj3inyn"
        val pass = (1..14).map { passChars.random() }.joinToString("")
        return room to pass
    }

    fun clearLogs() {
        _state.update { it.copy(logs = emptyList()) }
    }

    private fun addDeployLog(line: String) {
        addLog(line)
        _state.update { s ->
            val next = (s.deployLogs + line).takeLast(200)
            s.copy(deployLogs = next)
        }
    }

    fun deployServer(context: Context, srvCfg: ServerDeployConfig, overrideRooms: String? = null) {
        if (_state.value.deployRunning) return
        saveServerConfig(context, srvCfg)
        val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
        if (!bin.exists()) {
            _state.update { it.copy(deployStatus = "Ошибка: libclient.so не найден") }
            return
        }
        val checkRooms = (overrideRooms ?: srvCfg.roomUrl).split(',', ';', '\n', '\r', ' ', '\t')
            .map { it.trim() }
            .filter { it.isNotEmpty() }
        if (checkRooms.isNotEmpty() && checkRooms.all { it.contains("meet.pesochnitsa.net", ignoreCase = true) }) {
            _state.update { it.copy(deployStatus = "Pesochnitsa (meet.pesochnitsa.net) в разработке — установка временно закрыта.") }
            return
        }

        _state.update {
            it.copy(
                deployRunning = true,
                deployStatus = "Установка сервера на ${srvCfg.sshHost}...",
                deployLogs = emptyList(),
            )
        }

        scope.launch {
            try {
                addDeployLog("[PREP] Подготовка удалённой сборки ядра с GitHub...")
                val cmd = mutableListOf(
                    bin.absolutePath,
                    "-mode", "deploy",
                    "-ssh-host", srvCfg.sshHost.trim(),
                    "-ssh-port", srvCfg.sshPort.trim().ifEmpty { "22" },
                    "-ssh-user", srvCfg.sshUser.trim().ifEmpty { "root" },
                    "-ssh-pass", srvCfg.sshPass,
                    "-room", (overrideRooms?.trim()?.takeIf { it.isNotEmpty() } ?: srvCfg.roomUrl.trim()),
                    "-password", srvCfg.tunnelPassword,
                    "-profile", srvCfg.profile,
                    "-srv-mode", srvCfg.serverMode,
                    "-panel=${srvCfg.deployPanel}",
                )
                if (srvCfg.deployPanel && srvCfg.panelDomain.isNotBlank()) {
                    cmd.add("-panel-domain")
                    cmd.add(srvCfg.panelDomain.trim())
                }
                if (srvCfg.deployPanel && srvCfg.panelUser.isNotBlank()) {
                    cmd.add("-panel-user")
                    cmd.add(srvCfg.panelUser.trim())
                }
                if (srvCfg.deployPanel && srvCfg.panelPass.isNotBlank()) {
                    cmd.add("-panel-pass")
                    cmd.add(srvCfg.panelPass.trim())
                }
                val pPortNum = srvCfg.panelPort.trim().toIntOrNull() ?: 0
                if (srvCfg.deployPanel && pPortNum in 1..65535) {
                    cmd.add("-panel-port")
                    cmd.add(pPortNum.toString())
                }
                if (srvCfg.sshKey.isNotBlank()) {
                    val keyFile = File(context.filesDir, "ssh_deploy_key.pem")
                    keyFile.writeText(srvCfg.sshKey)
                    cmd.add("-ssh-key")
                    cmd.add(keyFile.absolutePath)
                }
                runDeployProcess(context, cmd)
            } catch (e: Exception) {
                addDeployLog("[ERR] ${e.message}")
                _state.update { it.copy(deployStatus = "Ошибка: ${e.message}") }
            } finally {
                _state.update { it.copy(deployRunning = false) }
            }
        }
    }

    fun serverAction(context: Context, srvCfg: ServerDeployConfig, action: String) {
        if (_state.value.deployRunning) return
        saveServerConfig(context, srvCfg)
        val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
        if (!bin.exists()) return

        _state.update {
            it.copy(
                deployRunning = true,
                deployStatus = "Выполнение $action на ${srvCfg.sshHost}...",
            )
        }
        scope.launch {
            try {
                val cmd = mutableListOf(
                    bin.absolutePath,
                    "-mode", "srv-$action",
                    "-ssh-host", srvCfg.sshHost.trim(),
                    "-ssh-port", srvCfg.sshPort.trim().ifEmpty { "22" },
                    "-ssh-user", srvCfg.sshUser.trim().ifEmpty { "root" },
                    "-ssh-pass", srvCfg.sshPass,
                )
                if (srvCfg.sshKey.isNotBlank()) {
                    val keyFile = File(context.filesDir, "ssh_deploy_key.pem")
                    keyFile.writeText(srvCfg.sshKey)
                    cmd.add("-ssh-key")
                    cmd.add(keyFile.absolutePath)
                }
                runDeployProcess(context, cmd)
            } catch (e: Exception) {
                addDeployLog("[ERR] ${e.message}")
                _state.update { it.copy(deployStatus = "Ошибка: ${e.message}") }
            } finally {
                _state.update { it.copy(deployRunning = false) }
            }
        }
    }

    private fun runDeployProcess(context: Context, cmd: List<String>) {
        val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
        val reader = BufferedReader(InputStreamReader(p.inputStream))
        var line: String?
        val panelUrlRegex = Regex("""\[PANEL\]\s*Веб-панель:\s*(https?://\S+)""")
        val panelCredRegex = Regex("""\[PANEL\]\s*Логин:\s*(\S+)\s*\|\s*Пароль:\s*(\S+)""")
        while (reader.readLine().also { line = it } != null) {
            val l = line ?: continue
            when {
                l.startsWith("DEPLOY_LOG|") -> {
                    val msg = l.removePrefix("DEPLOY_LOG|")
                    addDeployLog(msg)
                    parseAndSavePanelInfo(context, msg, panelUrlRegex, panelCredRegex)
                }
                l.startsWith("DEPLOY|ok|") -> _state.update { it.copy(deployStatus = "Успех: " + l.removePrefix("DEPLOY|ok|")) }
                l.startsWith("DEPLOY|error|") -> {
                    val msg = l.removePrefix("DEPLOY|error|")
                    addDeployLog("[ОШИБКА] $msg")
                    _state.update { it.copy(deployStatus = "Ошибка: $msg") }
                }
                else -> {
                    addDeployLog(l)
                    parseAndSavePanelInfo(context, l, panelUrlRegex, panelCredRegex)
                }
            }
        }
        p.waitFor()
    }

    private fun upsertSavedServerFromConfig(context: Context, cfg: ServerDeployConfig) {
        val host = cfg.sshHost.trim()
        if (host.isBlank()) return
        val id = "${host}_${cfg.sshPort.trim().ifBlank { "22" }}"
        val list = loadSavedServers(context)
        val existing = list.firstOrNull { it.id == id || it.config.sshHost.trim() == host }
        val entry = SavedServerEntry(
            id = existing?.id ?: id,
            name = existing?.name ?: host,
            config = cfg,
        )
        val updated = listOf(entry) + list.filterNot { it.id == entry.id }
        saveSavedServers(context, updated)
    }

    private fun parseAndSavePanelInfo(
        context: Context,
        msg: String,
        urlRegex: Regex,
        credRegex: Regex,
    ) {
        val urlMatch = urlRegex.find(msg)
        if (urlMatch != null) {
            val url = urlMatch.groupValues[1].trim()
            val parsedPort = runCatching { android.net.Uri.parse(url).port }.getOrNull()?.takeIf { it > 0 }?.toString()
            val cur = loadServerConfig(context)
            val upd = cur.copy(
                panelUrl = url,
                panelPort = parsedPort ?: cur.panelPort,
                panelInstalled = true,
            )
            saveServerConfig(context, upd)
            upsertSavedServerFromConfig(context, upd)
            _state.update { it.copy(serverConfigVersion = it.serverConfigVersion + 1L) }
            return
        }
        val credMatch = credRegex.find(msg)
        if (credMatch != null) {
            val user = credMatch.groupValues[1].trim()
            val pass = credMatch.groupValues[2].trim()
            val cur = loadServerConfig(context)
            val pPort = cur.panelPort.ifBlank { "8088" }
            val url = cur.panelUrl.ifBlank {
                if (cur.sshHost.isNotBlank()) "http://${cur.sshHost.trim()}:$pPort" else ""
            }
            val upd = cur.copy(panelUser = user, panelPass = pass, panelUrl = url, panelInstalled = true)
            saveServerConfig(context, upd)
            upsertSavedServerFromConfig(context, upd)
            _state.update { it.copy(serverConfigVersion = it.serverConfigVersion + 1L) }
            return
        }
        if (msg.contains("[PANEL] Веб-панель отключена") || msg.contains("[UNINSTALL]")) {
            val cur = loadServerConfig(context)
            saveServerConfig(
                context,
                cur.copy(panelUser = "", panelPass = "", panelUrl = "", panelInstalled = false),
            )
            _state.update { it.copy(serverConfigVersion = it.serverConfigVersion + 1L) }
        }
    }

    fun checkRoom(context: Context, cfg: TunnelConfig, targetRoom: String? = null) {
        val roomArg = targetRoom?.trim()?.takeIf { it.isNotEmpty() } ?: cfg.roomUrl.trim()
        if (roomArg.isEmpty()) {
            _state.update { it.copy(checkResult = "Ошибка: укажите ссылку на комнату") }
            return
        }
        scope.launch {
            _state.update { it.copy(checkResult = "Проверка доменов и TURN-серверов...") }
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            if (!bin.exists()) {
                _state.update { it.copy(checkResult = "Ошибка: libclient.so не найден") }
                return@launch
            }
            val cmd = mutableListOf(
                bin.absolutePath,
                "-mode", "check-domains",
                "-room", roomArg,
                "-profile", cfg.profile,
            )
            if (cfg.serverUdp.isNotBlank()) {
                cmd.add("-server-udp")
                cmd.add(cfg.serverUdp.trim())
            }
            if (cfg.insecureTls) {
                cmd.add("-insecure-tls")
            }
            if (cfg.adBlockEnabled) {
                cmd.add("-adblock")
            }
            runCatching {
                val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                val out = p.inputStream.bufferedReader().readText().trim()
                p.waitFor()
                val domLines = out.lines().filter { it.startsWith("DOMCHECK|") }.map { raw ->
                    val f = raw.split('|', limit = 10)
                    val dom = f.getOrElse(1) { "" }
                    val ok = f.getOrElse(2) { "" } == "ok"
                    val kind = f.getOrElse(3) { "" }
                    val udp = f.getOrElse(4) { "0" }
                    val tcp = f.getOrElse(5) { "0" }
                    val ms = f.getOrElse(6) { "0" }
                    val msg = f.getOrElse(7) { "" }
                    val turns = f.getOrElse(8) { "" }
                    val relay = f.getOrElse(9) { "" }
                    if (ok) {
                        buildString {
                            append("✓ $dom ($kind) • TURN: $udp UDP / $tcp TCP • ${ms}ms")
                            if (turns.isNotEmpty()) append("\n  TURN-серверы: $turns")
                            if (relay.isNotEmpty()) append("\n  TURN-direct на VPS: $relay")
                        }
                    } else {
                        "✗ $dom ($kind) • $msg"
                    }
                }
                val summary = out.lines().lastOrNull { it.startsWith("CHECK|") }
                val formatted = buildString {
                    domLines.forEach { appendLine(it) }
                    if (summary != null) {
                        append(summary.replace("CHECK|done|", "Итого рабочих: "))
                    } else if (domLines.isEmpty()) {
                        append(out)
                    }
                }.trim()
                addLog("[CHECK] $formatted")
                _state.update { it.copy(checkResult = formatted) }
            }.onFailure { e ->
                _state.update { it.copy(checkResult = "Ошибка: ${e.message}") }
            }
        }
    }

    fun checkMediaOut(context: Context, cfg: TunnelConfig, targetRoom: String? = null) {
        val roomArg = targetRoom?.trim()?.takeIf { it.isNotEmpty() } ?: cfg.roomUrl.trim()
        if (roomArg.isEmpty()) {
            _state.update { it.copy(checkResult = "Ошибка: укажите ссылку на комнату") }
            return
        }
        scope.launch {
            _state.update { it.copy(checkResult = "Проверка RTMP / SIP / WHIP выхода...") }
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            if (!bin.exists()) {
                _state.update { it.copy(checkResult = "Ошибка: libclient.so не найден") }
                return@launch
            }
            val cmd = mutableListOf(
                bin.absolutePath,
                "-mode", "check-media-out",
                "-room", roomArg,
                "-profile", cfg.profile,
            )
            if (cfg.insecureTls) {
                cmd.add("-insecure-tls")
            }
            if (cfg.adBlockEnabled) {
                cmd.add("-adblock")
            }
            runCatching {
                val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                val out = p.inputStream.bufferedReader().readText().trim()
                p.waitFor()
                val lines = out.lines()
                    .filter { it.startsWith("MEDIAOUT|") }
                    .map { it.split('|', limit = 3).getOrElse(2) { "" } }
                val formatted = if (lines.isNotEmpty()) lines.joinToString("\n") else out
                addLog("[MEDIA-OUT] $formatted")
                _state.update { it.copy(checkResult = formatted) }
            }.onFailure { e ->
                _state.update { it.copy(checkResult = "Ошибка: ${e.message}") }
            }
        }
    }

    private var autoGenJob: Job? = null
    private val autoGenProcs = java.util.Collections.synchronizedList(mutableListOf<Process>())

    fun stopAutoGen() {
        autoGenJob?.cancel()
        autoGenJob = null
        synchronized(autoGenProcs) {
            autoGenProcs.forEach { p ->
                runCatching { p.destroyForcibly() }
            }
            autoGenProcs.clear()
        }
        _state.update { it.copy(autoGenRunning = false, checkResult = "Генерация остановлена") }
        addLog("[AUTO-GEN] Остановлено пользователем")
    }

    fun autoGenerateWorkingRooms(
        context: Context,
        cfg: TunnelConfig,
        providerFilter: String = "all",
        targetCount: Int = 5,
        onReady: (ok: Boolean, packOrMsg: String) -> Unit,
    ) {
        val goal = targetCount.coerceIn(1, 12)
        autoGenJob?.cancel()
        autoGenJob = scope.launch {
            val fLabel = when (providerFilter) {
                "dion" -> "DION (dion.vc)"
                "ktalk" -> "Kontur.Talk (.ktalk.ru)"
                "postgres" -> "Jitsi (МСК)"
                else -> "все сервисы"
            }
            _state.update { it.copy(autoGenRunning = true, genLogs = emptyList(), checkResult = "Авто-поиск ($fLabel, цель: $goal шт.)...") }
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            if (!bin.exists()) {
                kotlinx.coroutines.withContext(Dispatchers.Main) { onReady(false, "libclient.so не найден") }
                return@launch
            }
            val found = LinkedHashSet<String>()
            fun runDiscover(modeName: String, tagLabel: String) {
                addLog("[AUTO-GEN] Запуск $modeName...")
                val cmd = mutableListOf(
                    bin.absolutePath,
                    "-mode", modeName,
                    "-room", cfg.roomUrl.trim(),
                    "-profile", cfg.profile,
                )
                if (cfg.insecureTls) cmd.add("-insecure-tls")
                if (cfg.devicePass.isNotBlank()) { cmd.add("-device-pass"); cmd.add(cfg.devicePass) }
                runCatching {
                    val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                    autoGenProcs.add(p)
                    try {
                        val reader = BufferedReader(InputStreamReader(p.inputStream))
                        var line: String?
                        while (reader.readLine().also { line = it } != null) {
                            if (!isActive) break
                            val l = line ?: continue
                            if (l.startsWith("FOUND|")) {
                                val f = l.split('|', limit = 4)
                                val room = f.getOrElse(2) { "" }.trim()
                                if (room.isNotEmpty() && found.add(room)) {
                                    addLog("[AUTO-GEN] + $room")
                                    _state.update {
                                        it.copy(
                                            checkResult = "$tagLabel: найдено ${found.size}/$goal рабочих...",
                                            genLogs = (it.genLogs + "OK: $room").takeLast(100),
                                        )
                                    }
                                    if (found.size >= goal) {
                                        runCatching { p.destroyForcibly() }
                                        break
                                    }
                                }
                            } else if (l.startsWith("PROGRESS|")) {
                                val f = l.split('|', limit = 3)
                                val c = f.getOrElse(1) { "0" }
                                val t = f.getOrElse(2) { "0" }
                                _state.update { it.copy(checkResult = "$tagLabel ($c/$t) • найдено: ${found.size}...") }
                            } else if (!l.startsWith("DONE|") && l.isNotBlank()) {
                                addLog("[AUTO-GEN] $l")
                            }
                        }
                        if (!isActive) runCatching { p.destroyForcibly() }
                        p.waitFor()
                    } finally {
                        autoGenProcs.remove(p)
                    }
                }
            }
            if (providerFilter == "postgres" || providerFilter == "all") {
                runDiscover("discover-postgres", "Jitsi")
            }
            if (providerFilter == "ktalk" || providerFilter == "all") {
                runDiscover("discover-ktalk", "Ktalk")
            }
            if (providerFilter == "dion" || providerFilter == "all") {
                runDiscover("discover-dion", "DION")
            }
            // Also preserve/verify existing dion.vc links if needed
            if (providerFilter == "dion" || providerFilter == "all") {
                val dionLinks = cfg.roomUrl.split(',', ';', '\n', '\r', ' ', '\t')
                    .map { it.trim() }
                    .filter { it.contains("dion.vc", ignoreCase = true) || it.startsWith("dion://", ignoreCase = true) }
                    .distinct()
                for (dl in dionLinks) {
                    if (found.contains(dl)) continue
                    val dCmd = mutableListOf(
                        bin.absolutePath,
                        "-mode", "check-domains",
                        "-room", dl,
                        "-profile", cfg.profile,
                    )
                    if (cfg.insecureTls) dCmd.add("-insecure-tls")
                    runCatching {
                        val p = ProcessBuilder(dCmd).redirectErrorStream(true).start()
                        val out = p.inputStream.bufferedReader().readText()
                        p.waitFor()
                        if (out.lines().any { it.startsWith("DOMCHECK|") && it.split('|').getOrElse(2) { "" } == "ok" }) {
                            found.add(dl)
                        }
                    }
                }
            }
            // If ktalk selected and fewer than 10 rooms found, generate extra ktalk rooms
            val ktalkWorking = found.filter { it.contains("ktalk.ru", ignoreCase = true) }.toList()
            if ((providerFilter == "ktalk" || providerFilter == "all") && ktalkWorking.isNotEmpty() && found.size < goal) {
                var idx = 0
                var tries = 0
                while (found.size < goal && tries < goal + 6) {
                    val base = ktalkWorking[idx % ktalkWorking.size]
                    idx++
                    tries++
                    val gCmd = mutableListOf(
                        bin.absolutePath,
                        "-mode", "gen-ktalk",
                        "-room", base,
                        "-profile", cfg.profile,
                    )
                    if (cfg.insecureTls) gCmd.add("-insecure-tls")
                    runCatching {
                        val p = ProcessBuilder(gCmd).redirectErrorStream(true).start()
                        val out = p.inputStream.bufferedReader().readText()
                        p.waitFor()
                        val okLine = out.lines().lastOrNull { it.startsWith("GEN|ok|") }
                        val newRoom = okLine?.removePrefix("GEN|ok|")?.trim()
                        if (!newRoom.isNullOrEmpty() && found.add(newRoom)) {
                            _state.update { it.copy(checkResult = "Сгенерировано ${found.size} рабочих ссылок...") }
                        }
                    }
                }
            }
            if (found.isEmpty()) {
                val msg = "Не удалось найти рабочие ссылки ($fLabel)"
                _state.update { it.copy(autoGenRunning = false, checkResult = msg) }
                addLog("[AUTO-GEN] $msg")
                kotlinx.coroutines.withContext(Dispatchers.Main) { onReady(false, msg) }
            } else {
                val list = found.take(goal)
                val pack = list.joinToString(", ")
                val msg = "Проверено и готово: ${list.size} рабочих ссылок!"
                _state.update { it.copy(autoGenRunning = false, generatedRooms = list, checkResult = msg) }
                addLog("[AUTO-GEN] $msg")
                kotlinx.coroutines.withContext(Dispatchers.Main) { onReady(true, pack) }
            }
        }
    }

    fun generateAndVerifyDionTemplateRooms(
        context: Context,
        cfg: TunnelConfig,
        targetCount: Int = 5,
        onReady: (ok: Boolean, msg: String) -> Unit,
    ) {
        val goal = targetCount.coerceIn(1, 12)
        autoGenJob?.cancel()
        autoGenJob = scope.launch {
            _state.update { it.copy(autoGenRunning = true, genLogs = emptyList(), checkResult = "Генерация и проверка xxx-yyy-zzz...") }
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            if (!bin.exists()) {
                _state.update { it.copy(autoGenRunning = false) }
                kotlinx.coroutines.withContext(Dispatchers.Main) { onReady(false, "libclient.so не найден") }
                return@launch
            }
            val letters = "abcdefghijklmnopqrstuvwxyz"
            fun randSlug(): String {
                val s1 = (1..3).map { letters.random() }.joinToString("")
                val s2 = (1..3).map { letters.random() }.joinToString("")
                val s3 = (1..3).map { letters.random() }.joinToString("")
                return "https://dion.vc/event/$s1-$s2-$s3"
            }
            val verified = LinkedHashSet<String>()
            var totalChecked = 0
            val deadlineMs = System.currentTimeMillis() + 120_000L
            // Continuously generate & verify xxx-yyy-zzz (a-z only) for up to 2 minutes until goal is reached
            while (verified.size < goal && System.currentTimeMillis() < deadlineMs) {
                val remSec = ((deadlineMs - System.currentTimeMillis()) / 1000L).coerceAtLeast(0L)
                val candidates = (1..15).map { randSlug() }
                totalChecked += candidates.size
                _state.update {
                    it.copy(checkResult = "Поиск xxx-yyy-zzz: проверено $totalChecked, найдено ${verified.size}/$goal (осталось ${remSec}с)...")
                }
                kotlinx.coroutines.coroutineScope {
                    val jobs = candidates.map { cand ->
                        async {
                            if (System.currentTimeMillis() >= deadlineMs) return@async null
                            val cmd = mutableListOf(
                                bin.absolutePath,
                                "-mode", "check-domains",
                                "-room", cand,
                                "-profile", cfg.profile,
                            )
                            if (cfg.insecureTls) cmd.add("-insecure-tls")
                            val ok = runCatching {
                                val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                                autoGenProcs.add(p)
                                try {
                                    val out = p.inputStream.bufferedReader().readText()
                                    p.waitFor()
                                    out.lines().any { it.startsWith("DOMCHECK|") && it.split('|').getOrElse(2) { "" } == "ok" }
                                } finally {
                                    autoGenProcs.remove(p)
                                }
                            }.getOrDefault(false)
                            _state.update { st ->
                                val entry = if (ok) "OK: $cand" else "FAIL (404/нет TURN): $cand"
                                st.copy(genLogs = (st.genLogs + entry).takeLast(100))
                            }
                            if (ok) cand else null
                        }
                    }
                    jobs.forEach { j ->
                        j.await()?.let {
                            if (verified.add(it)) {
                                addLog("[TPL-GEN] + $it")
                            }
                        }
                    }
                }
            }
            if (verified.size < goal) {
                val list = verified.toList()
                val msg = if (list.isEmpty()) {
                    "Ошибка: за 2 мин не удалось найти рабочие xxx-yyy-zzz (проверено $totalChecked)"
                } else {
                    "За 2 мин найдено только ${list.size} из $goal (проверено $totalChecked)"
                }
                _state.update { it.copy(autoGenRunning = false, generatedRooms = list, checkResult = msg) }
                addLog("[TPL-GEN] $msg")
                kotlinx.coroutines.withContext(Dispatchers.Main) { onReady(list.isNotEmpty(), msg) }
            } else {
                val list = verified.take(goal)
                val msg = "Найдено и проверено ${list.size} рабочих ссылок xxx-yyy-zzz (из $totalChecked)!"
                _state.update { it.copy(autoGenRunning = false, generatedRooms = list, checkResult = msg) }
                addLog("[TPL-GEN] $msg")
                kotlinx.coroutines.withContext(Dispatchers.Main) { onReady(true, msg) }
            }
        }
    }

    fun generateGuestRoom(
        context: Context,
        serviceHost: String,
        customSlug: String = "",
        onResult: (ok: Boolean, roomOrError: String) -> Unit,
    ) {
        scope.launch {
            val raw = customSlug.trim()
                .substringBefore('?')
                .substringBefore('#')
                .removePrefix("https://")
                .removePrefix("http://")
                .removePrefix("dion://")
                .removePrefix("wrtc://")
                .removePrefix("dion.vc/event/")
                .removePrefix("dion.vc/")
                .removePrefix("event/")
                .trim('/')
            if (raw.isEmpty()) {
                kotlinx.coroutines.withContext(Dispatchers.Main) {
                    onResult(false, "DION не создаёт комнаты анонимно: создайте встречу на dion.vc с гостевым доступом и вставьте ссылку/slug")
                }
                return@launch
            }
            val candidateUrl = "https://dion.vc/event/$raw"
            _state.update { it.copy(checkResult = "Проверка гостевой комнаты $candidateUrl...") }
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            if (!bin.exists()) {
                kotlinx.coroutines.withContext(Dispatchers.Main) {
                    onResult(false, "libclient.so не найден")
                }
                return@launch
            }
            val cfg = loadConfig(context)
            val cmd = mutableListOf(
                bin.absolutePath,
                "-mode", "check-domains",
                "-room", candidateUrl,
                "-profile", cfg.profile,
            )
            if (cfg.insecureTls) cmd.add("-insecure-tls")
            runCatching {
                val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                val out = p.inputStream.bufferedReader().readText().trim()
                p.waitFor()
                val domLine = out.lines().firstOrNull { it.startsWith("DOMCHECK|") }
                val f = domLine?.split('|', limit = 10) ?: emptyList()
                val ok = f.getOrElse(2) { "" } == "ok"
                if (ok) {
                    val udp = f.getOrElse(4) { "0" }
                    val tcp = f.getOrElse(5) { "0" }
                    val ms = f.getOrElse(6) { "0" }
                    val summary = "✓ Гостевая ссылка работает ($ms мс, TURN: $udp UDP / $tcp TCP): $candidateUrl"
                    _state.update { it.copy(checkResult = summary) }
                    addLog("[GUEST-GEN] $summary")
                    kotlinx.coroutines.withContext(Dispatchers.Main) { onResult(true, candidateUrl) }
                } else {
                    val err = f.getOrElse(7) { out.ifEmpty { "нет ответа" } }
                    val msg = "✗ $candidateUrl — $err"
                    _state.update { it.copy(checkResult = msg) }
                    addLog("[GUEST-GEN] $msg")
                    kotlinx.coroutines.withContext(Dispatchers.Main) { onResult(false, err) }
                }
            }.onFailure { e ->
                kotlinx.coroutines.withContext(Dispatchers.Main) {
                    onResult(false, e.message ?: "ошибка проверки")
                }
            }
        }
    }

    fun generateKtalkRoom(context: Context, cfg: TunnelConfig, onGenerated: (String) -> Unit) {
        scope.launch {
            _state.update { it.copy(checkResult = "Создание новой комнаты на .ktalk.ru...") }
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            if (!bin.exists()) {
                _state.update { it.copy(checkResult = "Ошибка: libclient.so не найден") }
                return@launch
            }
            val cmd = mutableListOf(
                bin.absolutePath,
                "-mode", "gen-ktalk",
                "-room", cfg.roomUrl.trim().ifEmpty { "wrtc://n4h2vol5.ktalk.ru/brx1aoj3inyn" },
                "-profile", cfg.profile,
            )
            if (cfg.insecureTls) {
                cmd.add("-insecure-tls")
            }
            if (cfg.adBlockEnabled) {
                cmd.add("-adblock")
            }
            runCatching {
                val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                val out = p.inputStream.bufferedReader().readText().trim()
                p.waitFor()
                val okLine = out.lines().lastOrNull { it.startsWith("GEN|ok|") }
                if (okLine != null) {
                    val newRoom = okLine.removePrefix("GEN|ok|").trim()
                    addLog("[GEN-KTALK] Создана комната: $newRoom")
                    _state.update { it.copy(checkResult = "✓ Создана комната: $newRoom") }
                    kotlinx.coroutines.withContext(Dispatchers.Main) {
                        onGenerated(newRoom)
                    }
                } else {
                    val errLine = out.lines().lastOrNull { it.startsWith("GEN|error|") }?.removePrefix("GEN|error|") ?: out
                    addLog("[GEN-KTALK] $errLine")
                    _state.update { it.copy(checkResult = "✗ $errLine") }
                }
            }.onFailure { e ->
                _state.update { it.copy(checkResult = "Ошибка: ${e.message}") }
            }
        }
    }

    fun discoverKtalkDomains(context: Context, extraDomains: String, cfg: TunnelConfig) {
        if (_state.value.discoverRunning) return
        scope.launch {
            _state.update {
                it.copy(
                    discoverRunning = true,
                    discoverStatus = "Сбор доменов *.ktalk.ru (crt.sh + база)...",
                    discoverChecked = 0,
                    discoverTotal = 0,
                    discoveredDomains = emptyList(),
                )
            }
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            if (!bin.exists()) {
                _state.update { it.copy(discoverRunning = false, discoverStatus = "Ошибка: libclient.so не найден") }
                return@launch
            }
            val cmd = mutableListOf(
                bin.absolutePath,
                "-mode", "discover-ktalk",
                "-room", extraDomains.trim(),
                "-profile", cfg.profile,
            )
            if (cfg.insecureTls) {
                cmd.add("-insecure-tls")
            }
            if (cfg.adBlockEnabled) {
                cmd.add("-adblock")
            }
            runCatching {
                val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                p.inputStream.bufferedReader().forEachLine { line ->
                    when {
                        line.startsWith("FOUND|") -> {
                            val parts = line.removePrefix("FOUND|").split("|")
                            if (parts.size >= 3) {
                                val item = DiscoveredDomain(
                                    domain = parts[0],
                                    roomUrl = parts[1],
                                    ms = parts[2].toLongOrNull() ?: 0L,
                                )
                                addLog("[DISCOVER] ✓ ${item.domain} (${item.ms}ms) -> ${item.roomUrl}")
                                _state.update { st ->
                                    st.copy(discoveredDomains = st.discoveredDomains + item)
                                }
                            }
                        }
                        line.startsWith("PROGRESS|") -> {
                            val parts = line.removePrefix("PROGRESS|").split("|")
                            if (parts.size >= 2) {
                                val c = parts[0].toIntOrNull() ?: 0
                                val t = parts[1].toIntOrNull() ?: 0
                                _state.update { st ->
                                    st.copy(
                                        discoverChecked = c,
                                        discoverTotal = t,
                                        discoverStatus = "Проверка: $c / $t (найдено: ${st.discoveredDomains.size})",
                                    )
                                }
                            }
                        }
                        line.startsWith("DONE|") -> {
                            val cnt = line.removePrefix("DONE|").trim().toIntOrNull() ?: _state.value.discoveredDomains.size
                            _state.update { st ->
                                st.copy(
                                    discoverRunning = false,
                                    discoverStatus = "Готово! Найдено рабочих доменов: $cnt",
                                )
                            }
                        }
                    }
                }
                p.waitFor()
                if (_state.value.discoverRunning) {
                    _state.update { st ->
                        st.copy(
                            discoverRunning = false,
                            discoverStatus = "Готово! Найдено рабочих доменов: ${st.discoveredDomains.size}",
                        )
                    }
                }
            }.onFailure { e ->
                _state.update { it.copy(discoverRunning = false, discoverStatus = "Ошибка: ${e.message}") }
            }
        }
    }

    fun checkProtocols(
        context: Context,
        cfg: TunnelConfig,
        targetRoom: String? = null,
        selectedModes: List<String> = emptyList(),
    ) {
        if (_state.value.protocolCheckRunning) return
        val room = targetRoom?.trim()?.takeIf { it.isNotEmpty() } ?: cfg.roomUrl.trim()
        if (room.isEmpty()) {
            _state.update { it.copy(protocolCheckResult = "Ошибка: укажите ссылку на комнату (wrtc://...)") }
            return
        }
        val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
        if (!bin.exists()) {
            _state.update { it.copy(protocolCheckResult = "Ошибка: libclient.so не найден") }
            return
        }
        val modesLabel = if (selectedModes.isEmpty()) "все (ws, ws_turbo, media_video, turn_video, turn_cross, turn_tls, turn_p2p)" else selectedModes.joinToString(", ")
        _state.update {
            it.copy(
                protocolCheckRunning = true,
                protocolCheckResult = "Запуск проверки протоколов: $modesLabel...",
            )
        }
        addLog("[PROTO] Запуск проверки протоколов ($modesLabel) для $room")
        scope.launch {
            val lines = mutableListOf<String>()
            var exitCode = -1
            try {
                val cmd = mutableListOf(
                    bin.absolutePath,
                    "-mode", "check-protocols",
                    "-room", room,
                    "-password", cfg.password,
                    "-profile", cfg.profile,
                )
                if (selectedModes.isNotEmpty()) {
                    cmd.add("-wrtc-mode")
                    cmd.add(selectedModes.joinToString(","))
                }
                if (cfg.insecureTls) cmd.add("-insecure-tls")
                val p = ProcessBuilder(cmd).redirectErrorStream(true).start()
                val reader = BufferedReader(InputStreamReader(p.inputStream))
                var line: String?
                while (reader.readLine().also { line = it } != null) {
                    val l = line ?: continue
                    if (l.startsWith("PROTO|")) {
                        val f = l.split('|', limit = 5)
                        val m = f.getOrElse(1) { "" }
                        val ok = f.getOrElse(2) { "" } == "ok"
                        val ms = f.getOrElse(3) { "0" }
                        val msg = f.getOrElse(4) { "" }
                        val row = if (ok) "✓ $m (${ms}ms) • $msg" else "✗ $m (${ms}ms) • $msg"
                        lines.add(row)
                        addLog("[PROTO] $row")
                        _state.update { it.copy(protocolCheckResult = lines.joinToString("\n")) }
                    } else if (l.startsWith("PROTO_ERR|")) {
                        val errRow = "✗ Ошибка: " + l.removePrefix("PROTO_ERR|")
                        lines.add(errRow)
                        addLog("[PROTO] $errRow")
                        _state.update { it.copy(protocolCheckResult = lines.joinToString("\n")) }
                    } else if (l != "PROTO_DONE" && l.isNotBlank()) {
                        addLog("[PROTO] $l")
                    }
                }
                exitCode = p.waitFor()
            } catch (e: Exception) {
                val errRow = "✗ Ошибка: ${e.message}"
                lines.add(errRow)
                addLog("[PROTO] $errRow")
            } finally {
                _state.update {
                    it.copy(
                        protocolCheckRunning = false,
                        protocolCheckResult = if (lines.isEmpty()) "Нет ответа (exit=$exitCode)" else lines.joinToString("\n"),
                    )
                }
            }
        }
    }

    private var autoHealAttemptedInSession: Boolean = false
    private var activeConnectConfig: TunnelConfig? = null

    private fun isBrokenRoomError(raw: String): Boolean {
        val low = raw.lowercase()
        return low.contains("звонок не рабочий") ||
            low.contains("не получены turn") ||
            low.contains("no turn servers") ||
            low.contains("server:you_joined") ||
            low.contains("dion lookup") ||
            low.contains("sasl") ||
            low.contains("invalid-mechanism") ||
            low.contains("not-authorized") ||
            low.contains("bosh") ||
            low.contains("xmpp")
    }

    private fun replaceBrokenRoomWithNew(context: Context, cfg: TunnelConfig, newRoom: String): TunnelConfig {
        val updated = cfg.copy(roomUrl = newRoom, activeRoom = "")
        saveConfig(context, updated)
        val activeId = loadActiveProfileId(context)
        if (!activeId.isNullOrBlank()) {
            val profiles = loadSavedProfiles(context)
            val nextProfiles = profiles.map { p ->
                if (p.id == activeId) p.copy(config = p.config.copy(roomUrl = newRoom, activeRoom = "")) else p
            }
            saveSavedProfiles(context, nextProfiles)
        }
        return updated
    }

    fun isAutoNewRoomOnStart(context: Context): Boolean =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean("autoNewRoomOnStart", false)

    fun setAutoNewRoomOnStart(context: Context, enabled: Boolean) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putBoolean("autoNewRoomOnStart", enabled)
            .commit()
    }

    fun isTurnFlowPin(context: Context): Boolean =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean("turnFlowPin", false)

    fun setTurnFlowPin(context: Context, enabled: Boolean) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putBoolean("turnFlowPin", enabled)
            .apply()
    }

    fun start(context: Context, cfg: TunnelConfig) {
        startInternal(context, cfg, isAutoHealRetry = false, freshRoomPrepared = false)
    }

    private fun startInternal(
        context: Context,
        cfg: TunnelConfig,
        isAutoHealRetry: Boolean,
        freshRoomPrepared: Boolean = false,
    ) {
        if (!isAutoHealRetry && !freshRoomPrepared && (_state.value.status == TunnelStatus.CONNECTING || _state.value.status == TunnelStatus.CONNECTED)) {
            return
        }
        if (_state.value.pingRunning) {
            addLog("[TUNNEL] Идёт пинг-проверка — дождитесь окончания или прервите пинг перед подключением")
            return
        }
        if (!isAutoHealRetry && !freshRoomPrepared) {
            val elapsedSinceStop = System.currentTimeMillis() - lastStopTimeMs
            if (lastStopTimeMs > 0L && elapsedSinceStop < 5000L) {
                val rem = ((5000L - elapsedSinceStop + 999L) / 1000L).toInt().coerceAtLeast(1)
                _state.update { it.copy(reconnectCooldownSec = rem) }
                return
            }
            autoHealAttemptedInSession = false
        }
        if (isAutoNewRoomOnStart(context) && !isAutoHealRetry && !freshRoomPrepared) {
            val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
            val portStr = cfg.serverUdp.trim().substringAfterLast(':', "")
            val portMode = when (portStr) {
                "51821" -> "turn_direct"
                "51823" -> "turn_postgres"
                "51820" -> if (cfg.wrtcMode == "turn_direct" || cfg.wrtcMode == "turn_postgres") "media_video" else cfg.wrtcMode
                else -> resolveModeForRoom(cfg.roomUrl, cfg.wrtcMode)
            }
            if (portMode != "turn_direct" && portMode != "turn_postgres") {
                // Порт :51820 (SFU / Kontur.Talk) использует ссылку из профиля вручную
                startInternal(context, cfg.copy(wrtcMode = portMode), isAutoHealRetry = false, freshRoomPrepared = true)
                return
            }
            _state.update {
                it.copy(
                    status = TunnelStatus.CONNECTING,
                    statusText = "Подбор нового звонка...",
                    stepLabel = "Определение по порту :${portStr.ifBlank { "auto" }}",
                )
            }
            scope.launch {
                val newRoom: String? = when (portMode) {
                    "turn_direct" -> {
                        val targetCount = if (cfg.workers >= 6) 3 else 1
                        val pickedList = linkedSetOf<String>()
                        if (bin.exists()) {
                            runCatching {
                                val p = ProcessBuilder(
                                    listOf(bin.absolutePath, "-mode", "discover-dion", "-profile", cfg.profile, "-insecure-tls")
                                ).redirectErrorStream(true).start()
                                val reader = BufferedReader(InputStreamReader(p.inputStream))
                                var l: String?
                                while (reader.readLine().also { l = it } != null) {
                                    val s = l ?: continue
                                    if (s.startsWith("FOUND|dion.vc|")) {
                                        val u = s.split('|', limit = 4).getOrElse(2) { "" }.trim()
                                        if (u.startsWith("http")) {
                                            pickedList.add(u)
                                            if (pickedList.size >= targetCount) {
                                                runCatching { p.destroyForcibly() }
                                                break
                                            }
                                        }
                                    }
                                }
                                p.waitFor()
                            }
                        }
                        if (pickedList.isNotEmpty()) pickedList.joinToString(",") else null
                    }
                    "turn_postgres" -> generateJitsiTurnPack(cfg.workers)
                    else -> null
                }
                val nextCfg = if (!newRoom.isNullOrBlank()) {
                    addLog("[AUTO-ROOM] Порт :${portStr.ifBlank { "auto" }} ($portMode) -> новый звонок: $newRoom")
                    replaceBrokenRoomWithNew(context, cfg.copy(wrtcMode = portMode), newRoom)
                } else {
                    addLog("[AUTO-ROOM] Не удалось подобрать новый звонок, используем текущий")
                    cfg.copy(wrtcMode = portMode)
                }
                startInternal(context, nextCfg, isAutoHealRetry = false, freshRoomPrepared = true)
            }
            return
        }
        activeConnectConfig = cfg
        saveConfig(context, cfg)
        val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
        if (!bin.exists()) {
            _state.update { it.copy(status = TunnelStatus.ERROR, statusText = "libclient.so не найден") }
            return
        }
        val activeOrRoom = cfg.activeRoom.trim().takeIf { it.isNotEmpty() } ?: cfg.roomUrl.trim()
        val effectiveWrtcMode = resolveModeForRoom(activeOrRoom, cfg.wrtcMode)
        if (activeOrRoom.isBlank()) {
            addLog("[ERR] Не указана ссылка звонка")
            _state.update {
                it.copy(
                    status = TunnelStatus.ERROR,
                    statusText = "Укажите ссылку звонка",
                    stepLabel = "Создайте или вставьте ссылку в Профиле",
                )
            }
            return
        }
        var targetAddr = ""
        if (effectiveWrtcMode == "turn_direct" || effectiveWrtcMode == "turn_postgres") {
            val defaultPort = if (effectiveWrtcMode == "turn_postgres") "51823" else "51821"
            val srvHost = loadServerConfig(context).sshHost.trim()
            targetAddr = cfg.serverUdp.trim().ifBlank {
                if (srvHost.isNotBlank()) "$srvHost:$defaultPort" else ""
            }
            if (effectiveWrtcMode == "turn_postgres" && targetAddr.endsWith(":51821")) {
                targetAddr = targetAddr.removeSuffix(":51821") + ":51823"
            }
            if (targetAddr.isBlank()) {
                addLog("[ERR] Укажите VPS адрес (например 203.0.113.10:$defaultPort) в Профиле или IP во вкладке Сервер")
                _state.update {
                    it.copy(
                        status = TunnelStatus.ERROR,
                        statusText = "Укажите IP:порт VPS",
                        stepLabel = "Проверьте адрес сервера в Профиле",
                    )
                }
                return
            }
        }

        _state.update {
            it.copy(
                status = TunnelStatus.CONNECTING,
                statusText = "Подключение к комнате...",
                currentStep = 1,
                stepLabel = "1/5 Подключение к комнате...",
                tunIp = "",
                mtu = 0,
                txBytes = 0,
                rxBytes = 0,
                txSpeedBps = 0,
                rxSpeedBps = 0,
                txPackets = 0,
                rxPackets = 0,
                activeWorkers = 0,
                totalWorkers = 0,
                workerStats = emptyList(),
                videoWarmedUp = false,
                fallbackActive = false,
                logs = emptyList(),
            )
        }

        val myGen = ++sessionGen
        context.startForegroundService(Intent(context, WrtcVpnService::class.java))

        scope.launch {
            val sockName = TunFdBridge.newSocketName()
            val rawDevId = Settings.Secure.getString(context.contentResolver, Settings.Secure.ANDROID_ID) ?: "android"
            val devModel = "${android.os.Build.MANUFACTURER} ${android.os.Build.MODEL}".trim().replace("|", " ")
            val devId = "$rawDevId|$devModel"
            val cmd = mutableListOf(
                bin.absolutePath,
                "-mode", "rawtun",
                "-room", activeOrRoom,
                "-password", cfg.password,
                "-wrtc-mode", effectiveWrtcMode,
                "-profile", cfg.profile,
                "-bwe", cfg.bweMode,
                "-workers", (if (cfg.wrtcMode == "split_video" || cfg.wrtcMode == "split_ws") 2 else if (effectiveWrtcMode == "turn_direct" || effectiveWrtcMode == "turn_postgres" || effectiveWrtcMode == "tcp_direct") cfg.workers.coerceIn(1, 36) else cfg.workers.coerceIn(1, 12)).toString(),
                "-device-id", devId,
                "-tun-fd-sock", TunFdBridge.goSockPath(sockName),
            )
            if (cfg.devicePass.isNotBlank()) {
                cmd.add("-device-pass")
                cmd.add(cfg.devicePass)
            }
            if (cfg.useTurn) {
                cmd.add("-turn")
                cmd.add("-turn-proto")
                cmd.add(cfg.turnProto)
            }
            if (cfg.insecureTls) {
                cmd.add("-insecure-tls")
            }
            if (cfg.adBlockEnabled) {
                cmd.add("-adblock")
            }
            if (effectiveWrtcMode == "turn_direct" || effectiveWrtcMode == "turn_postgres") {
                cmd.add("-server-udp")
                cmd.add(targetAddr)
                if (!cfg.useTurn) {
                    cmd.add("-turn-proto")
                    cmd.add(cfg.turnProto)
                }
            }
            cmd.add("-turn-balance=${cfg.turnBalance}")
            if (isTurnFlowPin(context)) {
                cmd.add("-turn-flow-pin=true")
            }
            addLog("[CORE] Starting libclient.so (${cfg.wrtcMode}, ${cfg.profile}, workers=${cfg.workers.coerceIn(1, 36)}, turn=${cfg.useTurn})")

            try {
                val proc = ProcessBuilder(cmd).redirectErrorStream(true).start()
                process = proc
                val reader = BufferedReader(InputStreamReader(proc.inputStream))
                var line: String?
                while (reader.readLine().also { line = it } != null) {
                    val l = line ?: continue
                    handleCoreLine(context, sockName, l, myGen)
                }
                val code = proc.waitFor()
                addLog("[CORE] exited with code $code")
            } catch (e: Exception) {
                addLog("[CORE] error: ${e.message}")
                if (sessionGen == myGen) {
                    _state.update { it.copy(status = TunnelStatus.ERROR, statusText = e.message ?: "Ошибка") }
                }
            } finally {
                if (sessionGen == myGen) {
                    process = null
                    WrtcVpnService.instance?.stopVpn()
                    context.stopService(Intent(context, WrtcVpnService::class.java))
                    if (_state.value.status != TunnelStatus.ERROR) {
                        _state.update { it.copy(status = TunnelStatus.DISCONNECTED, statusText = "Отключено") }
                    }
                }
            }
        }
    }

    private fun handleCoreLine(context: Context, sockName: String, line: String, myGen: Long) {
        when {
            line.startsWith("STEP|") -> {
                val step = line.removePrefix("STEP|").trim()
                addLog("[STEP] $step")
                WrtcVpnService.updateStatus(step)
                val stepIdx = when {
                    step.startsWith("1/5") || step.startsWith("2/5") -> 1
                    step.startsWith("3/5") -> 2
                    step.startsWith("4/5") || step.startsWith("4.5/5") -> 3
                    step.startsWith("5/5") -> 4
                    else -> _state.value.currentStep.coerceAtLeast(1)
                }
                if (sessionGen == myGen) {
                    _state.update { s ->
                        s.copy(
                            currentStep = stepIdx,
                            stepLabel = step,
                            statusText = if (s.status == TunnelStatus.CONNECTING) step else s.statusText,
                        )
                    }
                }
            }
            line.startsWith("RAWCONF|") -> {
                val parts = line.split('|')
                if (parts.size >= 4) {
                    val ip = parts[1]
                    val dns = parts[2]
                    val mtu = parts[3].toIntOrNull() ?: 1260
                    addLog("[TUN] Establishing VPN ip=$ip mtu=$mtu dns=$dns")
                    scope.launch {
                        if (sessionGen != myGen) return@launch
                        var svc = WrtcVpnService.instance
                        var tries = 0
                        while (svc == null && tries < 40 && sessionGen == myGen) {
                            if (tries == 5) {
                                runCatching {
                                    context.startForegroundService(Intent(context, WrtcVpnService::class.java))
                                }
                            }
                            delay(100)
                            svc = WrtcVpnService.instance
                            tries++
                        }
                        if (sessionGen != myGen) return@launch
                        if (svc == null) {
                            addLog("[TUN] WrtcVpnService not ready")
                            stop(context)
                            return@launch
                        }
                        runCatching {
                            val effectiveDns = loadConfig(context).customDns.trim().ifBlank { dns }
                            val pfd = svc.establish(ip, effectiveDns, mtu)
                            if (sessionGen != myGen) {
                                runCatching { pfd.close() }
                                svc.stopVpn()
                                return@launch
                            }
                            TunFdBridge.sendOnce(sockName, pfd)
                            _state.update {
                                it.copy(
                                    status = TunnelStatus.CONNECTED,
                                    statusText = "Подключено",
                                    currentStep = 5,
                                    stepLabel = "Туннель активен ($ip)",
                                    tunIp = ip,
                                    mtu = mtu,
                                )
                            }
                        }.onFailure { e ->
                            addLog("[TUN] establish/send failed: ${e.message}")
                            stop(context)
                        }
                    }
                }
            }
            line.startsWith("STATS|") -> {
                val p = line.split('|')
                if (p.size >= 7) {
                    _state.update {
                        val newTx = p[1].toLongOrNull() ?: it.txBytes
                        val newRx = p[2].toLongOrNull() ?: it.rxBytes
                        it.copy(
                            txBytes = newTx,
                            rxBytes = newRx,
                            txSpeedBps = (newTx - it.txBytes).coerceAtLeast(0L),
                            rxSpeedBps = (newRx - it.rxBytes).coerceAtLeast(0L),
                            txPackets = p[3].toLongOrNull() ?: it.txPackets,
                            rxPackets = p[4].toLongOrNull() ?: it.rxPackets,
                            videoWarmedUp = p[5] == "true",
                            fallbackActive = p[6] == "true",
                        )
                    }
                }
            }
            line.startsWith("WORKERS|") -> {
                val cur = _state.value
                val nowMs = System.currentTimeMillis()
                if (cur.status == TunnelStatus.CONNECTED && nowMs - lastNotifUpdateMs >= 3000L) {
                    lastNotifUpdateMs = nowMs
                    val totalBytes = cur.rxBytes + cur.txBytes
                    val wInfo = if (cur.totalWorkers > 0) " • Ворк: ${cur.activeWorkers}/${cur.totalWorkers}" else ""
                    val shortText = "↓ ${fmtBytesShort(cur.rxSpeedBps)}/с  ↑ ${fmtBytesShort(cur.txSpeedBps)}/с • Всего: ${fmtBytesShort(totalBytes)}$wInfo"
                    val bigText = buildString {
                        append("↓ ${fmtBytesShort(cur.rxSpeedBps)}/с   ↑ ${fmtBytesShort(cur.txSpeedBps)}/с\n")
                        append("Скушано: ${fmtBytesShort(totalBytes)} (↓ ${fmtBytesShort(cur.rxBytes)} / ↑ ${fmtBytesShort(cur.txBytes)})")
                        if (cur.totalWorkers > 0) {
                            append("\nВоркеры: ${cur.activeWorkers}/${cur.totalWorkers}")
                        }
                    }
                    WrtcVpnService.updateStatus(shortText, bigText)
                }
                val p = line.split('|', limit = 3)
                if (p.size >= 3) {
                    val counts = p[1].split('/')
                    val active = counts.getOrNull(0)?.toIntOrNull() ?: 0
                    val total = counts.getOrNull(1)?.toIntOrNull() ?: 0
                    val list = if (p[2].isBlank()) emptyList() else p[2].split(';').mapNotNull { item ->
                        val f = item.split(':')
                        if (f.size >= 4) {
                            WorkerStatUi(
                                id = f[0].toIntOrNull() ?: return@mapNotNull null,
                                active = f[1] == "1",
                                txBytes = f[2].toLongOrNull() ?: 0L,
                                rxBytes = f[3].toLongOrNull() ?: 0L,
                            )
                        } else null
                    }
                    _state.update {
                        it.copy(
                            activeWorkers = active,
                            totalWorkers = total,
                            workerStats = list,
                        )
                    }
                }
            }
            line.startsWith("STATE|error|") -> {
                val rawMsg = line.removePrefix("STATE|error|")
                val curCfg = activeConnectConfig
                if (sessionGen == myGen && !autoHealAttemptedInSession && curCfg != null && isBrokenRoomError(rawMsg)) {
                    autoHealAttemptedInSession = true
                    ++sessionGen // Detach old process finally block
                    runCatching { process?.destroyForcibly() }
                    process = null
                    addLog("[AUTO-HEAL] Ссылка не валидна — заменяю на рабочий звонок...")
                    _state.update {
                        it.copy(
                            status = TunnelStatus.CONNECTING,
                            statusText = "Звонок не работает — ищем замену...",
                            currentStep = 1,
                            stepLabel = "Автозамена нерабочего звонка...",
                        )
                    }
                    WrtcVpnService.updateStatus("Подбор рабочего звонка...")
                    scope.launch {
                        val effectiveMode = resolveModeForRoom(curCfg.roomUrl, curCfg.wrtcMode)
                        val newRoom: String? = when {
                            effectiveMode == "turn_direct" || curCfg.roomUrl.contains("dion.vc", ignoreCase = true) -> {
                                val bin = File(context.applicationInfo.nativeLibraryDir, "libclient.so")
                                var picked: String? = null
                                if (bin.exists()) {
                                    runCatching {
                                        val p = ProcessBuilder(
                                            listOf(bin.absolutePath, "-mode", "discover-dion", "-profile", curCfg.profile, "-insecure-tls")
                                        ).redirectErrorStream(true).start()
                                        val reader = BufferedReader(InputStreamReader(p.inputStream))
                                        var l: String?
                                        while (reader.readLine().also { l = it } != null) {
                                            val s = l ?: continue
                                            if (s.startsWith("FOUND|dion.vc|")) {
                                                val u = s.split('|', limit = 4).getOrElse(2) { "" }.trim()
                                                if (u.startsWith("http")) {
                                                    picked = u
                                                    runCatching { p.destroyForcibly() }
                                                    break
                                                }
                                            }
                                        }
                                        p.waitFor()
                                    }
                                }
                                picked
                            }
                            effectiveMode == "turn_postgres" || isJitsiTurnUrl(curCfg.roomUrl) -> {
                                generateJitsiTurnPack(curCfg.workers)
                            }
                            else -> {
                                val hex = (1..12).map { "0123456789abcdef".random() }.joinToString("")
                                "wrtc://n4h2vol5.ktalk.ru/$hex"
                            }
                        }
                        if (!newRoom.isNullOrBlank()) {
                            addLog("[AUTO-HEAL] Ссылка не валидна, заменена на: $newRoom")
                            val updated = replaceBrokenRoomWithNew(context, curCfg, newRoom)
                            lastStopTimeMs = 0L
                            startInternal(context, updated, isAutoHealRetry = true)
                        } else {
                            val friendly = humanizeError(rawMsg)
                            addLog("[AUTO-HEAL] Замену найти не удалось: $rawMsg")
                            WrtcVpnService.instance?.stopVpn()
                            context.stopService(Intent(context, WrtcVpnService::class.java))
                            _state.update {
                                it.copy(
                                    status = TunnelStatus.ERROR,
                                    statusText = friendly,
                                    stepLabel = "Не удалось подобрать рабочий звонок",
                                )
                            }
                        }
                    }
                    return
                }
                val friendly = humanizeError(rawMsg)
                addLog("[ERR] $friendly ($rawMsg)")
                WrtcVpnService.updateStatus("Ошибка: $friendly")
                val sub = if (friendly != rawMsg || rawMsg.length > 80) "Подробности во вкладке Логи" else "Проверьте настройки или ссылку"
                _state.update { it.copy(status = TunnelStatus.ERROR, statusText = friendly, stepLabel = sub) }
            }
            else -> addLog(line)
        }
    }

    fun humanizeError(raw: String): String {
        val low = raw.lowercase()
        return when {
            low.contains("sasl") || low.contains("invalid-mechanism") || low.contains("not-authorized") ->
                "Ошибка авторизации звонка (XMPP SASL)"
            low.contains("звонок не рабочий") || low.contains("не получены turn") || low.contains("no turn servers") ->
                "Звонок не рабочий — замените ссылку или сервис"
            low.contains("decrypt") || low.contains("bad mac") || low.contains("wrong password") ||
                low.contains("invalid password") || low.contains("неверный пароль") ->
                "Пароль неверный или ключ не подходит"
            low.contains("connection refused") || low.contains("no route to host") ||
                low.contains("network is unreachable") || low.contains("dial udp") ->
                "Хост недоступен — проверьте IP:порт сервера"
            low.contains("auth timeout") ||
                (low.contains("turn") && (low.contains("timeout") || low.contains("allocate") || low.contains("failed"))) ->
                "TURN не работает в вашей сети (смените транспорт или метод)"
            low.contains("bosh") || low.contains("xmpp") || low.contains("no such host") ||
                low.contains("i/o timeout") || low.contains("tls:") || low.contains("context deadline") ||
                low.contains("dion") || low.contains("ktalk") || low.contains("postgrespro") ->
                "Сервер звонков в вашей сети не работает"
            else -> {
                val cleaned = raw
                    .replace(Regex("<[^>]*>"), " ")
                    .replace(Regex("\\s+"), " ")
                    .trim()
                if (cleaned.length > 80) cleaned.take(77).trimEnd() + "..." else cleaned.ifEmpty { "Ошибка подключения" }
            }
        }
    }

    fun notifyNetworkChanged() {
        val proc = process ?: return
        if (_state.value.status != TunnelStatus.CONNECTED && _state.value.status != TunnelStatus.CONNECTING) return
        addLog("[NET] Смена сети (Wi-Fi/LTE) — переподключение TURN-релеев...")
        scope.launch {
            runCatching {
                proc.outputStream.write("REBIND\n".toByteArray())
                proc.outputStream.flush()
            }
        }
    }

    fun stop(context: Context) {
        val stopGen = ++sessionGen
        val proc = process
        process = null
        lastStopTimeMs = System.currentTimeMillis()
        cooldownJob?.cancel()
        cooldownJob = scope.launch {
            for (sec in 5 downTo 1) {
                _state.update { it.copy(reconnectCooldownSec = sec) }
                delay(1000)
            }
            _state.update { it.copy(reconnectCooldownSec = 0) }
        }
        WrtcVpnService.instance?.stopVpn()
        context.stopService(Intent(context, WrtcVpnService::class.java))
        _state.update {
            it.copy(
                status = TunnelStatus.DISCONNECTED,
                statusText = "Отключено",
                currentStep = 0,
                stepLabel = "",
                tunIp = "",
                txSpeedBps = 0,
                rxSpeedBps = 0,
                activeWorkers = 0,
                totalWorkers = 0,
                workerStats = emptyList(),
            )
        }

        scope.launch {
            if (proc != null) {
                runCatching {
                    proc.outputStream.write("STOP\n".toByteArray())
                    proc.outputStream.flush()
                }
                delay(200)
                if (proc.isAlive) {
                    runCatching { proc.destroy() }
                    delay(150)
                }
                if (proc.isAlive) {
                    runCatching { proc.destroyForcibly() }
                }
            }
            if (sessionGen == stopGen) {
                WrtcVpnService.instance?.stopVpn()
                context.stopService(Intent(context, WrtcVpnService::class.java))
            }
        }
    }
}
