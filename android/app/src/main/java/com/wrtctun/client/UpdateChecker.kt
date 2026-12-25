package com.wrtctun.client

import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.core.content.FileProvider
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.net.HttpURLConnection
import java.net.URL

data class AppUpdateInfo(
    val tagName: String,
    val versionName: String,
    val releaseNotes: String,
    val apkUrl: String,
    val apkName: String,
    val htmlUrl: String,
)

object UpdateChecker {
    const val GITHUB_OWNER = "VSd223"
    const val GITHUB_REPO = "WrtcTun"
    const val GITHUB_URL = "https://github.com/$GITHUB_OWNER/$GITHUB_REPO"
    private const val LATEST_API = "https://api.github.com/repos/$GITHUB_OWNER/$GITHUB_REPO/releases/latest"

    fun isNewerVersion(remoteRaw: String, currentRaw: String): Boolean {
        val rParts = remoteRaw.trim().removePrefix("v").removePrefix("V")
            .split(".", "-", "_").mapNotNull { it.toIntOrNull() }
        val cParts = currentRaw.trim().removePrefix("v").removePrefix("V")
            .split(".", "-", "_").mapNotNull { it.toIntOrNull() }
        val maxLen = maxOf(rParts.size, cParts.size)
        for (i in 0 until maxLen) {
            val r = rParts.getOrElse(i) { 0 }
            val c = cParts.getOrElse(i) { 0 }
            if (r > c) return true
            if (r < c) return false
        }
        return false
    }

    suspend fun checkForUpdate(): AppUpdateInfo? = withContext(Dispatchers.IO) {
        runCatching {
            val conn = (URL(LATEST_API).openConnection() as HttpURLConnection).apply {
                connectTimeout = 7000
                readTimeout = 7000
                setRequestProperty("Accept", "application/vnd.github+json")
                setRequestProperty("User-Agent", "WrtcTun-Android/${BuildConfig.VERSION_NAME}")
            }
            try {
                if (conn.responseCode !in 200..299) return@withContext null
                val body = conn.inputStream.bufferedReader().readText()
                val obj = JSONObject(body)
                val tag = obj.optString("tag_name", "").trim()
                val ver = tag.removePrefix("v").removePrefix("V")
                if (ver.isBlank() || !isNewerVersion(ver, BuildConfig.VERSION_NAME)) {
                    return@withContext null
                }
                val notes = obj.optString("body", "").trim()
                val htmlUrl = obj.optString("html_url", "$GITHUB_URL/releases/latest")
                val assets = obj.optJSONArray("assets")
                val primaryAbi = Build.SUPPORTED_ABIS.firstOrNull()?.lowercase() ?: "arm64-v8a"
                var matchedUrl = ""
                var matchedName = ""
                var universalUrl = ""
                var universalName = ""
                var fallbackUrl = ""
                var fallbackName = ""
                if (assets != null) {
                    for (i in 0 until assets.length()) {
                        val a = assets.optJSONObject(i) ?: continue
                        val name = a.optString("name", "")
                        val dl = a.optString("browser_download_url", "")
                        if (!name.endsWith(".apk", ignoreCase = true) || dl.isBlank()) continue
                        if (fallbackUrl.isBlank()) {
                            fallbackUrl = dl
                            fallbackName = name
                        }
                        if (name.contains("universal", ignoreCase = true)) {
                            universalUrl = dl
                            universalName = name
                        }
                        if (name.contains(primaryAbi, ignoreCase = true)) {
                            matchedUrl = dl
                            matchedName = name
                            break
                        }
                    }
                }
                val finalUrl = matchedUrl.ifBlank { universalUrl.ifBlank { fallbackUrl } }
                val finalName = matchedName.ifBlank { universalName.ifBlank { fallbackName } }
                if (finalUrl.isBlank()) return@withContext null
                AppUpdateInfo(
                    tagName = tag,
                    versionName = ver,
                    releaseNotes = notes,
                    apkUrl = finalUrl,
                    apkName = finalName,
                    htmlUrl = htmlUrl,
                )
            } finally {
                conn.disconnect()
            }
        }.getOrNull()
    }

    suspend fun downloadAndInstallApk(
        context: Context,
        info: AppUpdateInfo,
        onProgress: (Int) -> Unit,
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val updatesDir = File(context.cacheDir, "updates").apply { mkdirs() }
            updatesDir.listFiles()?.forEach { it.delete() }
            val outFile = File(updatesDir, info.apkName.ifBlank { "WrtcTun-update.apk" })
            val conn = (URL(info.apkUrl).openConnection() as HttpURLConnection).apply {
                connectTimeout = 15000
                readTimeout = 30000
                instanceFollowRedirects = true
                setRequestProperty("User-Agent", "WrtcTun-Android/${BuildConfig.VERSION_NAME}")
            }
            try {
                if (conn.responseCode !in 200..299) {
                    error("HTTP ${conn.responseCode}")
                }
                val total = conn.contentLengthLong.coerceAtLeast(1L)
                conn.inputStream.use { input ->
                    FileOutputStream(outFile).use { output ->
                        val buf = ByteArray(16384)
                        var copied = 0L
                        var lastPct = -1
                        while (true) {
                            val n = input.read(buf)
                            if (n <= 0) break
                            output.write(buf, 0, n)
                            copied += n
                            val pct = ((copied * 100L) / total).toInt().coerceIn(0, 100)
                            if (pct != lastPct) {
                                lastPct = pct
                                withContext(Dispatchers.Main) { onProgress(pct) }
                            }
                        }
                    }
                }
            } finally {
                conn.disconnect()
            }
            withContext(Dispatchers.Main) {
                val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", outFile)
                val intent = Intent(Intent.ACTION_VIEW).apply {
                    setDataAndType(uri, "application/vnd.android.package-archive")
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
                }
                context.startActivity(intent)
            }
        }
    }
}
