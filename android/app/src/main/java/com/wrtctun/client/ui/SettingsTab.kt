package com.wrtctun.client

import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.view.HapticFeedbackConstants
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.Crossfade
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.BatteryChargingFull
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.ContentPaste
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Dns
import androidx.compose.material.icons.rounded.FilterAlt
import androidx.compose.material.icons.rounded.Hub
import androidx.compose.material.icons.rounded.PowerSettingsNew
import androidx.compose.material.icons.rounded.Public
import androidx.compose.material.icons.rounded.Science
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material.icons.rounded.Shield
import androidx.compose.material.icons.rounded.Terminal
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlin.math.abs
import kotlin.math.roundToInt


private data class InstalledAppEntry(
    val packageName: String,
    val label: String,
    val isSystem: Boolean,
)

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SettingsTab(
    cfg: TunnelConfig,
    onChange: (TunnelConfig) -> Unit,
    onUpdateFound: (AppUpdateInfo) -> Unit = {},
) {
    var showExclusions by remember { mutableStateOf(false) }

    if (showExclusions) {
        ExclusionsTab(
            cfg = cfg,
            onChange = onChange,
            onBack = { showExclusions = false },
        )
        return
    }

    val scope = rememberCoroutineScope()
    var checkingAvail by remember { mutableStateOf(false) }
    var availResults by remember { mutableStateOf<List<Triple<String, Boolean, String>>>(emptyList()) }

    val dnsPresets = listOf(
        "77.88.8.8,77.88.8.1" to "Яндекс (77.88.8.8)",
        "1.1.1.1,1.0.0.1" to "Cloudflare (1.1.1.1)",
        "8.8.8.8,8.8.4.4" to "Google (8.8.8.8)",
        "94.140.14.14,94.140.15.15" to "AdGuard (94.140.14.14)",
    )
    val dohPresets = listOf(
        Triple("https://dns.google/dns-query", "8.8.8.8,8.8.4.4", "Google DoH"),
        Triple("https://cloudflare-dns.com/dns-query", "1.1.1.1,1.0.0.1", "Cloudflare DoH"),
        Triple("https://dns.adguard-dns.com/dns-query", "94.140.14.14,94.140.15.15", "AdGuard DoH"),
        Triple("https://common.dot.dns.yandex.net/dns-query", "77.88.8.8,77.88.8.1", "Яндекс DoH"),
    )
    val mimicChoices = listOf(
        "video_audio" to "Видео + Аудио (VP8/Opus)",
        "video_only" to "Только Видео (VP8)",
        "audio_only" to "Только Аудио (Opus)",
        "raw" to "Без имитации (Raw)",
    )
    val exDomainCount = remember(cfg.excludedDomains) {
        cfg.excludedDomains.split(',', '\n', ';', ' ').count { it.trim().isNotEmpty() }
    }
    val exAppCount = remember(cfg.excludedApps) {
        cfg.excludedApps.split(',', '\n', ';', ' ').count { it.trim().isNotEmpty() }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            text = "Настройки",
            style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.ExtraBold),
            color = MaterialTheme.colorScheme.primary,
            modifier = Modifier.padding(vertical = 4.dp),
        )
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

        // Кнопка перехода в Исключения
        AppSectionCard(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { showExclusions = true },
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier.weight(1f),
                ) {
                    Surface(
                        color = MaterialTheme.colorScheme.primary.copy(alpha = 0.16f),
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.size(42.dp),
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Icon(Icons.Rounded.FilterAlt, null, tint = MaterialTheme.colorScheme.primary)
                        }
                    }
                    Column {
                        Text(
                            "Исключения (Обход VPN)",
                            style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                            color = Color.White,
                        )
                        Text(
                            "Приложения: $exAppCount • Домены/IP: $exDomainCount" +
                                if (cfg.excludeRuPack) " • RU-пак" else "",
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            fontSize = 11.sp,
                        )
                    }
                }
                Button(
                    onClick = { showExclusions = true },
                    shape = RoundedCornerShape(12.dp),
                    contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp),
                ) {
                    Text("Открыть", fontSize = 12.sp, fontWeight = FontWeight.Bold)
                }
            }
        }

        // Выбор DNS и проверка доступности
        AppSectionCard(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
                    Text(
                        "Блокировка рекламы (DNS)",
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = Color.White,
                    )
                    Text(
                        "Локальный DNS-фильтр (~60–80% рекламы и трекеров) поверх вашего DNS — бесплатно и не ломает туннель",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 11.sp,
                    )
                }
                Switch(
                    checked = cfg.adBlockEnabled,
                    onCheckedChange = { onChange(cfg.copy(adBlockEnabled = it)) },
                    colors = SwitchDefaults.colors(
                        checkedThumbColor = Color.White,
                        checkedTrackColor = WDTTColors.connected,
                    ),
                )
            }
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
                    Text(
                        "Новый звонок при каждом запуске (тест)",
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = Color.White,
                    )
                    Text(
                        "При старте определяет TURN-метод по порту (:51821 DION, :51823 Jitsi PostgresPro+Pesochnitsa) и создаёт свежую ссылку; для :51820 (SFU) остаётся ссылка из профиля",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 11.sp,
                    )
                }
                val autoRoomCtx = LocalContext.current
                var autoNewRoom by remember { mutableStateOf(TunnelManager.isAutoNewRoomOnStart(autoRoomCtx)) }
                Switch(
                    checked = autoNewRoom,
                    onCheckedChange = {
                        autoNewRoom = it
                        TunnelManager.setAutoNewRoomOnStart(autoRoomCtx, it)
                        onChange(cfg.copy(autoNewRoomOnStart = it))
                    },
                    colors = SwitchDefaults.colors(
                        checkedThumbColor = Color.White,
                        checkedTrackColor = WDTTColors.connected,
                    ),
                )
            }
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
                    Text(
                        "Умная привязка потоков TURN (тест)",
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = Color.White,
                    )
                    Text(
                        "Закрепляет каждый TCP/UDP-поток за своим воркером (убирает рассинхрон пакетов и просадки скорости при 4+ воркерах)",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 11.sp,
                    )
                }
                val flowPinCtx = LocalContext.current
                var turnFlowPin by remember { mutableStateOf(TunnelManager.isTurnFlowPin(flowPinCtx)) }
                Switch(
                    checked = turnFlowPin,
                    onCheckedChange = {
                        turnFlowPin = it
                        TunnelManager.setTurnFlowPin(flowPinCtx, it)
                    },
                    colors = SwitchDefaults.colors(
                        checkedThumbColor = Color.White,
                        checkedTrackColor = WDTTColors.connected,
                    ),
                )
            }
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(Icons.Rounded.Dns, null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                    Text(
                        "DNS-сервер",
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text("Защищённый DNS", color = Color.White, fontSize = 11.sp, fontWeight = FontWeight.Medium)
                    Switch(
                        checked = cfg.secureDns,
                        onCheckedChange = { onChange(cfg.copy(secureDns = it)) },
                    )
                }
            }

            if (cfg.secureDns) {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    dohPresets.forEach { (url, ips, label) ->
                        val sel = cfg.secureDnsUrl.trim() == url
                        FilterChip(
                            selected = sel,
                            onClick = { onChange(cfg.copy(secureDnsUrl = url, customDns = ips)) },
                            label = { Text(label, fontSize = 11.sp) },
                            leadingIcon = if (sel) { { Icon(Icons.Rounded.Check, null, modifier = Modifier.size(14.dp)) } } else null,
                            colors = FilterChipDefaults.filterChipColors(
                                selectedContainerColor = Emerald.copy(alpha = 0.2f),
                                selectedLabelColor = Emerald,
                            ),
                        )
                    }
                }
                OutlinedTextField(
                    value = cfg.secureDnsUrl,
                    onValueChange = { onChange(cfg.copy(secureDnsUrl = it)) },
                    label = { Text("DoH URL (защищённый DNS)") },
                    placeholder = { Text("https://dns.google/dns-query") },
                    singleLine = true,
                    shape = RoundedCornerShape(14.dp),
                    modifier = Modifier.fillMaxWidth(),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedBorderColor = Emerald,
                        unfocusedBorderColor = MaterialTheme.colorScheme.outline.copy(alpha = 0.35f),
                        focusedTextColor = Color.White,
                        unfocusedTextColor = Color.White,
                    ),
                )
            } else {
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    dnsPresets.forEach { (dnsVal, label) ->
                        val sel = cfg.customDns.trim() == dnsVal
                        FilterChip(
                            selected = sel,
                            onClick = { onChange(cfg.copy(customDns = dnsVal)) },
                            label = { Text(label, fontSize = 11.sp) },
                            leadingIcon = if (sel) { { Icon(Icons.Rounded.Check, null, modifier = Modifier.size(14.dp)) } } else null,
                            colors = FilterChipDefaults.filterChipColors(
                                selectedContainerColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.2f),
                                selectedLabelColor = MaterialTheme.colorScheme.primary,
                            ),
                        )
                    }
                }
            }

            OutlinedTextField(
                value = cfg.customDns,
                onValueChange = { onChange(cfg.copy(customDns = it)) },
                label = { Text("DNS IP (через запятую)") },
                placeholder = { Text("77.88.8.8,77.88.8.1") },
                singleLine = true,
                shape = RoundedCornerShape(14.dp),
                modifier = Modifier.fillMaxWidth(),
                colors = OutlinedTextFieldDefaults.colors(
                    focusedBorderColor = MaterialTheme.colorScheme.primary,
                    unfocusedBorderColor = MaterialTheme.colorScheme.outline.copy(alpha = 0.35f),
                    focusedTextColor = Color.White,
                    unfocusedTextColor = Color.White,
                ),
            )

            Button(
                enabled = !checkingAvail,
                onClick = {
                    checkingAvail = true
                    availResults = emptyList()
                    scope.launch {
                        val res = withContext(Dispatchers.IO) {
                            val out = mutableListOf<Triple<String, Boolean, String>>()

                            fun checkTcpPort(host: String, port: Int, timeoutMs: Int = 3500): Pair<Boolean, String> {
                                return try {
                                    val t0 = System.currentTimeMillis()
                                    java.net.Socket().use { sock ->
                                        sock.connect(java.net.InetSocketAddress(host, port), timeoutMs)
                                    }
                                    true to "${System.currentTimeMillis() - t0} мс"
                                } catch (e: Exception) {
                                    false to (e.message?.take(40) ?: "таймаут")
                                }
                            }

                            // 1. Check DNS / DoH
                            if (cfg.secureDns && cfg.secureDnsUrl.isNotBlank()) {
                                val dohRes = try {
                                    val t0 = System.currentTimeMillis()
                                    val base = cfg.secureDnsUrl.trim()
                                    val probeUrl = if (base.contains("?")) "$base&name=ktalk.ru&type=A" else "$base?name=ktalk.ru&type=A"
                                    val conn = (java.net.URL(probeUrl).openConnection() as java.net.HttpURLConnection).apply {
                                        connectTimeout = 4000
                                        readTimeout = 4000
                                        setRequestProperty("Accept", "application/dns-json")
                                    }
                                    val code = conn.responseCode
                                    conn.disconnect()
                                    val ms = System.currentTimeMillis() - t0
                                    (code in 200..399) to "HTTP $code (${ms} мс)"
                                } catch (e: Exception) {
                                    false to (e.message?.take(40) ?: "ошибка")
                                }
                                out.add(Triple("Защищённый DNS (DoH)", dohRes.first, dohRes.second))
                            } else {
                                val firstIp = cfg.customDns.split(',', ' ').map { it.trim() }.firstOrNull { it.isNotEmpty() } ?: "77.88.8.8"
                                val dnsRes = checkTcpPort(firstIp, 53)
                                out.add(Triple("DNS ($firstIp)", dnsRes.first, dnsRes.second))
                            }

                            // 2. Check Kontur.Talk (SFU)
                            val ktalkHost = cfg.roomUrl.split(',', ';', '\n', ' ')
                                .map { it.trim() }
                                .firstOrNull { it.contains("ktalk.ru", ignoreCase = true) }
                                ?.let { runCatching { java.net.URI(it.replace("wrtc://", "https://")).host }.getOrNull() }
                                ?: "n4h2vol5.ktalk.ru"
                            val ktalkRes = checkTcpPort(ktalkHost, 443)
                            out.add(Triple("Kontur.Talk (SFU)", ktalkRes.first, ktalkRes.second))

                            // 3. Check DION (TURN)
                            val dionRes = checkTcpPort("dion.vc", 443)
                            out.add(Triple("DION (TURN)", dionRes.first, dionRes.second))

                            out
                        }
                        availResults = res
                        checkingAvail = false
                    }
                },
                shape = RoundedCornerShape(14.dp),
                modifier = Modifier.fillMaxWidth().height(44.dp),
            ) {
                if (checkingAvail) {
                    CircularProgressIndicator(
                        color = Color.White,
                        strokeWidth = 2.dp,
                        modifier = Modifier.size(16.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text("Проверка доступности…", fontSize = 13.sp, fontWeight = FontWeight.Bold)
                } else {
                    Text("Проверить доступность", fontSize = 13.sp, fontWeight = FontWeight.Bold)
                }
            }

            if (availResults.isNotEmpty()) {
                Surface(
                    color = SurfaceVariantDark.copy(alpha = 0.6f),
                    shape = RoundedCornerShape(12.dp),
                    border = BorderStroke(1.dp, BorderDark),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Column(
                        modifier = Modifier.padding(12.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        availResults.forEach { (name, ok, detail) ->
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text(name, color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                                Text(
                                    text = if (ok) "Доступен • $detail" else "Недоступен • $detail",
                                    color = if (ok) Emerald else Rose,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Bold,
                                )
                            }
                        }
                    }
                }
            }
        }

        // Имитация потока
        AppSectionCard(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(
                "Имитация потока (маскировка трафика)",
                style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                color = MaterialTheme.colorScheme.primary,
            )
            Text(
                "Маскирует туннельный поток под реальный медиа-трафик звонка.",
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                fontSize = 11.sp,
            )
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                mimicChoices.forEach { (mKey, label) ->
                    val sel = cfg.mimicMode == mKey
                    FilterChip(
                        selected = sel,
                        onClick = { onChange(cfg.copy(mimicMode = mKey)) },
                        label = { Text(label, fontSize = 11.sp) },
                        leadingIcon = if (sel) { { Icon(Icons.Rounded.Check, null, modifier = Modifier.size(14.dp)) } } else null,
                        colors = FilterChipDefaults.filterChipColors(
                            selectedContainerColor = WDTTColors.connected.copy(alpha = 0.2f),
                            selectedLabelColor = WDTTColors.connected,
                        ),
                    )
                }
            }
        }

        if (!BuildConfig.CLIENT_ONLY) {
            AppSectionCard(
                contentPadding = PaddingValues(16.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
                        Text(
                            "Тестовые функции",
                            style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                            color = Color.White,
                        )
                        Text(
                            "Показывать вкладку «Тесты» в нижней панели",
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            fontSize = 11.sp,
                        )
                    }
                    Switch(
                        checked = cfg.showTestFeatures,
                        onCheckedChange = { onChange(cfg.copy(showTestFeatures = it)) },
                        colors = SwitchDefaults.colors(
                            checkedThumbColor = Color.White,
                            checkedTrackColor = WDTTColors.connected,
                        ),
                    )
                }
            }
        }

        var checkingUpdate by remember { mutableStateOf(false) }
        val settingsCtx = LocalContext.current
        AppSectionCard(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(
                "О проекте и обновления",
                style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                color = MaterialTheme.colorScheme.primary,
            )
            Text(
                "WrtcTun v${BuildConfig.VERSION_NAME}",
                color = Color.White,
                fontSize = 14.sp,
                fontWeight = FontWeight.Bold,
            )
            Text(
                "Создатель: ${UpdateChecker.GITHUB_OWNER} (WrtcTun Project)\nЛицензия: GNU GPLv3 — при использовании и форках обязательно указание автора и публикация исходного кода.",
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                fontSize = 11.sp,
            )
            Text(
                text = UpdateChecker.GITHUB_URL,
                color = MaterialTheme.colorScheme.primary,
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.clickable {
                    runCatching {
                        settingsCtx.startActivity(
                            android.content.Intent(
                                android.content.Intent.ACTION_VIEW,
                                android.net.Uri.parse(UpdateChecker.GITHUB_URL),
                            ),
                        )
                    }
                },
            )
            OutlinedButton(
                onClick = {
                    if (checkingUpdate) return@OutlinedButton
                    checkingUpdate = true
                    scope.launch {
                        val upd = UpdateChecker.checkForUpdate()
                        checkingUpdate = false
                        if (upd != null) {
                            showAppNotice("Найдено обновление ${upd.tagName}!")
                            onUpdateFound(upd)
                        } else {
                            showAppNotice("Установлена актуальная версия (${BuildConfig.VERSION_NAME})")
                        }
                    }
                },
                enabled = !checkingUpdate,
                modifier = Modifier.fillMaxWidth().height(42.dp),
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.5f)),
            ) {
                Text(
                    if (checkingUpdate) "Проверка GitHub..." else "Проверить обновления",
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                )
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ExclusionsTab(
    cfg: TunnelConfig,
    onChange: (TunnelConfig) -> Unit,
    onBack: (() -> Unit)? = null,
) {
    val context = LocalContext.current
    var exSection by remember { mutableStateOf("domains") } // domains | apps
    var newExDomain by remember { mutableStateOf("") }
    var appSearch by remember { mutableStateOf("") }
    var onlySelectedApps by remember { mutableStateOf(false) }
    var showSystemApps by remember { mutableStateOf(false) }
    var showImportDialog by remember { mutableStateOf(false) }
    var importText by remember { mutableStateOf("") }
    var installedApps by remember { mutableStateOf<List<InstalledAppEntry>>(emptyList()) }
    var appsLoading by remember { mutableStateOf(false) }

    val domainList = remember(cfg.excludedDomains) {
        cfg.excludedDomains.split(',', '\n', ';', ' ')
            .map { it.trim() }
            .filter { it.isNotEmpty() }
    }
    val excludedAppSet = remember(cfg.excludedApps) {
        cfg.excludedApps.split(',', '\n', ';', ' ')
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .toSet()
    }

    LaunchedEffect(exSection) {
        if (exSection == "apps" && installedApps.isEmpty() && !appsLoading) {
            appsLoading = true
            installedApps = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                runCatching {
                    val pm = context.packageManager
                    val myPkg = context.packageName
                    val seen = HashMap<String, InstalledAppEntry>()
                    val mainIntent = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
                    pm.queryIntentActivities(mainIntent, 0).forEach { ri ->
                        val ai = ri.activityInfo?.applicationInfo ?: return@forEach
                        val pkg = ai.packageName ?: return@forEach
                        if (pkg == myPkg || seen.containsKey(pkg)) return@forEach
                        val isSys = (ai.flags and android.content.pm.ApplicationInfo.FLAG_SYSTEM) != 0
                        val label = runCatching { ri.loadLabel(pm).toString() }.getOrDefault(pkg)
                        seen[pkg] = InstalledAppEntry(pkg, label, isSys)
                    }
                    pm.getInstalledApplications(0).forEach { info ->
                        val pkg = info.packageName ?: return@forEach
                        if (pkg == myPkg || seen.containsKey(pkg)) return@forEach
                        val isSys = (info.flags and android.content.pm.ApplicationInfo.FLAG_SYSTEM) != 0
                        val label = runCatching { pm.getApplicationLabel(info).toString() }.getOrDefault(pkg)
                        seen[pkg] = InstalledAppEntry(pkg, label, isSys)
                    }
                    seen.values
                        .sortedWith(compareBy<InstalledAppEntry> { it.isSystem }.thenBy { it.label.lowercase() })
                        .toList()
                }.getOrDefault(emptyList())
            }
            appsLoading = false
        }
    }

    val addRule = {
        val clean = newExDomain.trim().lowercase()
        if (clean.isNotEmpty() && !domainList.contains(clean)) {
            val updated = (domainList + clean).joinToString(", ")
            onChange(cfg.copy(excludedDomains = updated))
            newExDomain = ""
        }
    }

    val toggleApp: (String) -> Unit = { pkg ->
        val next = if (excludedAppSet.contains(pkg)) {
            excludedAppSet - pkg
        } else {
            excludedAppSet + pkg
        }
        onChange(cfg.copy(excludedApps = next.sorted().joinToString(", ")))
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = 4.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (onBack != null) {
                    OutlinedButton(
                        onClick = onBack,
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = 0.4f)),
                    ) {
                        Text("← Назад", fontSize = 12.sp)
                    }
                }
                Text(
                    text = "Исключения",
                    style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.ExtraBold),
                    color = MaterialTheme.colorScheme.primary,
                )
            }
            Surface(
                color = MaterialTheme.colorScheme.primary.copy(alpha = 0.14f),
                shape = RoundedCornerShape(12.dp),
            ) {
                Text(
                    text = "${domainList.size} прав. • ${excludedAppSet.size} прил.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.primary,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                )
            }
        }

        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

        var ruDomainCount by remember { mutableStateOf(RuBlocklistManager.getDomainCount(context)) }
        var updatingRuList by remember { mutableStateOf(false) }
        var ruSourceMode by remember { mutableStateOf(RuBlocklistManager.getSourceMode(context)) }
        var customRuUrls by remember { mutableStateOf(RuBlocklistManager.getCustomUrls(context)) }
        val exScope = rememberCoroutineScope()

        LaunchedEffect(Unit) {
            if (cfg.excludeRuPack) {
                RuBlocklistManager.autoSyncInBackground(context)
            }
            ruDomainCount = RuBlocklistManager.getDomainCount(context)
        }

        AppSectionCard(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
                    Text(
                        "RU-исключения GitHub (без VPN)",
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                    Text(
                        "$ruDomainCount доменов (автообновление с GitHub) идут напрямую, минуя туннель",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Switch(
                    checked = cfg.excludeRuPack,
                    onCheckedChange = {
                        onChange(cfg.copy(excludeRuPack = it))
                        if (it) RuBlocklistManager.autoSyncInBackground(context)
                    },
                    colors = SwitchDefaults.colors(
                        checkedThumbColor = Color.White,
                        checkedTrackColor = WDTTColors.connected,
                    ),
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                listOf(
                    RuBlocklistManager.SOURCE_UNRKN_FULL to "UnRKN Полный",
                    RuBlocklistManager.SOURCE_UNRKN_BASE to "UnRKN Базовый",
                    RuBlocklistManager.SOURCE_CUSTOM to "Свои ссылки",
                ).forEach { (modeKey, label) ->
                    val sel = ruSourceMode == modeKey
                    Surface(
                        shape = RoundedCornerShape(10.dp),
                        color = if (sel) MaterialTheme.colorScheme.primary.copy(alpha = 0.22f)
                        else MaterialTheme.colorScheme.surface,
                        border = BorderStroke(
                            1.dp,
                            if (sel) MaterialTheme.colorScheme.primary.copy(alpha = 0.65f)
                            else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
                        ),
                        modifier = Modifier
                            .weight(1f)
                            .height(34.dp)
                            .clickable {
                                ruSourceMode = modeKey
                                RuBlocklistManager.setSourceMode(context, modeKey)
                            },
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Text(
                                text = label,
                                color = if (sel) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                                fontSize = 11.sp,
                                fontWeight = if (sel) FontWeight.Bold else FontWeight.Medium,
                                maxLines = 1,
                            )
                        }
                    }
                }
            }

            if (ruSourceMode == RuBlocklistManager.SOURCE_CUSTOM) {
                OutlinedTextField(
                    value = customRuUrls,
                    onValueChange = {
                        customRuUrls = it
                        RuBlocklistManager.setCustomUrls(context, it)
                    },
                    label = { Text("Ссылки на списки GitHub (через запятую или с новой строки)", fontSize = 11.sp) },
                    placeholder = { Text("https://raw.githubusercontent.com/...", fontSize = 12.sp) },
                    singleLine = false,
                    maxLines = 3,
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(12.dp),
                    textStyle = MaterialTheme.typography.bodySmall.copy(fontSize = 12.sp),
                )
            }

            OutlinedButton(
                onClick = {
                    if (updatingRuList) return@OutlinedButton
                    if (ruSourceMode == RuBlocklistManager.SOURCE_CUSTOM) {
                        RuBlocklistManager.setCustomUrls(context, customRuUrls)
                    }
                    updatingRuList = true
                    exScope.launch {
                        val res = RuBlocklistManager.updateFromGitHub(context)
                        updatingRuList = false
                        res.onSuccess { (domCount, cidrCount) ->
                            ruDomainCount = domCount
                            onChange(cfg.copy(excludeRuPack = true))
                            showAppNotice("Обновлено: $domCount доменов ($cidrCount подсетей)")
                        }.onFailure { err ->
                            showAppNotice("Ошибка обновления: ${err.message}")
                        }
                    }
                },
                enabled = !updatingRuList,
                modifier = Modifier.fillMaxWidth().height(44.dp),
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = 0.4f)),
            ) {
                Text(
                    if (updatingRuList) "Загрузка списка с GitHub..." else "Обновить список с GitHub",
                    fontWeight = FontWeight.SemiBold,
                    fontSize = 13.sp,
                )
            }
        }

        // Переключатель: Домены и IP | Приложения
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            listOf("domains" to "Домены и IP (${domainList.size})", "apps" to "Приложения (${excludedAppSet.size})").forEach { (key, title) ->
                val active = exSection == key
                Surface(
                    shape = RoundedCornerShape(16.dp),
                    color = if (active) MaterialTheme.colorScheme.primary.copy(alpha = 0.20f)
                    else lerp(MaterialTheme.colorScheme.surface, MaterialTheme.colorScheme.surfaceVariant, 0.14f),
                    border = BorderStroke(
                        1.dp,
                        if (active) MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
                        else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f),
                    ),
                    modifier = Modifier
                        .weight(1f)
                        .height(44.dp)
                        .clickable { exSection = key },
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Text(
                            text = title,
                            color = if (active) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                            fontSize = 13.sp,
                            fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                        )
                    }
                }
            }
        }

        if (exSection == "domains") {
            AppSectionCard(
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    "Добавить домен, IP или подсеть",
                    style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.primary,
                )
                Surface(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(52.dp),
                    shape = RoundedCornerShape(16.dp),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = 0.55f)),
                ) {
                    Row(
                        modifier = Modifier.fillMaxSize(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        BasicTextField(
                            value = newExDomain,
                            onValueChange = { newExDomain = it },
                            singleLine = true,
                            textStyle = MaterialTheme.typography.bodyMedium.copy(
                                color = MaterialTheme.colorScheme.onSurface,
                                fontSize = 14.sp,
                            ),
                            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
                            keyboardActions = KeyboardActions(onDone = { addRule() }),
                            modifier = Modifier
                                .weight(1f)
                                .padding(horizontal = 14.dp),
                            decorationBox = { inner ->
                                Box(contentAlignment = Alignment.CenterStart) {
                                    if (newExDomain.isEmpty()) {
                                        Text(
                                            "*.site.ru, 1.2.3.4 или 192.168.0.0/16…",
                                            style = MaterialTheme.typography.bodyMedium,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f),
                                            fontSize = 13.sp,
                                        )
                                    }
                                    inner()
                                }
                            },
                        )
                        Box(
                            modifier = Modifier
                                .fillMaxHeight()
                                .width(1.dp)
                                .background(MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
                        )
                        IconButton(
                            onClick = addRule,
                            enabled = newExDomain.trim().isNotEmpty(),
                            modifier = Modifier.size(52.dp),
                        ) {
                            Icon(
                                Icons.Rounded.Add,
                                contentDescription = "Добавить",
                                tint = if (newExDomain.trim().isNotEmpty()) MaterialTheme.colorScheme.primary
                                else MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.35f),
                            )
                        }
                    }
                }
            }

            if (cfg.excludeRuPack || domainList.isNotEmpty()) {
                var ruleSearch by remember { mutableStateOf("") }
                var showAllRules by remember { mutableStateOf(false) }
                val filteredRules = remember(domainList, ruleSearch) {
                    val q = ruleSearch.trim().lowercase()
                    if (q.isEmpty()) domainList else domainList.filter { it.lowercase().contains(q) }
                }
                val visibleRules = if (showAllRules || ruleSearch.isNotBlank()) filteredRules else filteredRules.take(6)

                AppSectionCard(
                    contentPadding = PaddingValues(16.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            "Активные правила (${domainList.size}${if (cfg.excludeRuPack) " + UnRKN" else ""})",
                            style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        if (domainList.isNotEmpty()) {
                            Text(
                                "Очистить свои",
                                color = MaterialTheme.colorScheme.error,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                modifier = Modifier.clickable { onChange(cfg.copy(excludedDomains = "")) },
                            )
                        }
                    }
                    if (cfg.excludeRuPack) {
                        Surface(
                            color = WDTTColors.connected.copy(alpha = 0.14f),
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, WDTTColors.connected.copy(alpha = 0.4f)),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        "Используемый список: UnRKN",
                                        color = Color.White,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Bold,
                                    )
                                    Text(
                                        "$ruDomainCount доменов РФ (ru-blocklist + ext)",
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        fontSize = 11.sp,
                                    )
                                }
                                Text(
                                    "Активен",
                                    color = WDTTColors.connected,
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Bold,
                                )
                            }
                        }
                    }
                    if (domainList.isEmpty()) {
                        Text(
                            "Свои домены и подсети не добавлены — их можно добавить в поле выше.",
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            fontSize = 11.sp,
                        )
                    } else {
                    Surface(
                        modifier = Modifier.fillMaxWidth().height(42.dp),
                        shape = RoundedCornerShape(12.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxSize().padding(horizontal = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(Icons.Rounded.Search, null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(16.dp))
                            BasicTextField(
                                value = ruleSearch,
                                onValueChange = { ruleSearch = it },
                                singleLine = true,
                                textStyle = MaterialTheme.typography.bodySmall.copy(color = MaterialTheme.colorScheme.onSurface, fontSize = 12.sp),
                                cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                                modifier = Modifier.weight(1f),
                                decorationBox = { inner ->
                                    Box(contentAlignment = Alignment.CenterStart) {
                                        if (ruleSearch.isEmpty()) {
                                            Text("Фильтр правил…", color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f), fontSize = 12.sp)
                                        }
                                        inner()
                                    }
                                },
                            )
                        }
                    }
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        visibleRules.forEach { dom ->
                            val isIpOrCidr = Regex("""^\d{1,3}(\.\d{1,3}){3}(/\d{1,2})?$""").matches(dom)
                            Surface(
                                color = MaterialTheme.colorScheme.surface,
                                shape = RoundedCornerShape(12.dp),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f)),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Row(
                                    modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Row(
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Surface(
                                            color = (if (isIpOrCidr) WDTTColors.warning else MaterialTheme.colorScheme.primary).copy(alpha = 0.15f),
                                            shape = RoundedCornerShape(6.dp),
                                        ) {
                                            Text(
                                                text = if (isIpOrCidr) "IP" else "ДОМЕН",
                                                color = if (isIpOrCidr) WDTTColors.warning else MaterialTheme.colorScheme.primary,
                                                fontSize = 9.sp,
                                                fontWeight = FontWeight.Bold,
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                            )
                                        }
                                        Text(
                                            text = dom,
                                            color = Color.White,
                                            fontSize = 12.sp,
                                            fontFamily = FontFamily.Monospace,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                    Icon(
                                        Icons.Rounded.Close,
                                        contentDescription = "Удалить",
                                        tint = MaterialTheme.colorScheme.error.copy(alpha = 0.8f),
                                        modifier = Modifier
                                            .size(18.dp)
                                            .clickable {
                                                val updated = domainList.filterNot { it == dom }.joinToString(", ")
                                                onChange(cfg.copy(excludedDomains = updated))
                                            },
                                    )
                                }
                            }
                        }
                    }
                    if (filteredRules.size > 6 && ruleSearch.isBlank()) {
                        OutlinedButton(
                            onClick = { showAllRules = !showAllRules },
                            modifier = Modifier.fillMaxWidth().height(40.dp),
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)),
                        ) {
                            Text(
                                if (showAllRules) "Свернуть список" else "Показать все (${filteredRules.size})",
                                fontSize = 12.sp,
                            )
                        }
                    }
                    }
                }
            }
        } else {
            AppSectionCard(
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        if (cfg.appsWhitelistMode) "Только выбранные через VPN" else "Приложения без VPN",
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = MaterialTheme.colorScheme.primary,
                    )
                    if (excludedAppSet.isNotEmpty()) {
                        Text(
                            "Сбросить",
                            color = MaterialTheme.colorScheme.error,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier.clickable { onChange(cfg.copy(excludedApps = "")) },
                        )
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    listOf(
                        false to "Исключить выбранные",
                        true to "Только выбранные через VPN",
                    ).forEach { (isWl, label) ->
                        val active = cfg.appsWhitelistMode == isWl
                        FilterChip(
                            selected = active,
                            onClick = { onChange(cfg.copy(appsWhitelistMode = isWl)) },
                            label = { Text(label, fontSize = 11.sp) },
                            modifier = Modifier.weight(1f),
                            colors = FilterChipDefaults.filterChipColors(
                                selectedContainerColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.2f),
                                selectedLabelColor = MaterialTheme.colorScheme.primary,
                            ),
                        )
                    }
                }
                if (cfg.appsWhitelistMode) {
                    Text(
                        "Через VPN пойдут только отмеченные приложения. Ядро обхода и остальные приложения работают напрямую.",
                        style = MaterialTheme.typography.bodySmall,
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Surface(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(46.dp),
                    shape = RoundedCornerShape(14.dp),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.4f)),
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(horizontal = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Icon(Icons.Rounded.Search, null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(18.dp))
                        BasicTextField(
                            value = appSearch,
                            onValueChange = { appSearch = it },
                            singleLine = true,
                            textStyle = MaterialTheme.typography.bodySmall.copy(
                                color = MaterialTheme.colorScheme.onSurface,
                                fontSize = 13.sp,
                            ),
                            cursorBrush = SolidColor(MaterialTheme.colorScheme.primary),
                            modifier = Modifier.weight(1f),
                            decorationBox = { inner ->
                                Box(contentAlignment = Alignment.CenterStart) {
                                    if (appSearch.isEmpty()) {
                                        Text(
                                            "Поиск приложения…",
                                            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.6f),
                                            fontSize = 13.sp,
                                        )
                                    }
                                    inner()
                                }
                            },
                        )
                        if (appSearch.isNotEmpty()) {
                            Icon(
                                Icons.Rounded.Close,
                                contentDescription = "Очистить",
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier
                                    .size(18.dp)
                                    .clickable { appSearch = "" },
                            )
                        }
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    FilterChip(
                        selected = onlySelectedApps,
                        onClick = { onlySelectedApps = !onlySelectedApps },
                        label = { Text("Выбранные (${excludedAppSet.size})", fontSize = 11.5.sp) },
                        colors = FilterChipDefaults.filterChipColors(
                            selectedContainerColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.2f),
                            selectedLabelColor = MaterialTheme.colorScheme.primary,
                        ),
                    )
                    FilterChip(
                        selected = showSystemApps,
                        onClick = { showSystemApps = !showSystemApps },
                        label = { Text("Системные", fontSize = 11.5.sp) },
                        colors = FilterChipDefaults.filterChipColors(
                            selectedContainerColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.2f),
                            selectedLabelColor = MaterialTheme.colorScheme.primary,
                        ),
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    OutlinedButton(
                        onClick = {
                            importText = ""
                            showImportDialog = true
                        },
                        modifier = Modifier.weight(1f).height(38.dp),
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)),
                    ) {
                        Text("Импорт списка", fontSize = 12.sp)
                    }
                    OutlinedButton(
                        onClick = {
                            if (excludedAppSet.isEmpty()) {
                                showAppNotice("Список приложений пуст")
                            } else {
                                copyText(context, excludedAppSet.sorted().joinToString("\n"))
                                showAppNotice("Скопировано приложений: ${excludedAppSet.size}")
                            }
                        },
                        modifier = Modifier.weight(1f).height(38.dp),
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
                    ) {
                        Text("Экспорт (${excludedAppSet.size})", fontSize = 12.sp)
                    }
                }

                if (appsLoading) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = 16.dp),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                        Spacer(Modifier.width(10.dp))
                        Text("Загрузка списка приложений…", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 12.sp)
                    }
                } else {
                    val q = appSearch.trim().lowercase()
                    val visibleApps = remember(installedApps, q, onlySelectedApps, showSystemApps, excludedAppSet) {
                        installedApps.filter { app ->
                            val matchesSys = showSystemApps || !app.isSystem || excludedAppSet.contains(app.packageName) || q.isNotEmpty()
                            val matchesSearch = q.isEmpty() || app.label.lowercase().contains(q) || app.packageName.lowercase().contains(q)
                            val matchesFilter = !onlySelectedApps || excludedAppSet.contains(app.packageName)
                            matchesSys && matchesSearch && matchesFilter
                        }.sortedWith(
                            compareByDescending<InstalledAppEntry> { excludedAppSet.contains(it.packageName) }
                                .thenBy { it.label.lowercase() }
                        )
                    }
                    if (visibleApps.isEmpty()) {
                        Text(
                            "Приложения не найдены",
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            fontSize = 12.sp,
                            modifier = Modifier.padding(vertical = 8.dp),
                        )
                    } else {
                        Text(
                            "Показано: ${visibleApps.size}",
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            fontSize = 11.sp,
                        )
                        LazyColumn(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(420.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            items(visibleApps, key = { it.packageName }) { app ->
                                val isEx = excludedAppSet.contains(app.packageName)
                                Surface(
                                    color = if (isEx) MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
                                    else MaterialTheme.colorScheme.surface,
                                    shape = RoundedCornerShape(14.dp),
                                    border = BorderStroke(
                                        1.dp,
                                        if (isEx) MaterialTheme.colorScheme.primary.copy(alpha = 0.5f)
                                        else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f),
                                    ),
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clickable { toggleApp(app.packageName) },
                                ) {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(horizontal = 12.dp, vertical = 8.dp),
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                                            Row(
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.spacedBy(6.dp),
                                            ) {
                                                Text(
                                                    text = app.label,
                                                    color = if (isEx) MaterialTheme.colorScheme.primary else Color.White,
                                                    fontSize = 13.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis,
                                                    modifier = Modifier.weight(1f, fill = false),
                                                )
                                                if (app.isSystem) {
                                                    Surface(
                                                        color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
                                                        shape = RoundedCornerShape(5.dp),
                                                    ) {
                                                        Text(
                                                            "СИС",
                                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                            fontSize = 9.sp,
                                                            fontWeight = FontWeight.Bold,
                                                            modifier = Modifier.padding(horizontal = 4.dp, vertical = 1.dp),
                                                        )
                                                    }
                                                }
                                            }
                                            Text(
                                                text = app.packageName,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                fontSize = 10.sp,
                                                fontFamily = FontFamily.Monospace,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                        }
                                        Switch(
                                            checked = isEx,
                                            onCheckedChange = { toggleApp(app.packageName) },
                                            colors = SwitchDefaults.colors(
                                                checkedThumbColor = Color.White,
                                                checkedTrackColor = MaterialTheme.colorScheme.primary,
                                            ),
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showImportDialog) {
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { showImportDialog = false },
            title = { Text("Импорт списка приложений", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        "Вставьте package name (по одному в строке или через запятую), например: org.telegram.messenger",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    OutlinedTextField(
                        value = importText,
                        onValueChange = { importText = it },
                        placeholder = { Text("com.whatsapp\norg.telegram.messenger", fontSize = 12.sp) },
                        modifier = Modifier.fillMaxWidth().heightIn(min = 110.dp, max = 200.dp),
                        textStyle = androidx.compose.ui.text.TextStyle(fontFamily = FontFamily.Monospace, fontSize = 12.sp),
                    )
                    OutlinedButton(
                        onClick = {
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                            val clip = cm.primaryClip?.getItemAt(0)?.text?.toString().orEmpty()
                            if (clip.isNotBlank()) {
                                importText = clip
                            }
                        },
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text("Вставить из буфера", fontSize = 12.sp)
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        val parsed = importText.split(',', '\n', ';', ' ')
                            .map { it.trim() }
                            .filter { it.contains('.') && !it.contains(' ') }
                        if (parsed.isNotEmpty()) {
                            val merged = (excludedAppSet + parsed).sorted().joinToString(", ")
                            onChange(cfg.copy(excludedApps = merged))
                            showAppNotice("Импортировано пакетов: ${parsed.size}")
                        } else {
                            showAppNotice("Не найдено корректных package name")
                        }
                        showImportDialog = false
                    },
                ) {
                    Text("Добавить")
                }
            },
            dismissButton = {
                OutlinedButton(onClick = { showImportDialog = false }) {
                    Text("Отмена")
                }
            },
        )
    }
}


