package com.wrtctun.client

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.IpPrefix
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.os.PowerManager
import java.net.Inet4Address
import java.net.InetAddress
import java.util.concurrent.Callable
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

class WrtcVpnService : VpnService() {
    @Volatile
    private var tunFd: ParcelFileDescriptor? = null

    @Volatile
    private var wakeLock: PowerManager.WakeLock? = null

    @Volatile
    private var netCallback: ConnectivityManager.NetworkCallback? = null

    @Volatile
    private var lastNetHandle: Long = -1L

    @Volatile
    private var dozeReceiver: BroadcastReceiver? = null

    override fun onCreate() {
        super.onCreate()
        instance = this
        ensureChannel()
        runCatching { startForeground(NOTIF_ID, buildNotification("Подключение...")) }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        runCatching { startForeground(NOTIF_ID, buildNotification("Подключение к SFU...")) }
        if (intent?.action == ACTION_STOP) {
            TunnelManager.stop(this)
            stopVpn()
            return START_NOT_STICKY
        }
        return START_STICKY
    }

    override fun onRevoke() {
        TunnelManager.stop(this)
        stopVpn()
    }

    override fun onDestroy() {
        closeTun()
        removeForegroundAndNotification()
        instance = null
        super.onDestroy()
    }

    fun establish(ip: String, dnsCsv: String, mtu: Int): ParcelFileDescriptor {
        if (prepare(this) != null) {
            error("VPN permission not granted")
        }
        val cfg = TunnelManager.loadConfig(this)
        val builder = Builder()
            .setSession("WrtcTun-VP8")
            .setMtu(mtu)
            .addAddress(ip, 32)

        val excludedCidrs = collectExcludedCidrs(cfg)
        val appPackages = cfg.excludedApps
            .split(',', '\n', ';', ' ')
            .map { it.trim() }
            .filter { it.isNotEmpty() }

        if (cfg.appsWhitelistMode) {
            // Whitelist mode: ONLY selected apps go through VPN; our own app (and libclient.so)
            // is never added to allowed apps so the bypass core stays on the physical network.
            val allowedApps = appPackages.filter { it != packageName }.distinct()
            if (allowedApps.isNotEmpty()) {
                allowedApps.forEach { pkg -> runCatching { builder.addAllowedApplication(pkg) } }
            } else {
                runCatching { builder.addDisallowedApplication(packageName) }
            }
        } else {
            // Blacklist mode: exclude our own app UID (and child libclient.so) to prevent routing loops
            runCatching { builder.addDisallowedApplication(packageName) }
            if (cfg.excludeRuPack) {
                RU_APPS.forEach { pkg -> runCatching { builder.addDisallowedApplication(pkg) } }
            }
            appPackages.forEach { pkg -> runCatching { builder.addDisallowedApplication(pkg) } }
        }
        applyRoutesWithExclusions(builder, excludedCidrs)

        val effectiveDns = if (dnsCsv.isBlank() && cfg.secureDns) "1.1.1.1,8.8.8.8" else dnsCsv
        effectiveDns.split(',')
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .forEach { dns -> runCatching { builder.addDnsServer(dns) } }

        closeTun()
        val pfd = builder.establish() ?: error("VpnService.Builder.establish() returned null")
        tunFd = pfd
        acquireWakeLock(15_000L)
        registerNetworkMonitor()
        registerDozeMonitor()
        val exInfo = if (excludedCidrs.isNotEmpty()) " • Искл: ${excludedCidrs.size}" else ""
        updateNotification("Активен • VP8 SFU ($ip)$exInfo")
        return pfd
    }

