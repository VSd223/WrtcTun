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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.heightIn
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
import androidx.compose.runtime.CompositionLocalProvider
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
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt


class MainActivity : ComponentActivity() {
    private var importedCfgTrigger by mutableIntStateOf(0)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT),
        )
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            window.isNavigationBarContrastEnforced = false
        }
        if (BuildConfig.CLIENT_ONLY) {
            window.setFlags(
                android.view.WindowManager.LayoutParams.FLAG_SECURE,
                android.view.WindowManager.LayoutParams.FLAG_SECURE,
            )
        }
        handleIncomingIntent(intent)
        RuBlocklistManager.autoSyncInBackground(this)
        setContent {
            val sysCfg = LocalConfiguration.current
            val baseDensity = LocalDensity.current
            val widthScale = (sysCfg.screenWidthDp.toFloat() / 390f).coerceIn(0.84f, 1.04f)
            val adaptedDensity = Density(
                density = baseDensity.density * widthScale,
                fontScale = baseDensity.fontScale.coerceIn(0.90f, 1.05f),
            )
            CompositionLocalProvider(LocalDensity provides adaptedDensity) {
                MaterialTheme(
                    colorScheme = darkColorScheme(
                        background = BgDark,
                        surface = CardDark,
                        surfaceVariant = SurfaceVariantDark,
                        primary = Cyan,
                        primaryContainer = Color(0xFF1565C0),
                        secondary = Emerald,
                        tertiary = Color(0xFF26C6DA),
                        error = Rose,
                        outline = Color(0xFF475569),
                        outlineVariant = BorderDark,
                    ),
                ) {
                    WrtcTunApp(importedCfgTrigger = importedCfgTrigger)
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIncomingIntent(intent)
    }

    private fun handleIncomingIntent(intent: Intent?) {
        val data = intent?.dataString ?: return
        val parsed = TunnelManager.parseShareConfigUri(data) ?: return
        TunnelManager.saveConfig(this, parsed)
        importedCfgTrigger++
        Toast.makeText(this, "Конфиг импортирован по ссылке!", Toast.LENGTH_SHORT).show()
    }
}

@Composable
fun WrtcTunApp(importedCfgTrigger: Int = 0) {
    val context = LocalContext.current
    val uiState by TunnelManager.state.collectAsState()
    var cfg by remember { mutableStateOf(TunnelManager.loadConfig(context)) }
    var srvCfg by remember { mutableStateOf(TunnelManager.loadServerConfig(context)) }
    var tab by remember { mutableIntStateOf(0) }
    var pendingUpdate by remember { mutableStateOf<AppUpdateInfo?>(null) }
    var updatingApk by remember { mutableStateOf(false) }
    var updateProgress by remember { mutableIntStateOf(0) }

    LaunchedEffect(importedCfgTrigger) {
        if (importedCfgTrigger > 0) {
            cfg = TunnelManager.loadConfig(context)
            tab = 2
        }
    }

    LaunchedEffect(uiState.serverConfigVersion) {
        if (uiState.serverConfigVersion > 0L) {
            srvCfg = TunnelManager.loadServerConfig(context)
        }
    }

    val vpnLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.StartActivityForResult(),
    ) { res ->
        if (res.resultCode == Activity.RESULT_OK) {
            TunnelManager.start(context, cfg)
        }
    }

    val notifLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { }

    LaunchedEffect(Unit) {
        if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.TIRAMISU &&
            androidx.core.content.ContextCompat.checkSelfPermission(
                context,
                android.Manifest.permission.POST_NOTIFICATIONS,
            ) != android.content.pm.PackageManager.PERMISSION_GRANTED
        ) {
            notifLauncher.launch(android.Manifest.permission.POST_NOTIFICATIONS)
        }
        val upd = UpdateChecker.checkForUpdate()
        if (upd != null) {
            pendingUpdate = upd
            showAppNotice("Доступно обновление ${upd.tagName}!")
        }
    }

    val startOrStop = {
        if (uiState.status == TunnelStatus.CONNECTED || uiState.status == TunnelStatus.CONNECTING) {
            TunnelManager.stop(context)
        } else {
            val prep = VpnService.prepare(context)
            if (prep != null) {
                vpnLauncher.launch(prep)
            } else {
                TunnelManager.start(context, cfg)
            }
        }
    }

    val view = LocalView.current
    val scope = rememberCoroutineScope()
    val navItems = remember(cfg.showTestFeatures) {
        buildList {
            add(ProxyNavItem(0, "Туннель", Icons.Rounded.Shield))
            if (!BuildConfig.CLIENT_ONLY) {
                add(ProxyNavItem(1, "Сервер", Icons.Rounded.CloudUpload))
            }
            add(ProxyNavItem(2, "Профиль", Icons.Rounded.Tune))
            add(ProxyNavItem(3, "Настройки", Icons.Rounded.Settings))
            if (!BuildConfig.CLIENT_ONLY && cfg.showTestFeatures) {
                add(ProxyNavItem(4, "Тесты", Icons.Rounded.Science))
            }
            add(ProxyNavItem(5, "Логи", Icons.Rounded.Terminal))
        }
    }
    val pagerState = rememberPagerState(
        initialPage = navItems.indexOfFirst { it.id == tab }.coerceAtLeast(0),
        pageCount = { navItems.size },
    )

    LaunchedEffect(tab) {
        val targetPage = navItems.indexOfFirst { it.id == tab }
        if (targetPage in navItems.indices && pagerState.targetPage != targetPage) {
            pagerState.animateScrollToPage(
                page = targetPage,
                animationSpec = spring(
                    stiffness = Spring.StiffnessMediumLow,
                    dampingRatio = Spring.DampingRatioNoBouncy,
                ),
            )
        }
    }

    LaunchedEffect(pagerState.settledPage) {
        val pageId = navItems.getOrNull(pagerState.settledPage)?.id ?: return@LaunchedEffect
        if (tab != pageId) {
            tab = pageId
        }
    }

    Box(modifier = Modifier.fillMaxSize()) {
        AppBackdrop(modifier = Modifier.matchParentSize())

        Scaffold(
            contentWindowInsets = WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Top),
            containerColor = Color.Transparent,
        ) { pad ->
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(pad)
                    .consumeWindowInsets(pad),
            ) {
                HorizontalPager(
                    state = pagerState,
                    beyondViewportPageCount = 1,
                    modifier = Modifier
                        .fillMaxSize()
                        .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Bottom))
                        .padding(bottom = 96.dp),
                ) { pageIndex ->
                val currentTab = navItems.getOrNull(pageIndex)?.id ?: 0
                when (currentTab) {
                0 -> TunnelTab(
                    state = uiState,
                    cfg = cfg,
                    onChangeCfg = {
                        cfg = it
                        TunnelManager.saveConfig(context, it)
                    },
                    onToggle = startOrStop,
                )
                1 -> ServerTab(
                    srvCfg = srvCfg,
                    clientRooms = cfg.roomUrl,
                    uiState = uiState,
                    onChange = {
                        srvCfg = it
                        TunnelManager.saveServerConfig(context, it)
                    },
                    onDeploy = { selectedRooms -> TunnelManager.deployServer(context, TunnelManager.loadServerConfig(context), selectedRooms) },
                    onAction = { act -> TunnelManager.serverAction(context, TunnelManager.loadServerConfig(context), act) },
                    onApplyToClient = {
                        val host = srvCfg.sshHost.trim()
                        val hostKey = host.ifBlank { "local" }
                        val hostTitle = host.ifBlank { "Сервер" }
                        val existing = TunnelManager.loadSavedProfiles(context)
                        val allRooms = srvCfg.roomUrl.split(',', ';', '\n', '\r', ' ', '\t')
                            .map { it.trim() }
                            .filter { it.isNotEmpty() }
                        val dionRooms = allRooms.filter { it.contains("dion.vc", ignoreCase = true) }
                        val pesochnitsaRooms = allRooms.filter { it.contains("meet.pesochnitsa.net", ignoreCase = true) }
                        val ktalkRooms = allRooms.filterNot {
                            it.contains("dion.vc", ignoreCase = true) || it.contains("meet.pesochnitsa.net", ignoreCase = true)
                        }

                        if (srvCfg.serverMode == "all") {
                            val sfuMode = if (cfg.wrtcMode == "turn_direct" || cfg.wrtcMode == "tcp_direct") "media_video" else cfg.wrtcMode
                            val newEntries = mutableListOf<SavedProfileEntry>()
                            val idsToReplace = mutableSetOf("srv_$hostKey")
                            var primaryCfg: TunnelConfig? = null
                            var primaryId: String? = null

                            if (ktalkRooms.isNotEmpty() || pesochnitsaRooms.isEmpty()) {
                                val sfuCfg = cfg.copy(
                                    roomUrl = ktalkRooms.joinToString(",").ifBlank { cfg.roomUrl },
                                    password = srvCfg.tunnelPassword,
                                    profile = srvCfg.profile,
                                    wrtcMode = sfuMode,
                                    serverUdp = if (host.isNotBlank()) "$host:51820" else cfg.serverUdp,
                                )
                                val sfuId = "srv_${hostKey}_sfu"
                                idsToReplace.add(sfuId)
                                newEntries.add(SavedProfileEntry(id = sfuId, name = "$hostTitle • Kontur.Talk", config = sfuCfg))
                                primaryCfg = sfuCfg
                                primaryId = sfuId
                            }

                            if (pesochnitsaRooms.isNotEmpty()) {
                                val pCfg = cfg.copy(
                                    roomUrl = pesochnitsaRooms.joinToString(","),
                                    password = srvCfg.tunnelPassword,
                                    profile = srvCfg.profile,
                                    wrtcMode = "auto",
                                    serverUdp = if (host.isNotBlank()) "$host:51823" else cfg.serverUdp,
                                )
                                val pId = "srv_${hostKey}_pesochnitsa"
                                idsToReplace.add(pId)
                                newEntries.add(SavedProfileEntry(id = pId, name = "$hostTitle • Pesochnitsa", config = pCfg))
                                if (primaryCfg == null) {
                                    primaryCfg = pCfg
                                    primaryId = pId
                                }
                            }

                            val turnExistingRooms = dionRooms.ifEmpty {
                                cfg.roomUrl.split(',', ';', '\n', '\r', ' ', '\t')
                                    .map { it.trim() }
                                    .filter { it.contains("dion.vc", ignoreCase = true) }
                            }
                            val turnCfg = cfg.copy(
                                roomUrl = turnExistingRooms.joinToString(","),
                                password = srvCfg.tunnelPassword,
                                profile = srvCfg.profile,
                                wrtcMode = "turn_direct",
                                serverUdp = if (host.isNotBlank()) "$host:51821" else cfg.serverUdp,
                            )
                            val turnId = "srv_${hostKey}_turn"
                            idsToReplace.add(turnId)
                            newEntries.add(SavedProfileEntry(id = turnId, name = "$hostTitle • DION", config = turnCfg))

                            val jitsiRoom = "wrtc://jitsi.postgrespro.ru/wt${(100000..999999).random()}"
                            val jitsiCfg = cfg.copy(
                                roomUrl = jitsiRoom,
                                password = srvCfg.tunnelPassword,
                                profile = srvCfg.profile,
                                wrtcMode = "turn_postgres",
                                serverUdp = if (host.isNotBlank()) "$host:51823" else cfg.serverUdp,
                            )
                            val jitsiId = "srv_${hostKey}_jitsi"
                            idsToReplace.add(jitsiId)
                            newEntries.add(SavedProfileEntry(id = jitsiId, name = "$hostTitle • Jitsi", config = jitsiCfg))

                            val updated = existing.filterNot { it.id in idsToReplace } + newEntries
                            TunnelManager.saveSavedProfiles(context, updated)

                            val chosenCfg = primaryCfg ?: turnCfg
                            val chosenId = primaryId ?: turnId
                            cfg = chosenCfg
                            TunnelManager.saveConfig(context, chosenCfg)
                            TunnelManager.saveActiveProfileId(context, chosenId)

                            if (turnExistingRooms.isEmpty()) {
                                showAppNotice("Добавлено профилей: ${newEntries.size}, подбор 3 комнат DION…")
                                TunnelManager.autoGenerateWorkingRooms(
                                    context = context,
                                    cfg = turnCfg.copy(insecureTls = true),
                                    providerFilter = "dion",
                                    targetCount = 3,
                                ) { ok, packOrMsg ->
                                    val rooms = packOrMsg.lineSequence().map { it.trim() }.filter { it.startsWith("http") }.distinct().toList()
                                    if (ok && rooms.isNotEmpty()) {
                                        val foundRooms = rooms.joinToString(",")
                                        val curProfiles = TunnelManager.loadSavedProfiles(context)
                                        val patched = curProfiles.map {
                                            if (it.id == turnId) it.copy(config = it.config.copy(roomUrl = foundRooms)) else it
                                        }
                                        TunnelManager.saveSavedProfiles(context, patched)
                                        showAppNotice("Добавлено ${rooms.size} раб. комнат DION в профиль")
                                    }
                                }
                            } else {
                                showAppNotice("Добавлено отдельных профилей: ${newEntries.size}")
                            }
                        } else {
                            val isPesochnitsa = srvCfg.serverMode == "sfu" && pesochnitsaRooms.isNotEmpty()
                            val port = when {
                                srvCfg.serverMode == "tcp_direct" -> "51822"
                                srvCfg.serverMode == "turn_direct" -> "51821"
                                srvCfg.serverMode == "turn_postgres" -> "51823"
                                isPesochnitsa && ktalkRooms.isEmpty() -> "51823"
                                else -> "51820"
                            }
                            val nextMode = when (srvCfg.serverMode) {
                                "turn_direct" -> "turn_direct"
                                "turn_postgres" -> "turn_postgres"
                                "tcp_direct" -> "tcp_direct"
                                else -> if (cfg.wrtcMode == "turn_direct" || cfg.wrtcMode == "turn_postgres" || cfg.wrtcMode == "tcp_direct") "media_video" else cfg.wrtcMode
                            }
                            val newEntries = mutableListOf<SavedProfileEntry>()
                            val idsToReplace = mutableSetOf("srv_$hostKey")

                            if (srvCfg.serverMode == "sfu" && (ktalkRooms.isNotEmpty() && pesochnitsaRooms.isNotEmpty())) {
                                val kCfg = cfg.copy(
                                    roomUrl = ktalkRooms.joinToString(","),
                                    password = srvCfg.tunnelPassword,
                                    profile = srvCfg.profile,
                                    wrtcMode = nextMode,
                                    serverUdp = if (host.isNotBlank()) "$host:$port" else cfg.serverUdp,
                                )
                                val kId = "srv_${hostKey}_sfu"
                                idsToReplace.add(kId)
                                newEntries.add(SavedProfileEntry(id = kId, name = "$hostTitle • Kontur.Talk", config = kCfg))

                                val pCfg = cfg.copy(
                                    roomUrl = pesochnitsaRooms.joinToString(","),
                                    password = srvCfg.tunnelPassword,
                                    profile = srvCfg.profile,
                                    wrtcMode = "auto",
                                    serverUdp = if (host.isNotBlank()) "$host:51823" else cfg.serverUdp,
                                )
                                val pId = "srv_${hostKey}_pesochnitsa"
                                idsToReplace.add(pId)
                                newEntries.add(SavedProfileEntry(id = pId, name = "$hostTitle • Pesochnitsa", config = pCfg))

                                cfg = kCfg
                                TunnelManager.saveConfig(context, kCfg)
                                TunnelManager.saveActiveProfileId(context, kId)
                            } else {
                                val isPesochnitsaOnly = srvCfg.serverMode == "sfu" && pesochnitsaRooms.isNotEmpty() && ktalkRooms.isEmpty()
                                val targetRoomStr = when {
                                    srvCfg.serverMode == "turn_direct" -> dionRooms.joinToString(",").ifBlank { cfg.roomUrl }
                                    srvCfg.serverMode == "turn_postgres" -> {
                                        if (srvCfg.roomUrl.contains("postgrespro.ru", ignoreCase = true)) srvCfg.roomUrl
                                        else "wrtc://jitsi.postgrespro.ru/wt${(100000..999999).random()}"
                                    }
                                    isPesochnitsaOnly -> pesochnitsaRooms.joinToString(",")
                                    else -> srvCfg.roomUrl
                                }
                                val nextCfg = cfg.copy(
                                    roomUrl = targetRoomStr,
                                    password = srvCfg.tunnelPassword,
                                    profile = srvCfg.profile,
                                    wrtcMode = if (isPesochnitsaOnly) "media_video" else nextMode,
                                    serverUdp = if (host.isNotBlank()) "$host:$port" else cfg.serverUdp,
                                )
                                val profSuffix = if (isPesochnitsaOnly) "pesochnitsa" else srvCfg.serverMode
                                val profName = when {
                                    isPesochnitsaOnly -> "$hostTitle • Pesochnitsa"
                                    srvCfg.serverMode == "turn_postgres" -> "$hostTitle • Jitsi"
                                    srvCfg.serverMode == "turn_direct" -> "$hostTitle • DION"
                                    else -> "$hostTitle • ${srvCfg.serverMode}"
                                }
                                val profId = "srv_${hostKey}_$profSuffix"
                                idsToReplace.add(profId)
                                newEntries.add(SavedProfileEntry(id = profId, name = profName, config = nextCfg))

                                cfg = nextCfg
                                TunnelManager.saveConfig(context, nextCfg)
                                TunnelManager.saveActiveProfileId(context, profId)
                            }

                            val updated = existing.filterNot { it.id in idsToReplace } + newEntries
                            TunnelManager.saveSavedProfiles(context, updated)
                            showAppNotice(if (newEntries.size > 1) "Добавлено отдельных профилей: ${newEntries.size}" else "Конфиг применён и добавлен в Профили")
                        }
                        tab = 2
                    },
                )
                2 -> ProfileTab(
                    cfg = cfg,
                    srvHost = srvCfg.sshHost,
                    onChange = {
                        cfg = it
                        TunnelManager.saveConfig(context, it)
                    },
                )
                3 -> SettingsTab(
                    cfg = cfg,
                    onChange = {
                        cfg = it
                        TunnelManager.saveConfig(context, it)
                    },
                    onUpdateFound = { pendingUpdate = it },
                )
                4 -> TestsAndDomainsTab(
                    uiState = uiState,
                    cfg = cfg,
                    onChangeCfg = {
                        cfg = it
                        TunnelManager.saveConfig(context, it)
                    },
                    onCheck = { targetRoom -> TunnelManager.checkRoom(context, cfg, targetRoom) },
                    onCheckMediaOut = { targetRoom -> TunnelManager.checkMediaOut(context, cfg, targetRoom) },
                    onCheckProtocols = { targetRoom, modes -> TunnelManager.checkProtocols(context, cfg, targetRoom, modes) },
                    onDiscover = { extra -> TunnelManager.discoverKtalkDomains(context, extra, cfg) },
                    onApplyServer = { pack ->
                        srvCfg = srvCfg.copy(roomUrl = pack)
                        TunnelManager.saveServerConfig(context, srvCfg)
                        showAppNotice("Пак добавлен на вкладку Сервер")
                        tab = 1
                    },
                    onApplyClient = { pack ->
                        cfg = cfg.copy(roomUrl = pack)
                        TunnelManager.saveConfig(context, cfg)
                        showAppNotice("Пак добавлен в Профиль")
                        tab = 2
                    },
                    onApplyBoth = { pack, recWorkers ->
                        srvCfg = srvCfg.copy(roomUrl = pack)
                        TunnelManager.saveServerConfig(context, srvCfg)
                        cfg = cfg.copy(roomUrl = pack, workers = recWorkers)
                        TunnelManager.saveConfig(context, cfg)
                        showAppNotice("Пак применён на Сервер и Профиль (воркеров: $recWorkers)")
                        tab = 1
                    },
                )
                5 -> LogsTab(uiState.logs) { TunnelManager.clearLogs() }
                }
            }

            ProxyNavigationBar(
                navItems = navItems,
                pagerProgress = (pagerState.currentPage + pagerState.currentPageOffsetFraction)
                    .coerceIn(0f, (navItems.size - 1).coerceAtLeast(0).toFloat()),
                onTabSelected = { visualIndex ->
                    if (visualIndex !in navItems.indices) return@ProxyNavigationBar
                    view.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
                    scope.launch {
                        pagerState.animateScrollToPage(
                            page = visualIndex,
                            animationSpec = spring(
                                stiffness = Spring.StiffnessLow,
                                dampingRatio = 0.88f,
                            ),
                        )
                    }
                },
                modifier = Modifier.align(Alignment.BottomCenter),
            )

            AppNoticeOverlay(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Bottom))
                    .padding(bottom = 104.dp),
            )

            val upd = pendingUpdate
            if (upd != null) {
                androidx.compose.ui.window.Dialog(
                    onDismissRequest = { if (!updatingApk) pendingUpdate = null },
                ) {
                    AppSectionCard(
                        contentPadding = PaddingValues(18.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Text(
                            "Доступно обновление ${upd.tagName}",
                            color = MaterialTheme.colorScheme.primary,
                            fontSize = 16.sp,
                            fontWeight = FontWeight.Bold,
                        )
                        Text(
                            "Текущая: v${BuildConfig.VERSION_NAME} → Новая: v${upd.versionName}",
                            color = Color.White,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                        )
                        if (upd.releaseNotes.isNotBlank()) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(max = 260.dp)
                                    .verticalScroll(rememberScrollState()),
                            ) {
                                Text(
                                    upd.releaseNotes,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    fontSize = 12.sp,
                                )
                            }
                        }
                        if (updatingApk) {
                            LinearProgressIndicator(
                                progress = { updateProgress / 100f },
                                modifier = Modifier.fillMaxWidth().height(6.dp).clip(RoundedCornerShape(4.dp)),
                            )
                            Text(
                                "Загрузка APK: $updateProgress%",
                                color = MaterialTheme.colorScheme.primary,
                                fontSize = 12.sp,
                            )
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            OutlinedButton(
                                onClick = { pendingUpdate = null },
                                enabled = !updatingApk,
                                modifier = Modifier.weight(1f).height(42.dp),
                                shape = RoundedCornerShape(12.dp),
                            ) {
                                Text("Позже")
                            }
                            Button(
                                onClick = {
                                    if (updatingApk) return@Button
                                    updatingApk = true
                                    updateProgress = 0
                                    scope.launch {
                                        val res = UpdateChecker.downloadAndInstallApk(context, upd) { pct ->
                                            updateProgress = pct
                                        }
                                        updatingApk = false
                                        res.onSuccess {
                                            pendingUpdate = null
                                        }.onFailure { err ->
                                            showAppNotice("Ошибка загрузки: ${err.message}", long = true)
                                        }
                                    }
                                },
                                enabled = !updatingApk,
                                modifier = Modifier.weight(1.4f).height(42.dp),
                                shape = RoundedCornerShape(12.dp),
                            ) {
                                Text(if (updatingApk) "Загрузка..." else "Обновить")
                            }
                        }
                    }
                }
            }
        }
        }
    }
}


