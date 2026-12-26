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
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt


@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TestsAndDomainsTab(
    uiState: TunnelUiState,
    cfg: TunnelConfig,
    onChangeCfg: (TunnelConfig) -> Unit,
    onCheck: (String?) -> Unit,
    onCheckMediaOut: (String?) -> Unit,
    onCheckProtocols: (String?, List<String>) -> Unit,
    onDiscover: (String) -> Unit,
    onApplyServer: (String) -> Unit,
    onApplyClient: (String) -> Unit,
    onApplyBoth: (String, Int) -> Unit,
) {
    val context = LocalContext.current
    var extraInput by remember { mutableStateOf("") }
    val packText = uiState.discoveredDomains.joinToString("\n") { it.roomUrl }
    var genProvider by remember { mutableStateOf(if (cfg.wrtcMode == "turn_direct") "dion" else "ktalk") }
    var dionInput by remember { mutableStateOf("") }

    val testRooms = remember(cfg.roomUrl) {
        cfg.roomUrl.split(',', ';', '\n', '\r', ' ', '\t')
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .distinct()
    }
    var selectedTestRoom by remember(testRooms) { mutableStateOf(testRooms.firstOrNull()) }
    var selectedTestModes by remember { mutableStateOf(listOf("turn_video", "ws")) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(4.dp), modifier = Modifier.padding(vertical = 4.dp)) {
            Text(
                text = "Тесты и Домены",
                style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.ExtraBold),
                color = MaterialTheme.colorScheme.primary,
            )
            Text(
                "Авто-генерация комнат, поиск доменов и проверка протоколов.",
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                fontSize = 12.sp,
            )
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

        // 1. Генерация комнат
        Card(
            colors = CardDefaults.cardColors(containerColor = CardDark),
            border = BorderStroke(1.dp, BorderDark),
            shape = RoundedCornerShape(16.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier.padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text("Генерация и подбор комнат", color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                var genCount by remember { mutableIntStateOf(5) }
                var tplGenerated by remember { mutableStateOf<List<String>>(emptyList()) }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf(
                        "dion" to "Только DION (TURN)",
                        "postgres" to "Jitsi (МСК TURN)",
                        "dion_tpl" to "Формат dion.vc/xxx-yyy-zzz",
                        "ktalk" to "Kontur.Talk (.ktalk.ru)",
                        "all" to "Все (Ktalk + DION)",
                    ).forEach { (prov, pLabel) ->
                        FilterChip(
                            selected = genProvider == prov,
                            onClick = { genProvider = prov },
                            label = { Text(pLabel, fontSize = 11.sp) },
                            colors = FilterChipDefaults.filterChipColors(
                                selectedContainerColor = Cyan.copy(alpha = 0.2f),
                                selectedLabelColor = Cyan,
                            ),
                        )
                    }
                }
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text("Кол-во:", color = TextMuted, fontSize = 11.sp)
                    listOf(3, 5, 8, 12).forEach { cnt ->
                        FilterChip(
                            selected = genCount == cnt,
                            onClick = { genCount = cnt },
                            label = { Text("$cnt шт.", fontSize = 11.sp) },
                            colors = FilterChipDefaults.filterChipColors(
                                selectedContainerColor = Emerald.copy(alpha = 0.2f),
                                selectedLabelColor = Emerald,
                            ),
                        )
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Button(
                        onClick = {
                            if (genProvider == "dion_tpl") {
                                TunnelManager.generateAndVerifyDionTemplateRooms(context, cfg, genCount) { ok, res ->
                                    showAppNotice(res, long = !ok)
                                }
                            } else {
                                TunnelManager.autoGenerateWorkingRooms(context, cfg, genProvider, genCount) { ok, res ->
                                    if (ok) {
                                        showAppNotice("Найдено и проверено! Выберите действие ниже.")
                                    } else {
                                        showAppNotice(res, long = true)
                                    }
                                }
                            }
                        },
                        enabled = !uiState.autoGenRunning,
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.buttonColors(containerColor = Cyan, contentColor = BgDark),
                        shape = RoundedCornerShape(10.dp),
                    ) {
                        val gText = if (uiState.autoGenRunning) {
                            "Генерация и проверка..."
                        } else when (genProvider) {
                            "dion_tpl" -> "Сгенерировать и проверить xxx-yyy-zzz ($genCount шт.)"
                            "dion" -> "Подобрать и проверить DION ($genCount шт.)"
                            "ktalk" -> "Создать и проверить .ktalk.ru ($genCount шт.)"
                            else -> "Подобрать и проверить ($genCount шт.)"
                        }
                        Text(gText, fontWeight = FontWeight.Bold)
                    }
                    if (uiState.autoGenRunning) {
                        Button(
                            onClick = { TunnelManager.stopAutoGen() },
                            colors = ButtonDefaults.buttonColors(containerColor = Rose, contentColor = Color.White),
                            shape = RoundedCornerShape(10.dp),
                        ) {
                            Text("Остановить", fontWeight = FontWeight.Bold)
                        }
                    }
                }
                if (uiState.checkResult.isNotEmpty() && (uiState.autoGenRunning || uiState.genLogs.isNotEmpty())) {
                    Text(uiState.checkResult, color = Cyan, fontSize = 11.sp, fontWeight = FontWeight.Medium)
                }
                if (uiState.genLogs.isNotEmpty()) {
                    Surface(
                        color = BgDark,
                        shape = RoundedCornerShape(10.dp),
                        border = BorderStroke(1.dp, BorderDark),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(
                            modifier = Modifier
                                .padding(8.dp)
                                .heightIn(max = 150.dp)
                                .verticalScroll(rememberScrollState()),
                            verticalArrangement = Arrangement.spacedBy(2.dp),
                        ) {
                            uiState.genLogs.forEach { gl ->
                                val col = if (gl.startsWith("OK:")) Emerald else Rose
                                Text(gl, color = col, fontSize = 10.sp, fontFamily = FontFamily.Monospace)
                            }
                        }
                    }
                }
                val previewRooms = uiState.generatedRooms
                if (previewRooms.isNotEmpty()) {
                    Surface(
                        color = BgDark,
                        shape = RoundedCornerShape(10.dp),
                        border = BorderStroke(1.dp, Emerald.copy(alpha = 0.45f)),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(
                                "Проверенные рабочие ссылки (${previewRooms.size}):",
                                color = Emerald,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                            )
                            Text(
                                previewRooms.joinToString("\n"),
                                color = Color.White,
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace,
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                                Button(
                                    onClick = {
                                        val cur = cfg.roomUrl.split(',', ';', '\n', '\r', ' ', '\t')
                                            .map { it.trim() }.filter { it.isNotEmpty() }
                                        val merged = (cur + previewRooms).distinct().joinToString(", ")
                                        onChangeCfg(cfg.copy(roomUrl = merged, activeRoom = ""))
                                        showAppNotice("Добавлено в Профиль!")
                                    },
                                    modifier = Modifier.weight(1f),
                                    colors = ButtonDefaults.buttonColors(containerColor = Emerald, contentColor = BgDark),
                                ) {
                                    Text("Добавить в Профиль", fontSize = 11.sp, fontWeight = FontWeight.Bold)
                                }
                                OutlinedButton(
                                    onClick = {
                                        onChangeCfg(cfg.copy(roomUrl = previewRooms.joinToString(", "), activeRoom = ""))
                                        showAppNotice("Профиль заменён!")
                                    },
                                    modifier = Modifier.weight(1f),
                                    border = BorderStroke(1.dp, Cyan),
                                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Cyan),
                                ) {
                                    Text("Заменить", fontSize = 11.sp)
                                }
                            }
                        }
                    }
                }
                OutlinedButton(
                    onClick = {
                        TunnelManager.generateKtalkRoom(context, cfg) { newRoom ->
                            val current = cfg.roomUrl.trim()
                            val updated = if (current.isEmpty()) newRoom else "$current, $newRoom"
                            onChangeCfg(cfg.copy(roomUrl = updated))
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    border = BorderStroke(1.dp, Emerald),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Emerald),
                ) {
                    Text("Создать новую комнату .ktalk.ru")
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedTextField(
                        value = dionInput,
                        onValueChange = { dionInput = it },
                        placeholder = { Text("DION slug или dion.vc/event/...", fontSize = 11.sp) },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedBorderColor = Cyan,
                            unfocusedBorderColor = BorderDark,
                            focusedTextColor = Color.White,
                            unfocusedTextColor = Color.White,
                        ),
                    )
                    OutlinedButton(
                        onClick = {
                            TunnelManager.generateGuestRoom(context, "dion.vc", dionInput) { ok, res ->
                                if (ok) {
                                    val current = cfg.roomUrl.trim()
                                    val updated = if (current.isEmpty()) res else "$current, $res"
                                    onChangeCfg(cfg.copy(roomUrl = updated))
                                    dionInput = ""
                                    showAppNotice("Гостевая DION проверена и добавлена!")
                                } else {
                                    showAppNotice(res, long = true)
                                }
                            }
                        },
                        border = BorderStroke(1.dp, Cyan),
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = Cyan),
                    ) {
                        Text("+ DION", fontSize = 12.sp)
                    }
                }
            }
        }

        // 2. Тест доступности и протоколов
        Card(
            colors = CardDefaults.cardColors(containerColor = CardDark),
            border = BorderStroke(1.dp, BorderDark),
            shape = RoundedCornerShape(16.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier.padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text("Тест доступности и протоколов", color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                Text("Сервис / комната:", color = TextMuted, fontSize = 11.sp)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    FilterChip(
                        selected = selectedTestRoom == null,
                        onClick = { selectedTestRoom = null },
                        label = { Text("Все (${testRooms.size})", fontSize = 11.sp) },
                    )
                    testRooms.forEach { r ->
                        val label = r.removePrefix("wrtc://").removePrefix("https://").removePrefix("dion://").substringBefore("/")
                        FilterChip(
                            selected = selectedTestRoom == r,
                            onClick = { selectedTestRoom = r },
                            label = { Text(label.ifEmpty { r }, fontSize = 11.sp) },
                            colors = FilterChipDefaults.filterChipColors(
                                selectedContainerColor = Cyan.copy(alpha = 0.2f),
                                selectedLabelColor = Cyan,
                            ),
                        )
                    }
                }
                Text("Протоколы для теста:", color = TextMuted, fontSize = 11.sp)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    val allTestModes = listOf("turn_video", "media_video", "ws", "ws_turbo", "turn_cross", "turn_tls", "turn_p2p")
                    FilterChip(
                        selected = selectedTestModes.isEmpty(),
                        onClick = { selectedTestModes = emptyList() },
                        label = { Text("Все (7)", fontSize = 11.sp) },
                    )
                    allTestModes.forEach { m ->
                        val on = selectedTestModes.contains(m)
                        FilterChip(
                            selected = on,
                            onClick = {
                                selectedTestModes = if (on) selectedTestModes - m else selectedTestModes + m
                            },
                            label = { Text(m, fontSize = 11.sp) },
                            colors = FilterChipDefaults.filterChipColors(
                                selectedContainerColor = Emerald.copy(alpha = 0.2f),
                                selectedLabelColor = Emerald,
                            ),
                        )
                    }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                    OutlinedButton(
                        onClick = { onCheck(selectedTestRoom) },
                        modifier = Modifier.weight(1f),
                        border = BorderStroke(1.dp, Cyan),
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = Cyan),
                    ) {
                        Text("Проверить TURN", fontSize = 12.sp)
                    }
                    OutlinedButton(
                        onClick = { onCheckProtocols(selectedTestRoom, selectedTestModes) },
                        enabled = !uiState.protocolCheckRunning,
                        modifier = Modifier.weight(1f),
                        border = BorderStroke(1.dp, Emerald),
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = Emerald),
                    ) {
                        Text(if (uiState.protocolCheckRunning) "Тест..." else "Тест протоколов", fontSize = 12.sp)
                    }
                }
                OutlinedButton(
                    onClick = { onCheckMediaOut(selectedTestRoom) },
                    modifier = Modifier.fillMaxWidth(),
                    border = BorderStroke(1.dp, Amber),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Amber),
                ) {
                    Text("Проверить RTMP / SIP / WHIP (выход без сервера)", fontSize = 12.sp)
                }
                if (uiState.protocolCheckResult.isNotEmpty()) {
                    Surface(
                        color = BgDark,
                        shape = RoundedCornerShape(10.dp),
                        border = BorderStroke(1.dp, BorderDark),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            uiState.protocolCheckResult,
                            color = Color.White,
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                            modifier = Modifier.padding(10.dp),
                        )
                    }
                }
                if (uiState.checkResult.isNotEmpty()) {
                    Surface(
                        color = BgDark,
                        shape = RoundedCornerShape(10.dp),
                        border = BorderStroke(1.dp, BorderDark),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Text(
                            uiState.checkResult,
                            color = if (uiState.checkResult.startsWith("✓")) Emerald else if (uiState.checkResult.startsWith("✗")) Rose else Color.White,
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                            modifier = Modifier.padding(10.dp),
                        )
                    }
                }
            }
        }

        // 3. Подбор доменов *.ktalk.ru
        Card(
            colors = CardDefaults.cardColors(containerColor = CardDark),
            border = BorderStroke(1.dp, BorderDark),
            shape = RoundedCornerShape(16.dp),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Column(
                modifier = Modifier.padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text("Подбор доменов *.ktalk.ru", color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                Text(
                    "Ищет открытые поддомены (crt.sh + база), создаёт комнаты и собирает рабочий пак ссылок.",
                    color = TextMuted,
                    fontSize = 11.sp,
                )
                OutlinedTextField(
                    value = extraInput,
                    onValueChange = { extraInput = it },
                    label = { Text("Доп. домены или префиксы (опционально)") },
                    placeholder = { Text("например: school, demo.ktalk.ru", color = TextMuted) },
                    singleLine = false,
                    minLines = 1,
                    maxLines = 3,
                    modifier = Modifier.fillMaxWidth(),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedBorderColor = Cyan,
                        unfocusedBorderColor = BorderDark,
                        focusedTextColor = Color.White,
                        unfocusedTextColor = Color.White,
                    ),
                )
                Button(
                    onClick = { onDiscover(extraInput) },
                    enabled = !uiState.discoverRunning,
                    modifier = Modifier.fillMaxWidth(),
                    colors = ButtonDefaults.buttonColors(containerColor = Cyan, contentColor = Color(0xFF06121A)),
                ) {
                    Text(
                        if (uiState.discoverRunning) "Идёт поиск и проверка..." else "Найти домены и собрать пак",
                        fontWeight = FontWeight.Bold,
                    )
                }
                if (uiState.discoverStatus.isNotEmpty()) {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(uiState.discoverStatus, color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                        if (uiState.discoverTotal > 0) {
                            val prog = (uiState.discoverChecked.toFloat() / uiState.discoverTotal.toFloat()).coerceIn(0f, 1f)
                            LinearProgressIndicator(
                                progress = { prog },
                                modifier = Modifier.fillMaxWidth(),
                                color = Emerald,
                                trackColor = BorderDark,
                            )
                        }
                    }
                }
            }
        }

        if (uiState.discoveredDomains.isNotEmpty()) {
            Text(
                "Рабочий пак (${uiState.discoveredDomains.size})",
                color = Emerald,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
            )

            val recWorkers = listOf(12, 8, 6, 4, 2, 1).firstOrNull { it <= uiState.discoveredDomains.size } ?: 1
            Button(
                onClick = { onApplyBoth(packText, recWorkers) },
                modifier = Modifier.fillMaxWidth().height(44.dp),
                shape = RoundedCornerShape(10.dp),
                colors = ButtonDefaults.buttonColors(containerColor = Emerald, contentColor = BgDark),
            ) {
                Text("Применить везде (Сервер + Профиль + $recWorkers воркеров)", fontWeight = FontWeight.Bold, fontSize = 12.sp)
            }

            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                OutlinedButton(
                    onClick = {
                        copyText(context, packText)
                        showAppNotice("Пак скопирован (${uiState.discoveredDomains.size})")
                    },
                    modifier = Modifier.weight(1f),
                    border = BorderStroke(1.dp, Cyan.copy(alpha = 0.5f)),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Cyan),
                ) {
                    Text("Копировать", fontSize = 12.sp)
                }
                OutlinedButton(
                    onClick = { onApplyServer(packText) },
                    modifier = Modifier.weight(1f),
                    border = BorderStroke(1.dp, Emerald.copy(alpha = 0.5f)),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Emerald),
                ) {
                    Text("На сервер", fontSize = 12.sp)
                }
                OutlinedButton(
                    onClick = { onApplyClient(packText) },
                    modifier = Modifier.weight(1f),
                    border = BorderStroke(1.dp, Amber.copy(alpha = 0.5f)),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Amber),
                ) {
                    Text("В профиль", fontSize = 12.sp)
                }
            }

            uiState.discoveredDomains.forEach { item ->
                Surface(
                    color = CardDark,
                    shape = RoundedCornerShape(10.dp),
                    border = BorderStroke(1.dp, BorderDark),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        modifier = Modifier.padding(10.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(item.domain, color = Emerald, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                            Text(item.roomUrl, color = TextMuted, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
                        }
                        Text("${item.ms} ms", color = Cyan, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
                    }
                }
            }
        }
    }
}