    private fun collectExcludedCidrs(cfg: TunnelConfig): List<Pair<Long, Int>> {
        val cidrs = LinkedHashSet<Pair<Long, Int>>()
        if (cfg.excludeRuPack) {
            RU_CIDRS.forEach { parseCidr(it)?.let(cidrs::add) }
            RuBlocklistManager.loadCachedCidrs(this).forEach { parseCidr(it)?.let(cidrs::add) }
            RuBlocklistManager.ensureCidrsCachedAsync(this)
            RuBlocklistManager.autoSyncInBackground(this)
        }
        val hostsToResolve = LinkedHashSet<String>()
        cfg.excludedDomains
            .split(',', '\n', ';', ' ')
            .map { it.trim().lowercase() }
            .filter { it.isNotEmpty() }
            .forEach { raw ->
                parseCidr(raw)?.let { cidrs.add(it); return@forEach }
                if (Regex("""^\d{1,3}(\.\d{1,3}){3}$""").matches(raw)) {
                    parseCidr("$raw/32")?.let { cidrs.add(it); return@forEach }
                }
                val isWildcard = raw.startsWith("*.") || raw.startsWith(".")
                val clean = raw.removePrefix("*.").removePrefix(".")
                val dotCount = clean.count { it == '.' }
                if (dotCount >= 1) {
                    hostsToResolve.add(clean)
                    if (isWildcard && dotCount == 1) {
                        hostsToResolve.add("www.$clean")
                        hostsToResolve.add("api.$clean")
                    }
                }
            }
        if (hostsToResolve.isNotEmpty()) {
            val pool = Executors.newFixedThreadPool(6)
            try {
                val tasks = hostsToResolve.take(64).map { host ->
                    Callable {
                        runCatching {
                            InetAddress.getAllByName(host)
                                .filterIsInstance<Inet4Address>()
                                .map { addr ->
                                    val ipLong = ipv4ToLong(addr.address) and 0xFFFFFF00L
                                    ipLong to 24
                                }
                        }.getOrDefault(emptyList())
                    }
                }
                val futures = pool.invokeAll(tasks, 1200, TimeUnit.MILLISECONDS)
                futures.forEach { f ->
                    if (f.isDone && !f.isCancelled) {
                        runCatching { f.get() }.getOrNull()?.forEach { cidrs.add(it) }
                    }
                }
            } catch (_: Exception) {
            } finally {
                pool.shutdownNow()
            }
        }
        return cidrs.toList()
    }

    private fun applyRoutesWithExclusions(builder: Builder, excludedCidrs: List<Pair<Long, Int>>) {
        if (excludedCidrs.isEmpty()) {
            builder.addRoute("0.0.0.0", 0)
            return
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            builder.addRoute("0.0.0.0", 0)
            excludedCidrs.forEach { (ipLong, prefix) ->
                runCatching {
                    val addr = InetAddress.getByAddress(longToIpv4(ipLong))
                    builder.excludeRoute(IpPrefix(addr, prefix))
                }
            }
            return
        }
        // Fallback for Android 9-12: subtract excluded CIDRs from 0.0.0.0/0
        val allowed = subtractCidrsFromAll(excludedCidrs)
        allowed.forEach { (ipLong, prefix) ->
            runCatching {
                val ipStr = "${(ipLong ushr 24) and 0xFF}.${(ipLong ushr 16) and 0xFF}.${(ipLong ushr 8) and 0xFF}.${ipLong and 0xFF}"
                builder.addRoute(ipStr, prefix)
            }
        }
    }

    private fun subtractCidrsFromAll(excluded: List<Pair<Long, Int>>): List<Pair<Long, Int>> {
        val blocked = excluded.map { (ip, p) ->
            val mask = if (p == 0) 0L else (0xFFFFFFFFL shl (32 - p)) and 0xFFFFFFFFL
            val start = ip and mask
            val end = start + ((1L shl (32 - p)) - 1L)
            start to end
        }.sortedBy { it.first }

        val merged = mutableListOf<Pair<Long, Long>>()
        for (r in blocked) {
            if (merged.isEmpty() || r.first > merged.last().second + 1L) {
                merged.add(r)
            } else {
                val last = merged.removeAt(merged.lastIndex)
                merged.add(last.first to maxOf(last.second, r.second))
            }
        }

        val allowedRanges = mutableListOf<Pair<Long, Long>>()
        var cursor = 0L
        val maxIp = 0xFFFFFFFFL
        for ((bStart, bEnd) in merged) {
            if (cursor < bStart) {
                allowedRanges.add(cursor to (bStart - 1L))
            }
            cursor = maxOf(cursor, bEnd + 1L)
        }
        if (cursor <= maxIp) {
            allowedRanges.add(cursor to maxIp)
        }

        val result = mutableListOf<Pair<Long, Int>>()
        for ((rStart, rEnd) in allowedRanges) {
            var cur = rStart
            while (cur <= rEnd) {
                var maxSizeLog = 32
                while (maxSizeLog > 0) {
                    val block = 1L shl maxSizeLog
                    if ((cur and (block - 1L)) == 0L && cur + block - 1L <= rEnd) break
                    maxSizeLog--
                }
                result.add(cur to (32 - maxSizeLog))
                cur += (1L shl maxSizeLog)
            }
        }
        return result
    }

