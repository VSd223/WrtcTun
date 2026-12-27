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
import androidx.compose.foundation.layout.IntrinsicSize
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
fun TunnelTab(
    state: TunnelUiState,
    cfg: TunnelConfig,
    onChangeCfg: (TunnelConfig) -> Unit,
    onToggle: () -> Unit,
) {
    val context = LocalContext.current
    val accent by animateColorAsState(
        targetValue = when (state.status) {
            TunnelStatus.CONNECTED -> Emerald
            TunnelStatus.CONNECTING -> Amber
            TunnelStatus.ERROR -> Rose
            TunnelStatus.DISCONNECTED -> Cyan
        },
        label = "accent",
    )

    val pulse = rememberInfiniteTransition(label = "pulse")
    val scale by pulse.animateFloat(
        initialValue = 1f,
        targetValue = if (state.status == TunnelStatus.CONNECTING) 1.12f else 1.03f,
        animationSpec = infiniteRepeatable(tween(1100), RepeatMode.Reverse),
        label = "scale",
    )

    var showWorkers by remember { mutableStateOf(true) }
    var showQuickSetup by remember { mutableStateOf(true) }
    val buttonColor by animateColorAsState(
        targetValue = when (state.status) {
            TunnelStatus.CONNECTED, TunnelStatus.CONNECTING -> MaterialTheme.colorScheme.error
            else -> MaterialTheme.colorScheme.primary
        },
        animationSpec = tween(400),
        label = "btn_color",
    )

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
            Text(
                text = "WrtcTun",
                style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.ExtraBold),
                color = MaterialTheme.colorScheme.primary,
            )
            Surface(
                color = accent.copy(alpha = 0.14f),
                shape = RoundedCornerShape(50),
                border = BorderStroke(1.dp, accent.copy(alpha = 0.45f)),
            ) {
                Text(
                    text = cfg.wrtcMode.uppercase(),
                    color = accent,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
                )
            }
        }

        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = RoundedCornerShape(28.dp),
            color = lerp(MaterialTheme.colorScheme.surface, MaterialTheme.colorScheme.surfaceVariant, 0.12f),
            border = BorderStroke(
                1.2.dp,
                Brush.linearGradient(
                    listOf(
                        accent.copy(alpha = 0.55f),
                        MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f),
                        accent.copy(alpha = 0.30f),
                    ),
                ),
            ),
            shadowElevation = 4.dp,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Box(
                        modifier = Modifier.size(22.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (state.status == TunnelStatus.CONNECTED || state.status == TunnelStatus.CONNECTING) {
                            Box(
                                modifier = Modifier
                                    .size(22.dp)
                                    .scale(scale)
                                    .clip(CircleShape)
                                    .background(accent.copy(alpha = 0.28f)),
                            )
                        }
                        Box(
                            modifier = Modifier
                                .size(11.dp)
                                .clip(CircleShape)
                                .background(accent),
                        )
                    }
                    Column(modifier = Modifier.weight(1f, fill = false)) {
                        Text(
                            text = state.statusText,
                            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            text = when {
                                state.status == TunnelStatus.CONNECTED ->
                                    "↓ ${formatBytes(state.rxSpeedBps)}/s  ↑ ${formatBytes(state.txSpeedBps)}/s"
                                state.stepLabel.isNotEmpty() -> state.stepLabel
                                else -> "Готов к подключению"
                            },
                            style = MaterialTheme.typography.bodySmall,
                            color = accent,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
                if (state.tunIp.isNotEmpty()) {
                    Surface(
                        color = WDTTColors.connected.copy(alpha = 0.14f),
                        shape = RoundedCornerShape(12.dp),
                        border = BorderStroke(1.dp, WDTTColors.connected.copy(alpha = 0.35f)),
                    ) {
                        Text(
                            text = state.tunIp,
                            color = WDTTColors.connected,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                        )
                    }
                }
            }

            // 5-step pipeline indicator
            val stepNames = listOf("Комната", "Хост", "Хостинг", "Доступ", "Туннель")
            val cur = state.currentStep
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                stepNames.forEachIndexed { idx, label ->
                    val stepNum = idx + 1
                    val isDone = state.status == TunnelStatus.CONNECTED || (cur > stepNum)
                    val isActive = state.status == TunnelStatus.CONNECTING && cur == stepNum
                    val isFailed = state.status == TunnelStatus.ERROR && cur == stepNum
                    val dotColor = when {
                        isDone -> WDTTColors.connected
                        isFailed -> MaterialTheme.colorScheme.error
                        isActive -> WDTTColors.warning
                        else -> MaterialTheme.colorScheme.outlineVariant
                    }
                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        modifier = Modifier.weight(1f),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(18.dp)
                                .clip(CircleShape)
                                .background(dotColor.copy(alpha = if (isDone || isActive || isFailed) 0.22f else 0.35f)),
                            contentAlignment = Alignment.Center,
                        ) {
                            if (isDone) {
                                Icon(Icons.Rounded.Check, null, tint = WDTTColors.connected, modifier = Modifier.size(12.dp))
                            } else if (isFailed) {
                                Icon(Icons.Rounded.Close, null, tint = MaterialTheme.colorScheme.error, modifier = Modifier.size(12.dp))
                            } else {
                                Box(
                                    modifier = Modifier
                                        .size(if (isActive) 9.dp else 7.dp)
                                        .clip(CircleShape)
                                        .background(dotColor),
                                )
                            }
                        }
                        Spacer(Modifier.height(3.dp))
                        Text(
                            text = label,
                            fontSize = 9.sp,
                            maxLines = 1,
                            fontWeight = if (isActive || isDone) FontWeight.Bold else FontWeight.Normal,
                            color = if (isDone || isActive || isFailed) dotColor else MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    if (idx < stepNames.lastIndex) {
                        Box(
                            modifier = Modifier
                                .width(10.dp)
                                .height(2.dp)
                                .background(if (isDone) WDTTColors.connected else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                        )
                    }
                }
            }

            val rimColor = when (state.status) {
                TunnelStatus.CONNECTED -> WDTTColors.connected
                TunnelStatus.CONNECTING -> Amber
                TunnelStatus.ERROR -> Rose
                TunnelStatus.DISCONNECTED -> Cyan
            }
            val canClickToggle = state.status == TunnelStatus.CONNECTED ||
                state.status == TunnelStatus.CONNECTING ||
                (state.reconnectCooldownSec <= 0 && !state.pingRunning)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(17.dp))
                    .animatedPerimeterGlow(
                        cornerRadius = 17.dp,
                        glowColor = rimColor,
                        secondaryGlowColor = Color.White,
                        baseColor = rimColor.copy(alpha = 0.22f),
                        strokeWidth = 1.6.dp,
                        durationMs = 5200,
                    )
                    .padding(2.dp),
            ) {
                Button(
                    onClick = onToggle,
                    enabled = canClickToggle,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(54.dp),
                    shape = RoundedCornerShape(15.dp),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = buttonColor,
                        contentColor = Color.White,
                    ),
                ) {
                    if (state.status == TunnelStatus.CONNECTING) {
                        CircularProgressIndicator(
                            color = Color.White,
                            strokeWidth = 2.5.dp,
                            modifier = Modifier.size(20.dp),
                        )
                        Spacer(Modifier.width(10.dp))
                    } else {
                        Icon(
                            Icons.Rounded.PowerSettingsNew,
                            contentDescription = null,
                            modifier = Modifier.size(20.dp),
                        )
                        Spacer(Modifier.width(10.dp))
                    }
                    Text(
                        text = when (state.status) {
                            TunnelStatus.CONNECTED -> "Отключить туннель"
                            TunnelStatus.CONNECTING -> "Отменить подключение"
                            else -> when {
                                state.pingRunning -> "Идёт пинг-проверка…"
                                state.reconnectCooldownSec > 0 -> "Подождите ${state.reconnectCooldownSec}с…"
                                else -> "Подключиться"
                            }
                        },
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Bold,
                    )
                }
            }

            if (state.pingRunning && state.status != TunnelStatus.CONNECTED && state.status != TunnelStatus.CONNECTING) {
                OutlinedButton(
                    onClick = { TunnelManager.cancelPing() },
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(12.dp),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.6f)),
                ) {
                    Text(
                        "Прервать пинг",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
            }

            val exCount = cfg.excludedDomains.split(',', '\n', ';', ' ').count { it.trim().isNotEmpty() }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Surface(
                    color = if (cfg.excludeRuPack) WDTTColors.connected.copy(alpha = 0.14f)
                    else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                    shape = RoundedCornerShape(12.dp),
                    border = BorderStroke(
                        1.dp,
                        if (cfg.excludeRuPack) WDTTColors.connected.copy(alpha = 0.4f)
                        else Color.Transparent,
                    ),
                    modifier = Modifier
                        .weight(1f)
                        .clickable { onChangeCfg(cfg.copy(excludeRuPack = !cfg.excludeRuPack)) },
                ) {
                    Text(
                        text = if (cfg.excludeRuPack) "RU-пак: Вкл (+$exCount)"
                        else if (exCount > 0) "Исключения: $exCount"
                        else "Весь трафик в VPN",
                        color = if (cfg.excludeRuPack) WDTTColors.connected
                        else if (exCount > 0) MaterialTheme.colorScheme.primary
                        else MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                    )
                }
                Surface(
                    color = if (cfg.wrtcMode == "auto") MaterialTheme.colorScheme.primary.copy(alpha = 0.16f)
                    else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                    shape = RoundedCornerShape(12.dp),
                    border = BorderStroke(
                        1.dp,
                        if (cfg.wrtcMode == "auto") MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)
                        else Color.Transparent,
                    ),
                    modifier = Modifier.clickable {
                        val nextMode = if (cfg.wrtcMode == "auto") "turn_direct" else "auto"
                        onChangeCfg(cfg.copy(wrtcMode = nextMode))
                        if (nextMode == "turn_direct" && !cfg.roomUrl.contains("dion.vc", ignoreCase = true)) {
                            showAppNotice("Подбор 3 рабочих комнат DION…")
                            TunnelManager.autoGenerateWorkingRooms(
                                context = context,
                                cfg = cfg.copy(wrtcMode = "turn_direct", insecureTls = true),
                                providerFilter = "dion",
                                targetCount = 3,
                            ) { ok, packOrMsg ->
                                val rooms = packOrMsg.lineSequence().map { it.trim() }.filter { it.startsWith("http") }.distinct().toList()
                                if (ok && rooms.isNotEmpty()) {
                                    onChangeCfg(cfg.copy(wrtcMode = "turn_direct", roomUrl = rooms.joinToString(",")))
                                    showAppNotice("Готово: ${rooms.size} комнат DION")
                                }
                            }
                        } else if (nextMode != "turn_direct" && (cfg.roomUrl.isBlank() || cfg.roomUrl.contains("dion.vc", ignoreCase = true))) {
                            TunnelManager.generateKtalkRoom(context, cfg.copy(roomUrl = "wrtc://n4h2vol5.ktalk.ru/")) { newRoom ->
                                onChangeCfg(cfg.copy(wrtcMode = nextMode, roomUrl = newRoom))
                            }
                        }
                    },
                ) {
                    Text(
                        text = if (cfg.wrtcMode == "auto") "Авто-выбор: Вкл" else "Авто-выбор",
                        color = if (cfg.wrtcMode == "auto") MaterialTheme.colorScheme.primary
                        else MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                        modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                    )
                }
            }
            }
        }

        // Быстрый выбор метода подключения, транспорта, воркеров и RU-пака
        AppSectionCard(
            modifier = Modifier.animateContentSize(spring(dampingRatio = Spring.DampingRatioLowBouncy)),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { showQuickSetup = !showQuickSetup },
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(
                        Icons.Rounded.Tune,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.size(18.dp),
                    )
                    Text(
                        text = "Метод подключения",
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = MaterialTheme.colorScheme.onSurface,
                    )
                }
                Text(
                    text = if (showQuickSetup) "Свернуть" else "Выбрать",
                    color = MaterialTheme.colorScheme.primary,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                )
            }

            val hasDion = cfg.roomUrl.contains("dion.vc", ignoreCase = true)
            val hasPostgres = cfg.roomUrl.contains("postgrespro.ru", ignoreCase = true)
            val hasKtalk = cfg.roomUrl.contains("ktalk.ru", ignoreCase = true)
            LaunchedEffect(cfg.roomUrl) {
                val autoMode = TunnelManager.resolveModeForRoom(cfg.roomUrl, cfg.wrtcMode)
                if (autoMode != cfg.wrtcMode) {
                    onChangeCfg(cfg.copy(wrtcMode = autoMode))
                }
            }
            val ktalkModes = listOf(
                "media_video" to "Видео",
                "turbo_video" to "Видео Турбо",
                "split_video" to "Split Видео",
                "turn_video" to "TURN-Видео 1",
                "turn_cross" to "TURN-Кросс 2",
                "turn_tls" to "TURN-TLS",
                "turn_p2p" to "TURN-P2P",
                "ws" to "WS",
                "ws_turbo" to "WS Турбо",
                "split_ws" to "Split WS",
                "auto" to "Авто",
            )
            val modes = when {
                hasDion && !hasKtalk && !hasPostgres -> listOf("turn_direct" to "TURN (DION)")
                hasPostgres && !hasKtalk && !hasDion -> listOf("turn_postgres" to "TURN (Jitsi)")
                hasKtalk && !hasDion && !hasPostgres -> ktalkModes
                else -> listOf("turn_direct" to "TURN (DION)", "turn_postgres" to "TURN (Jitsi)") + ktalkModes
            }
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                modes.forEach { (m, label) ->
                    val selected = cfg.wrtcMode == m
                    FilterChip(
                        selected = selected,
                        onClick = {
                            if (m == "turn_postgres") {
                                val pgRoom = if (cfg.roomUrl.contains("postgrespro.ru", ignoreCase = true)) {
                                    cfg.roomUrl
                                } else {
                                    "wrtc://jitsi.postgrespro.ru/wt${(1000..9999).random()}"
                                }
                                onChangeCfg(cfg.copy(wrtcMode = "turn_postgres", roomUrl = pgRoom))
                                showAppNotice("Выбран TURN: Jitsi (Москва)")
                            } else {
                                onChangeCfg(cfg.copy(wrtcMode = m))
                            }
                            if (m == "turn_direct" && !cfg.roomUrl.contains("dion.vc", ignoreCase = true)) {
                                showAppNotice("Подбор 3 рабочих комнат DION…")
                                TunnelManager.autoGenerateWorkingRooms(
                                    context = context,
                                    cfg = cfg.copy(wrtcMode = "turn_direct", insecureTls = true),
                                    providerFilter = "dion",
                                    targetCount = 3,
                                ) { ok, packOrMsg ->
                                    val rooms = packOrMsg.lineSequence().map { it.trim() }.filter { it.startsWith("http") }.distinct().toList()
                                    if (ok && rooms.isNotEmpty()) {
                                        onChangeCfg(cfg.copy(wrtcMode = "turn_direct", roomUrl = rooms.joinToString(",")))
                                        showAppNotice("Готово: ${rooms.size} комнат DION")
                                    }
                                }
                            } else if (m != "turn_direct" && m != "turn_postgres" && (cfg.roomUrl.isBlank() || cfg.roomUrl.contains("dion.vc", ignoreCase = true) || cfg.roomUrl.contains("postgrespro.ru", ignoreCase = true))) {
                                TunnelManager.generateKtalkRoom(context, cfg.copy(roomUrl = "wrtc://n4h2vol5.ktalk.ru/")) { newRoom ->
                                    onChangeCfg(cfg.copy(wrtcMode = m, roomUrl = newRoom))
                                }
                            }
                        },
                        label = { Text(label, fontSize = 12.sp, fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium) },
                        leadingIcon = if (selected) {
                            { Icon(Icons.Rounded.Check, null, modifier = Modifier.size(14.dp)) }
                        } else null,
                        colors = FilterChipDefaults.filterChipColors(
                            selectedContainerColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.20f),
                            selectedLabelColor = MaterialTheme.colorScheme.primary,
                        ),
                    )
                }
            }

            if (showQuickSetup) {
                if (cfg.wrtcMode == "turn_direct" || cfg.wrtcMode == "turn_postgres") {
                    Text(
                        "Транспорт TURN:",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.Medium,
                    )
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        listOf("auto" to "Auto", "udp" to "UDP", "tcp" to "TCP/TLS", "both" to "UDP+TCP").forEach { (tp, tLabel) ->
                            val sel = cfg.turnProto == tp
                            FilterChip(
                                selected = sel,
                                onClick = { onChangeCfg(cfg.copy(turnProto = tp)) },
                                label = { Text(tLabel, fontSize = 11.sp) },
                                colors = FilterChipDefaults.filterChipColors(
                                    selectedContainerColor = WDTTColors.warning.copy(alpha = 0.20f),
                                    selectedLabelColor = WDTTColors.warning,
                                ),
                            )
                        }
                    }
                }

                val maxW = if (cfg.wrtcMode == "turn_direct" || cfg.wrtcMode == "turn_postgres") 36 else 16
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            "Потоки (воркеры)",
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                        )
                        Surface(
                            color = MaterialTheme.colorScheme.primary.copy(alpha = 0.16f),
                            shape = RoundedCornerShape(10.dp),
                        ) {
                            Text(
                                text = "${cfg.workers.coerceIn(1, maxW)}",
                                color = MaterialTheme.colorScheme.primary,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.Bold,
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 3.dp),
                            )
                        }
                    }
                    Slider(
                        value = cfg.workers.coerceIn(1, maxW).toFloat(),
                        onValueChange = { raw ->
                            val v = raw.roundToInt().coerceIn(1, maxW)
                            if (v != cfg.workers) onChangeCfg(cfg.copy(workers = v))
                        },
                        valueRange = 1f..maxW.toFloat(),
                        colors = SliderDefaults.colors(
                            thumbColor = MaterialTheme.colorScheme.primary,
                            activeTrackColor = MaterialTheme.colorScheme.primary,
                            inactiveTrackColor = MaterialTheme.colorScheme.surfaceVariant,
                        ),
                    )
                }

                val scopeRecon = rememberCoroutineScope()
                AnimatedVisibility(
                    visible = state.status == TunnelStatus.CONNECTED || state.status == TunnelStatus.CONNECTING,
                    enter = fadeIn() + expandVertically(),
                    exit = fadeOut() + shrinkVertically(),
                ) {
                    OutlinedButton(
                        onClick = {
                            scopeRecon.launch {
                                TunnelManager.stop(context)
                                kotlinx.coroutines.delay(450)
                                TunnelManager.start(context, cfg)
                            }
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(42.dp),
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.55f)),
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.primary),
                    ) {
                        Text("Применить метод и переподключить", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                    }
                }
            }
        }

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(IntrinsicSize.Min),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            StatCard(
                title = "Отправлено (TX)",
                value = formatBytes(state.txBytes),
                sub = "${formatBytes(state.txSpeedBps)}/с · ${state.txPackets} pkts",
                color = Cyan,
                icon = Icons.Rounded.ArrowUpward,
                modifier = Modifier.weight(1f).fillMaxHeight(),
            )
            StatCard(
                title = "Получено (RX)",
                value = formatBytes(state.rxBytes),
                sub = "${formatBytes(state.rxSpeedBps)}/с · ${state.rxPackets} pkts",
                color = Emerald,
                icon = Icons.Rounded.ArrowDownward,
                modifier = Modifier.weight(1f).fillMaxHeight(),
            )
        }

        Spacer(Modifier.height(12.dp))

        val totalW = if (state.totalWorkers > 0) state.totalWorkers else cfg.workers
        Card(
            modifier = Modifier
                .fillMaxWidth()
                .animateContentSize(spring(dampingRatio = Spring.DampingRatioLowBouncy)),
            colors = CardDefaults.cardColors(containerColor = CardDark),
            border = BorderStroke(1.dp, BorderDark),
            shape = RoundedCornerShape(18.dp),
        ) {
            Column(Modifier.padding(14.dp)) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { showWorkers = !showWorkers },
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(
                            modifier = Modifier
                                .size(8.dp)
                                .clip(CircleShape)
                                .background(if (state.activeWorkers > 0) Emerald else TextMuted),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            "Воркеры: ${state.activeWorkers} / $totalW",
                            color = Color.White,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                        )
                    }
                    if (state.workerStats.isNotEmpty()) {
                        Text(
                            if (showWorkers) "Скрыть" else "Показать",
                            color = Cyan,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                        )
                    }
                }
                if (showWorkers && state.workerStats.isNotEmpty()) {
                    Spacer(Modifier.height(10.dp))
                    state.workerStats.chunked(2).forEach { rowItems ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(bottom = 6.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            rowItems.forEach { w ->
                                Surface(
                                    modifier = Modifier.weight(1f),
                                    color = Color(0xFF0E131D),
                                    shape = RoundedCornerShape(8.dp),
                                    border = BorderStroke(
                                        1.dp,
                                        if (w.active) Emerald.copy(alpha = 0.25f) else BorderDark,
                                    ),
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 6.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                    ) {
                                        Row(verticalAlignment = Alignment.CenterVertically) {
                                            Box(
                                                modifier = Modifier
                                                    .size(6.dp)
                                                    .clip(CircleShape)
                                                    .background(if (w.active) Emerald else Amber),
                                            )
                                            Spacer(Modifier.width(5.dp))
                                            Text(
                                                "#${w.id}",
                                                color = Color.White,
                                                fontSize = 11.sp,
                                                fontFamily = FontFamily.Monospace,
                                                fontWeight = FontWeight.SemiBold,
                                            )
                                        }
                                        Column(horizontalAlignment = Alignment.End) {
                                            Text(
                                                "↑ ${formatBytes(w.txBytes)}",
                                                color = Cyan,
                                                fontSize = 10.sp,
                                                fontFamily = FontFamily.Monospace,
                                            )
                                            Text(
                                                "↓ ${formatBytes(w.rxBytes)}",
                                                color = Emerald,
                                                fontSize = 10.sp,
                                                fontFamily = FontFamily.Monospace,
                                            )
                                        }
                                    }
                                }
                            }
                            if (rowItems.size == 1) {
                                Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                }
            }
        }

        Spacer(Modifier.height(12.dp))

        Card(
            modifier = Modifier.fillMaxWidth(),
            colors = CardDefaults.cardColors(containerColor = CardDark),
            border = BorderStroke(1.dp, BorderDark),
        ) {
            Column(Modifier.padding(14.dp)) {
                Text("Активная комната / сервис", color = TextMuted, fontSize = 11.sp)
                Spacer(Modifier.height(4.dp))
                Text(
                    if (BuildConfig.CLIENT_ONLY) "Защищённый канал (скрыто)" else cfg.activeRoom.ifBlank { cfg.roomUrl },
                    color = Color.White,
                    fontSize = 11.5.sp,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(6.dp))
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Icon(Icons.Rounded.Dns, null, tint = Cyan, modifier = Modifier.size(15.dp))
                    Text(
                        "DNS: ${cfg.customDns.ifBlank { "77.88.8.8" }} • BWE: ${cfg.bweMode} • ${cfg.mimicMode}",
                        color = TextMuted,
                        fontSize = 11.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }

        val pm = remember { context.getSystemService(android.os.PowerManager::class.java) }
        val ignoringBattery = remember(state.status) {
            pm?.isIgnoringBatteryOptimizations(context.packageName) ?: true
        }
        if (!ignoringBattery) {
            Spacer(Modifier.height(10.dp))
            OutlinedButton(
                onClick = {
                    runCatching {
                        val intent = Intent(
                            android.provider.Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                            android.net.Uri.parse("package:${context.packageName}"),
                        )
                        context.startActivity(intent)
                    }
                },
                modifier = Modifier.fillMaxWidth(),
                border = BorderStroke(1.dp, Amber.copy(alpha = 0.6f)),
                colors = ButtonDefaults.outlinedButtonColors(contentColor = Amber),
            ) {
                Icon(Icons.Rounded.BatteryChargingFull, null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("Не отключать при блокировке экрана (Батарея)", fontSize = 12.sp)
            }
        }
    }
}