    private fun parseCidr(cidr: String): Pair<Long, Int>? {
        val parts = cidr.trim().split('/')
        if (parts.size != 2) return null
        val prefix = parts[1].toIntOrNull()?.coerceIn(0, 32) ?: return null
        val octets = parts[0].split('.').mapNotNull { it.toIntOrNull() }
        if (octets.size != 4) return null
        val ip = ((octets[0].toLong() and 0xFF) shl 24) or
            ((octets[1].toLong() and 0xFF) shl 16) or
            ((octets[2].toLong() and 0xFF) shl 8) or
            (octets[3].toLong() and 0xFF)
        return ip to prefix
    }

    private fun ipv4ToLong(bytes: ByteArray): Long =
        ((bytes[0].toLong() and 0xFF) shl 24) or
            ((bytes[1].toLong() and 0xFF) shl 16) or
            ((bytes[2].toLong() and 0xFF) shl 8) or
            (bytes[3].toLong() and 0xFF)

    private fun longToIpv4(ip: Long): ByteArray = byteArrayOf(
        ((ip ushr 24) and 0xFF).toByte(),
        ((ip ushr 16) and 0xFF).toByte(),
        ((ip ushr 8) and 0xFF).toByte(),
        (ip and 0xFF).toByte(),
    )

    fun closeTun() {
        unregisterNetworkMonitor()
        unregisterDozeMonitor()
        releaseWakeLock()
        runCatching { tunFd?.close() }
        tunFd = null
    }

    private fun acquireWakeLock(timeoutMs: Long = 10_000L) {
        runCatching {
            val pm = getSystemService(PowerManager::class.java) ?: return
            if (wakeLock == null) {
                wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "WrtcTun:VpnWakeLock").apply {
                    setReferenceCounted(false)
                }
            }
            wakeLock?.acquire(timeoutMs)
        }
    }

    private fun registerDozeMonitor() {
        unregisterDozeMonitor()
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.M) return
        runCatching {
            val filter = IntentFilter(PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED)
            val rx = object : BroadcastReceiver() {
                override fun onReceive(context: Context?, intent: Intent?) {
                    val pm = getSystemService(PowerManager::class.java) ?: return
                    if (!pm.isDeviceIdleMode) {
                        acquireWakeLock(5_000L)
                    }
                }
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                registerReceiver(rx, filter, RECEIVER_NOT_EXPORTED)
            } else {
                registerReceiver(rx, filter)
            }
            dozeReceiver = rx
        }
    }

    private fun unregisterDozeMonitor() {
        runCatching {
            val rx = dozeReceiver ?: return
            unregisterReceiver(rx)
        }
        dozeReceiver = null
    }

    private fun releaseWakeLock() {
        runCatching {
            if (wakeLock?.isHeld == true) wakeLock?.release()
        }
        wakeLock = null
    }

    private fun registerNetworkMonitor() {
        unregisterNetworkMonitor()
        runCatching {
            val cm = getSystemService(ConnectivityManager::class.java) ?: return
            lastNetHandle = cm.activeNetwork?.networkHandle ?: -1L
            val req = NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                .build()
            val cb = object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    val h = network.networkHandle
                    if (lastNetHandle != -1L && h != lastNetHandle) {
                        lastNetHandle = h
                        acquireWakeLock(8_000L)
                        TunnelManager.notifyNetworkChanged()
                    } else if (lastNetHandle == -1L) {
                        lastNetHandle = h
                    }
                }
            }
            cm.registerNetworkCallback(req, cb)
            netCallback = cb
        }
    }

    private fun unregisterNetworkMonitor() {
        runCatching {
            val cb = netCallback ?: return
            getSystemService(ConnectivityManager::class.java)?.unregisterNetworkCallback(cb)
        }
        netCallback = null
        lastNetHandle = -1L
    }

    fun stopVpn() {
        closeTun()
        removeForegroundAndNotification()
        stopSelf()
    }

    private fun removeForegroundAndNotification() {
        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
                stopForeground(STOP_FOREGROUND_REMOVE)
            } else {
                @Suppress("DEPRECATION")
                stopForeground(true)
            }
        }
        runCatching {
            getSystemService(NotificationManager::class.java)?.cancel(NOTIF_ID)
        }
    }

    private fun ensureChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(NotificationManager::class.java)
            val ch = NotificationChannel(CHANNEL_ID, "WrtcTun VPN", NotificationManager.IMPORTANCE_LOW)
            nm.createNotificationChannel(ch)
        }
    }

    private fun updateNotification(text: String, bigText: String? = null) {
        val nm = getSystemService(NotificationManager::class.java)
        nm.notify(NOTIF_ID, buildNotification(text, bigText))
    }

    private fun buildNotification(text: String, bigText: String? = null): Notification {
        val pi = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val stopIntent = Intent(this, WrtcVpnService::class.java).apply { action = ACTION_STOP }
        val stopPi = PendingIntent.getService(
            this,
            1,
            stopIntent,
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val stopAction = Notification.Action.Builder(
            android.R.drawable.ic_menu_close_clear_cancel,
            "Отключить",
            stopPi,
        ).build()

        val builder = Notification.Builder(this, CHANNEL_ID)
            .setContentTitle("WrtcTun • Активен")
            .setContentText(text)
            .setSmallIcon(android.R.drawable.ic_lock_lock)
            .setOnlyAlertOnce(true)
            .setContentIntent(pi)
            .setOngoing(true)
            .addAction(stopAction)

        if (!bigText.isNullOrBlank()) {
            builder.setStyle(Notification.BigTextStyle().bigText(bigText))
        }
        return builder.build()
    }

    companion object {
        const val ACTION_STOP = "com.wrtctun.client.ACTION_STOP"
        private const val CHANNEL_ID = "wrtctun_vpn"
        private const val NOTIF_ID = 101

        @Volatile
        var instance: WrtcVpnService? = null

        fun updateStatus(text: String, bigText: String? = null) {
            runCatching { instance?.updateNotification(text, bigText) }
        }

        private val RU_APPS = listOf(
            "ru.sberbankmobile",
            "com.idamob.tinkoff.android",
            "ru.alfabank.mobile.android",
            "ru.vtb24.mobilebanking.android",
            "ru.rostel",
            "com.vkontakte.android",
            "ru.yandex.searchplugin",
            "ru.yandex.taxi",
            "ru.yandex.yandexmaps",
            "ru.ozon.app.android",
            "com.wildberries.ru",
            "com.avito.android",
            "ru.oneme.app",
            "ru.kinopoisk",
            "ru.rutube.app",
            "ru.dublgis.dgismobile",
        )

        private val RU_CIDRS = listOf(
            // Local / LAN
            "10.0.0.0/8",
            "172.16.0.0/12",
            "192.168.0.0/16",
            // Yandex
            "5.45.192.0/18",
            "5.255.192.0/18",
            "77.88.0.0/18",
            "87.250.224.0/19",
            "93.158.134.0/23",
            "95.108.128.0/17",
            "178.154.128.0/17",
            "213.180.192.0/19",
            // VK / Mail.ru / OK
            "87.240.128.0/18",
            "94.100.176.0/20",
            "95.163.0.0/16",
            "95.213.0.0/18",
            "128.140.168.0/21",
            "185.16.148.0/22",
            "195.211.20.0/22",
            "217.69.128.0/20",
            // Sber / T-Bank / Alfa / VTB / Gosuslugi
            "109.207.0.0/20",
            "185.157.96.0/22",
            "185.170.2.0/24",
            "194.186.207.0/24",
            "195.208.0.0/16",
            "178.130.128.0/17",
            "91.194.226.0/23",
            // Ozon / Wildberries / Avito / Kontur
            "185.73.192.0/22",
            "185.146.156.0/22",
            "185.89.12.0/22",
            "89.169.0.0/16",
        )
    }
}
