package com.wrtctun.client

import android.content.Intent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Code
import androidx.compose.material.icons.rounded.Dashboard
import androidx.compose.material.icons.rounded.Group
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material.icons.rounded.PowerSettingsNew
import androidx.compose.material.icons.rounded.Public
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Terminal
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ServerPanelScreen(
    srv: SavedServerEntry,
    onBack: () -> Unit,
    onUpdateSavedEntry: (SavedServerEntry) -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val pPort = srv.config.panelPort.ifBlank { "8088" }
    val pUrl = srv.config.panelUrl.ifBlank { "http://${srv.config.sshHost.trim()}:$pPort" }
    val pPass = srv.config.panelPass.ifBlank { srv.config.tunnelPassword }

    var activeTab by remember { mutableStateOf("dash") } // dash | clients | form | sys
    var loading by remember { mutableStateOf(true) }
    var errMsg by remember { mutableStateOf("") }
    var stats by remember { mutableStateOf<TunnelManager.PanelServerStats?>(null) }
    var clients by remember { mutableStateOf<List<TunnelManager.PanelDeviceItem>>(emptyList()) }
    var updInfo by remember { mutableStateOf<TunnelManager.ServerUpdateInfo?>(null) }

    val cpuHist = remember { mutableStateListOf<Float>() }
    val ramHist = remember { mutableStateListOf<Float>() }

    // Clients filter & dialogs
    var searchQ by remember { mutableStateOf("") }
    var statusFilter by remember { mutableStateOf("all") }
    var logsDev by remember { mutableStateOf<TunnelManager.PanelDeviceItem?>(null) }
    var delDev by remember { mutableStateOf<TunnelManager.PanelDeviceItem?>(null) }

    // Create / Edit form (defaults: all unlimited, auto 2 rooms)
    var editingId by remember { mutableStateOf<String?>(null) }
    var fName by remember { mutableStateOf("") }
    var fMode by remember { mutableStateOf("turn_direct") }
    var fWorkers by remember { mutableStateOf("4") }
    var fRooms by remember { mutableStateOf("") }
    var fGenCount by remember { mutableStateOf("2") }
    var fGenBusy by remember { mutableStateOf(false) }
    var fLimitGb by remember { mutableStateOf("0") }
    var fDays by remember { mutableStateOf("0") }
    var fMaxDev by remember { mutableStateOf("0") }
    var fReset by remember { mutableStateOf("never") }
    var fShowAdvanced by remember { mutableStateOf(false) }
    var fSaving by remember { mutableStateOf(false) }

    // System tab
    var sslDomain by remember(srv.id) { mutableStateOf(srv.config.panelDomain) }
    var sslBusy by remember { mutableStateOf(false) }
    var updBusy by remember { mutableStateOf(false) }
    var availCheckText by remember { mutableStateOf("") }

    suspend fun refreshAll(silent: Boolean = false) {
        if (!silent) loading = true
        val st = TunnelManager.fetchPanelStats(pUrl, pPass)
        stats = st
        if (st.ok) {
            errMsg = ""
            cpuHist.add(st.cpuPct.toFloat().coerceIn(0f, 100f))
            ramHist.add(st.ramPct.toFloat().coerceIn(0f, 100f))
            if (cpuHist.size > 30) cpuHist.removeAt(0)
            if (ramHist.size > 30) ramHist.removeAt(0)
            TunnelManager.fetchPanelClients(pUrl, pPass).onSuccess { clients = it }
        } else {
            errMsg = st.error
        }
        loading = false
    }

    LaunchedEffect(srv.id) {
        refreshAll(false)
        TunnelManager.checkPanelServerUpdate(pUrl, pPass).onSuccess { updInfo = it }
        while (true) {
            delay(3500)
            refreshAll(true)
        }
    }

    fun openNewForm() {
        editingId = null
        fName = ""
        fMode = "turn_direct"
        fWorkers = "4"
        fRooms = ""
        fLimitGb = "0"
        fDays = "0"
        fMaxDev = "0"
        fReset = "never"
        fShowAdvanced = false
        activeTab = "form"
    }

    fun openEditForm(d: TunnelManager.PanelDeviceItem) {
        editingId = d.id
        fName = d.name
        fMode = d.mode
        fWorkers = d.workers.toString()
        fRooms = d.roomUrl
        fLimitGb = if (d.limitGb == 0.0) "0" else d.limitGb.toString()
        val remDays = if (d.expiresAt > 0) ((d.expiresAt - System.currentTimeMillis() / 1000L) / 86400L).coerceAtLeast(1L).toString() else "0"
        fDays = remDays
        fMaxDev = d.maxDevices.toString()
        fReset = d.resetPeriod.ifBlank { "never" }
        fShowAdvanced = true
        activeTab = "form"
    }

    Column(modifier = Modifier.fillMaxSize()) {
        // Top Header
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            IconButton(onClick = onBack) {
                Icon(Icons.AutoMirrored.Rounded.ArrowBack, contentDescription = "Назад", tint = Color.White)
            }
            Column(modifier = Modifier.weight(1f)) {
                Text(srv.name, fontWeight = FontWeight.Bold, fontSize = 16.sp, color = Color.White, maxLines = 1, overflow = TextOverflow.Ellipsis)
                val statusLine = when {
                    stats?.ok == true && stats?.vpnPaused == true -> "VPN отключён для всех • ${stats?.latencyMs ?: 0} ms"
                    stats?.ok == true -> "Онлайн • ${stats?.latencyMs ?: 0} ms • v${stats?.serverVersion?.ifBlank { "1.1.7" }}"
                    loading -> "Подключение..."
                    else -> "Офлайн"
                }
                val dotColor = when {
                    stats?.ok == true && stats?.vpnPaused == true -> Amber
                    stats?.ok == true -> Emerald
                    else -> Rose
                }
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                    Box(Modifier.size(7.dp).background(dotColor, CircleShape))
                    Text(statusLine, fontSize = 11.sp, color = dotColor)
                }
            }
            IconButton(onClick = { scope.launch { refreshAll(false) } }) {
                Icon(Icons.Rounded.Refresh, contentDescription = "Обновить", tint = Color.White)
            }
            IconButton(onClick = { runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(pUrl))) } }) {
                Icon(Icons.Rounded.Public, contentDescription = "Браузер", tint = MaterialTheme.colorScheme.primary)
            }
        }

        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
        Column(
            modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            if (errMsg.isNotBlank()) {
                Surface(color = Rose.copy(alpha = 0.14f), shape = RoundedCornerShape(12.dp), border = BorderStroke(1.dp, Rose.copy(alpha = 0.45f)), modifier = Modifier.fillMaxWidth()) {
                    Text("Нет связи с панелью: $errMsg", color = Rose, fontSize = 12.sp, modifier = Modifier.padding(12.dp))
                }
            }

            when (activeTab) {
                "dash" -> {
                    if (updInfo?.hasUpdate == true) {
                        val u = updInfo!!
                        Surface(color = Emerald.copy(alpha = 0.14f), shape = RoundedCornerShape(14.dp), border = BorderStroke(1.dp, Emerald.copy(alpha = 0.5f)), modifier = Modifier.fillMaxWidth()) {
                            Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                Text("Доступно обновление ядра: v${u.latestVersion} (сейчас v${u.currentVersion})", color = Emerald, fontWeight = FontWeight.Bold, fontSize = 12.5.sp)
                                Button(
                                    enabled = !updBusy,
                                    onClick = {
                                        updBusy = true
                                        scope.launch {
                                            TunnelManager.triggerPanelServerUpdate(pUrl, pPass)
                                                .onSuccess { v -> showAppNotice("Обновлено до v$v!"); delay(4000); refreshAll(false) }
                                                .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                            updBusy = false
                                        }
                                    },
                                    modifier = Modifier.fillMaxWidth(),
                                    colors = ButtonDefaults.buttonColors(containerColor = Emerald, contentColor = Color.Black),
                                ) { Text(if (updBusy) "Обновление..." else "Скачать и обновить сейчас", fontWeight = FontWeight.Bold, fontSize = 12.sp) }
                            }
                        }
                    }

                    val st = stats
                    val cpuVal = (st?.cpuPct ?: 0.0).toFloat()
                    val ramVal = (st?.ramPct ?: 0.0).toFloat()
                    val stabVal = (st?.stabilityPct ?: 100.0).toFloat()
                    val onl = st?.usersOnline ?: 0
                    val maxTot = clients.size
                    val onlPct = if (maxTot > 0) (onl * 100f / maxTot).coerceIn(4f, 100f) else if (onl > 0) 100f else 5f

                    // 2x2 Circular Donut KPI Grid (no workers!)
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        DonutKpiBox("ЦП", "${"%.1f".format(cpuVal)}%", "Нагрузка", cpuVal, Cyan, Modifier.weight(1f))
                        DonutKpiBox("ПАМЯТЬ", "${"%.1f".format(ramVal)}%", "${(st?.ramUsedMb ?: 0.0).toInt()} / ${(st?.ramTotalMb ?: 0.0).toInt()} MB", ramVal, Color(0xFF8B5CF6), Modifier.weight(1f))
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        DonutKpiBox("СТАБИЛЬНОСТЬ", "${"%.1f".format(stabVal)}%", "Канал ядра", stabVal, Emerald, Modifier.weight(1f))
                        DonutKpiBox("ОНЛАЙН", if (maxTot > 0) "$onl / $maxTot" else "$onl", "Активно / Всего", onlPct, Amber, Modifier.weight(1f))
                    }

                    // Live Grafana-Style Area Chart (CPU & RAM)
                    AppSectionCard(contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                            Text("CPU & Память RAM (%)", fontWeight = FontWeight.Bold, fontSize = 13.sp, color = Color.White)
                            Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                                Text("● CPU ${String.format("%.0f", cpuHist.lastOrNull() ?: 0f)}%", fontSize = 10.5.sp, color = Cyan, fontWeight = FontWeight.SemiBold)
                                Text("● RAM ${String.format("%.0f", ramHist.lastOrNull() ?: 0f)}%", fontSize = 10.5.sp, color = Color(0xFFA855F7), fontWeight = FontWeight.SemiBold)
                            }
                        }
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(152.dp)
                                .background(Color(0xFF0B0F17), RoundedCornerShape(12.dp))
                                .padding(horizontal = 10.dp, vertical = 10.dp),
                        ) {
                            Canvas(modifier = Modifier.fillMaxSize()) {
                                val padL = 28.dp.toPx()
                                val w = (size.width - padL).coerceAtLeast(20f)
                                val h = size.height
                                val dash = androidx.compose.ui.graphics.PathEffect.dashPathEffect(floatArrayOf(8f, 8f))
                                for (g in 0..2) {
                                    val y = h * g / 2f
                                    drawLine(Color(0xFF1E293B), Offset(padL, y), Offset(padL + w, y), strokeWidth = 1.2f, pathEffect = dash)
                                }
                                for (v in 1..3) {
                                    val x = padL + w * v / 4f
                                    drawLine(Color(0xFF151C2C), Offset(x, 0f), Offset(x, h), strokeWidth = 1f)
                                }
                                fun drawSmoothArea(vals: List<Float>, col: Color) {
                                    if (vals.size < 2) return
                                    val pts = vals.mapIndexed { idx, v ->
                                        Offset(
                                            padL + (idx.toFloat() / (vals.size - 1).coerceAtLeast(1)) * w,
                                            h - (v / 100f).coerceIn(0f, 1f) * h,
                                        )
                                    }
                                    val linePath = Path().apply {
                                        moveTo(pts[0].x, pts[0].y)
                                        for (i in 0 until pts.size - 1) {
                                            val p0 = pts[(i - 1).coerceAtLeast(0)]
                                            val p1 = pts[i]
                                            val p2 = pts[i + 1]
                                            val p3 = pts[(i + 2).coerceAtMost(pts.size - 1)]
                                            cubicTo(
                                                p1.x + (p2.x - p0.x) / 6f,
                                                p1.y + (p2.y - p0.y) / 6f,
                                                p2.x - (p3.x - p1.x) / 6f,
                                                p2.y - (p3.y - p1.y) / 6f,
                                                p2.x,
                                                p2.y,
                                            )
                                        }
                                    }
                                    val fillPath = Path().apply {
                                        addPath(linePath)
                                        lineTo(pts.last().x, h)
                                        lineTo(pts.first().x, h)
                                        close()
                                    }
                                    drawPath(fillPath, Brush.verticalGradient(listOf(col.copy(alpha = 0.30f), Color.Transparent)))
                                    drawPath(linePath, col, style = Stroke(width = 4.5f, cap = StrokeCap.Round))
                                    val last = pts.last()
                                    drawCircle(col.copy(alpha = 0.28f), radius = 11f, center = last)
                                    drawCircle(Color.White, radius = 5f, center = last)
                                    drawCircle(col, radius = 5f, center = last, style = Stroke(width = 3f))
                                }
                                drawSmoothArea(ramHist, Color(0xFFA855F7))
                                drawSmoothArea(cpuHist, Cyan)
                            }
                            Column(
                                modifier = Modifier.height(132.dp),
                                verticalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text("100%", fontSize = 9.sp, color = TextMuted, fontFamily = FontFamily.Monospace)
                                Text("50%", fontSize = 9.sp, color = TextMuted, fontFamily = FontFamily.Monospace)
                                Text("0%", fontSize = 9.sp, color = TextMuted, fontFamily = FontFamily.Monospace)
                            }
                        }
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            Text("TX: ${formatBytes(st?.uplinkBytes ?: 0L)}", fontSize = 11.5.sp, color = TextMuted)
                            Text("RX: ${formatBytes(st?.downlinkBytes ?: 0L)}", fontSize = 11.5.sp, color = TextMuted)
                        }
                    }

                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Button(
                            onClick = { openNewForm() },
                            modifier = Modifier.weight(1f).height(44.dp),
                            shape = RoundedCornerShape(12.dp),
                        ) {
                            Icon(Icons.Rounded.Add, null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("Создать клиента", fontSize = 12.sp)
                        }
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    val nextPaused = !(stats?.vpnPaused ?: false)
                                    TunnelManager.togglePanelVpn(pUrl, pPass, nextPaused)
                                        .onSuccess {
                                            showAppNotice(if (nextPaused) "VPN-доступ отключён для всех" else "VPN-доступ включён")
                                            refreshAll(true)
                                        }
                                        .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                }
                            },
                            modifier = Modifier.height(44.dp),
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, if (stats?.vpnPaused == true) Emerald.copy(alpha = 0.7f) else Rose.copy(alpha = 0.7f)),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = if (stats?.vpnPaused == true) Emerald else Rose),
                        ) { Text(if (stats?.vpnPaused == true) "Включить VPN" else "Отключить VPN", fontSize = 12.sp, fontWeight = FontWeight.SemiBold) }
                    }
                    var dashLogsOpen by remember { mutableStateOf(false) }
                    AppSectionCard(contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth().clickable { dashLogsOpen = !dashLogsOpen },
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text("Логи сервера (${stats?.logs?.size ?: 0})", fontWeight = FontWeight.Bold, fontSize = 13.sp, color = Color.White)
                            Text(if (dashLogsOpen) "Свернуть ▲" else "Развернуть ▼", fontSize = 11.5.sp, color = MaterialTheme.colorScheme.primary)
                        }
                        AnimatedVisibility(visible = dashLogsOpen) {
                            ColorLogBox(
                                lines = stats?.logs ?: emptyList(),
                                onCopy = {
                                    copyText(context, (stats?.logs ?: emptyList()).joinToString("\n"))
                                    showAppNotice("Логи скопированы")
                                },
                            )
                        }
                    }
                }

                "clients" -> {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                        OutlinedTextField(
                            value = searchQ,
                            onValueChange = { searchQ = it },
                            placeholder = { Text("Поиск клиента...", fontSize = 12.sp) },
                            singleLine = true,
                            modifier = Modifier.weight(1f),
                        )
                        Button(onClick = { openNewForm() }, shape = RoundedCornerShape(12.dp), modifier = Modifier.height(52.dp)) {
                            Icon(Icons.Rounded.Add, null, modifier = Modifier.size(18.dp))
                        }
                    }

                    Row(modifier = Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf("all" to "Все", "active" to "Активные", "limit_reached" to "Лимит", "expired" to "Истекли", "disabled" to "Откл.").forEach { (k, l) ->
                            FilterChip(selected = statusFilter == k, onClick = { statusFilter = k }, label = { Text(l, fontSize = 11.sp) })
                        }
                    }

                    val filtered = clients.filter { d ->
                        val mq = searchQ.isBlank() || d.name.contains(searchQ, true) || d.mode.contains(searchQ, true) || d.pass.contains(searchQ, true)
                        val ms = statusFilter == "all" || d.status == statusFilter
                        mq && ms
                    }

                    if (filtered.isEmpty()) {
                        AppSectionCard(contentPadding = PaddingValues(18.dp)) {
                            Text("Нет подключений по выбранному фильтру", fontSize = 12.5.sp, color = TextMuted)
                        }
                    } else {
                        filtered.forEach { dev ->
                            val limBytes = if (dev.limitGb > 0) (dev.limitGb * 1024 * 1024 * 1024).toFloat() else 0f
                            val pct = if (limBytes > 0f) (dev.usedBytes / limBytes).coerceIn(0f, 1f) else 0f
                            val limTxt = if (dev.limitGb > 0) "${dev.limitGb} GB" else "Безлимит"
                            val devTxt = if (dev.maxDevices > 0) "${dev.maxDevices} устр." else "Безлимит"
                            Surface(color = CardDark, shape = RoundedCornerShape(14.dp), border = BorderStroke(1.dp, BorderDark), modifier = Modifier.fillMaxWidth()) {
                                Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        Text(dev.name, fontWeight = FontWeight.Bold, fontSize = 14.5.sp, color = Color.White, modifier = Modifier.weight(1f))
                                        Text(if (dev.enabled) dev.status else "отключён", fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = if (dev.enabled && dev.status == "active") Emerald else Rose)
                                    }
                                    Text("${dev.mode} • Макс: $devTxt" + if (dev.pass.isNotBlank()) " • 🔑 ${dev.pass}" else "", fontSize = 11.sp, color = TextMuted)
                                    if (limBytes > 0f) {
                                        LinearProgressIndicator(progress = { pct }, modifier = Modifier.fillMaxWidth().height(5.dp), color = MaterialTheme.colorScheme.primary, trackColor = Color(0xFF1E293B))
                                    }
                                    Text("Трафик: ${formatBytes(dev.usedBytes)} / $limTxt", fontSize = 11.sp, color = Color(0xFFCBD5E1))

                                    // Clean Icon Action Bar
                                    Row(
                                        modifier = Modifier.fillMaxWidth().padding(top = 2.dp),
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        ActionIconBtn(Icons.Rounded.Link, "Подписка", Cyan) {
                                            copyText(context, "${pUrl.trimEnd('/')}/sub/${dev.subHash}")
                                            showAppNotice("Подписка скопирована")
                                        }
                                        ActionIconBtn(Icons.Rounded.ContentCopy, "Ссылка", Emerald) {
                                            scope.launch {
                                                TunnelManager.fetchPanelClientUri(pUrl, pPass, dev.id)
                                                    .onSuccess { uri -> copyText(context, uri); showAppNotice("Ссылка wrtctun:// скопирована") }
                                                    .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                            }
                                        }
                                        ActionIconBtn(Icons.Rounded.Edit, "Редакт.", MaterialTheme.colorScheme.primary) { openEditForm(dev) }
                                        ActionIconBtn(Icons.Rounded.Terminal, "Логи", Color.White) { logsDev = dev }
                                        ActionIconBtn(Icons.Rounded.Refresh, "Сброс ГБ", TextMuted) {
                                            scope.launch { TunnelManager.panelClientAction(pUrl, pPass, "reset_traffic", dev.id); refreshAll(true) }
                                        }
                                        ActionIconBtn(Icons.Rounded.PowerSettingsNew, "Вкл/Выкл", if (dev.enabled) Amber else Emerald) {
                                            scope.launch { TunnelManager.panelClientAction(pUrl, pPass, "toggle", dev.id); refreshAll(true) }
                                        }
                                        ActionIconBtn(Icons.Rounded.Delete, "Удалить", Rose) { delDev = dev }
                                    }
                                }
                            }
                        }
                    }
                }

                "form" -> {
                    AppSectionCard(contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text(if (editingId == null) "Новое подключение" else "Редактировать подключение", fontWeight = FontWeight.Bold, fontSize = 15.sp, color = MaterialTheme.colorScheme.primary)
                        OutlinedTextField(value = fName, onValueChange = { fName = it }, label = { Text("Имя (напр. iPhone-15)") }, singleLine = true, modifier = Modifier.fillMaxWidth())

                        Text("Сервис", fontSize = 11.5.sp, color = TextMuted)
                        val isKtalk = fMode in listOf("media_video", "ws", "ws_turbo", "split_ws")
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                            FilterChip(selected = fMode == "turn_direct", onClick = { if (fMode != "turn_direct") { fMode = "turn_direct"; fRooms = "" } }, label = { Text("DION", fontSize = 12.sp) }, modifier = Modifier.weight(1f))
                            FilterChip(selected = fMode == "turn_postgres", onClick = { if (fMode != "turn_postgres") { fMode = "turn_postgres"; fRooms = "" } }, label = { Text("Jitsi", fontSize = 12.sp) }, modifier = Modifier.weight(1f))
                            FilterChip(selected = isKtalk, onClick = { if (!isKtalk) { fMode = "media_video"; fRooms = "" } }, label = { Text("Kontur.Talk", fontSize = 12.sp) }, modifier = Modifier.weight(1f))
                        }

                        if (editingId == null) {
                            Surface(color = Emerald.copy(alpha = 0.12f), shape = RoundedCornerShape(10.dp), border = BorderStroke(1.dp, Emerald.copy(alpha = 0.38f)), modifier = Modifier.fillMaxWidth()) {
                                Text("✓ Безлимит (ГБ, срок, устройства) + 2 звонка под выбранный метод создадутся автоматически!", color = Emerald, fontSize = 11.5.sp, modifier = Modifier.padding(10.dp))
                            }
                        }

                        OutlinedButton(
                            onClick = { fShowAdvanced = !fShowAdvanced },
                            modifier = Modifier.fillMaxWidth().height(40.dp),
                            shape = RoundedCornerShape(10.dp),
                        ) {
                            Icon(Icons.Rounded.Tune, null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text(if (fShowAdvanced) "Скрыть лимиты и звонки" else "Лимиты, сроки и звонки вручную", fontSize = 12.sp)
                        }

                        AnimatedVisibility(visible = fShowAdvanced) {
                            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                if (fMode in listOf("media_video", "ws", "ws_turbo", "split_ws")) {
                                    Text("Транспорт Kontur.Talk", fontSize = 11.5.sp, color = TextMuted)
                                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                        listOf("media_video" to "Видео (SFU)", "ws" to "WS", "ws_turbo" to "WS Турбо", "split_ws" to "Split WS").forEach { (m, l) ->
                                            FilterChip(selected = fMode == m, onClick = { fMode = m }, label = { Text(l, fontSize = 11.sp) })
                                        }
                                    }
                                }
                                OutlinedTextField(value = fRooms, onValueChange = { fRooms = it }, label = { Text("Ссылки на звонки (пусто = авто 2 шт.)") }, minLines = 2, modifier = Modifier.fillMaxWidth())
                                val curProv = when (fMode) {
                                    "turn_direct" -> "dion" to "DION"
                                    "turn_postgres" -> "jitsi" to "Jitsi"
                                    else -> "ktalk" to "Kontur.Talk"
                                }
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                    OutlinedTextField(value = fGenCount, onValueChange = { fGenCount = it.filter { c -> c.isDigit() }.take(2) }, label = { Text("Шт") }, singleLine = true, modifier = Modifier.width(68.dp))
                                    OutlinedButton(
                                        enabled = !fGenBusy,
                                        onClick = {
                                            fGenBusy = true
                                            scope.launch {
                                                TunnelManager.genPanelCalls(pUrl, pPass, curProv.first, (fGenCount.toIntOrNull() ?: 2).coerceIn(1, 10))
                                                    .onSuccess { list -> fRooms = list.joinToString(", ") }
                                                    .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                                fGenBusy = false
                                            }
                                        },
                                        modifier = Modifier.weight(1f).height(50.dp),
                                        shape = RoundedCornerShape(12.dp),
                                    ) {
                                        Text(if (fGenBusy) "Генерация..." else "Сгенерировать ${curProv.second}", fontSize = 12.sp)
                                    }
                                }
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                    OutlinedTextField(value = fLimitGb, onValueChange = { fLimitGb = it }, label = { Text("Лимит ГБ") }, singleLine = true, modifier = Modifier.weight(1f))
                                    FilterChip(selected = (fLimitGb.toDoubleOrNull() ?: 0.0) == 0.0, onClick = { fLimitGb = "0" }, label = { Text("Безлимит", fontSize = 11.sp) })
                                }
                                Text("Сброс трафика", fontSize = 11.5.sp, color = TextMuted)
                                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    listOf("never" to "Никогда", "daily" to "24ч", "weekly" to "7д", "monthly" to "30д").forEach { (rp, rl) ->
                                        FilterChip(selected = fReset == rp, onClick = { fReset = rp }, label = { Text(rl, fontSize = 11.sp) })
                                    }
                                }
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                    OutlinedTextField(value = fDays, onValueChange = { fDays = it.filter { c -> c.isDigit() } }, label = { Text("Срок (дней)") }, singleLine = true, modifier = Modifier.weight(1f))
                                    listOf("7" to "7д", "30" to "30д", "0" to "Бессрочно").forEach { (dv, dl) ->
                                        FilterChip(selected = fDays == dv, onClick = { fDays = dv }, label = { Text(dl, fontSize = 11.sp) })
                                    }
                                }
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                    OutlinedTextField(value = fMaxDev, onValueChange = { fMaxDev = it.filter { c -> c.isDigit() } }, label = { Text("Макс. устройств") }, singleLine = true, modifier = Modifier.weight(1f))
                                    FilterChip(selected = (fMaxDev.toIntOrNull() ?: 0) == 0, onClick = { fMaxDev = "0" }, label = { Text("Безлимит (0)", fontSize = 11.sp) })
                                }
                            }
                        }

                        Button(
                            enabled = !fSaving,
                            onClick = {
                                fSaving = true
                                scope.launch {
                                    val w = (fWorkers.toIntOrNull() ?: 4).coerceIn(1, 36)
                                    val gb = fLimitGb.toDoubleOrNull() ?: 0.0
                                    val days = fDays.toIntOrNull() ?: 0
                                    val maxD = (fMaxDev.toIntOrNull() ?: 0).coerceAtLeast(0)
                                    if (editingId == null) {
                                        TunnelManager.createPanelClient(pUrl, pPass, fName.trim().ifBlank { "Device" }, fMode, w, gb, days, maxD, fReset, fRooms.trim())
                                            .onSuccess { (subUrl, cfgJson) ->
                                                copyText(context, subUrl.ifBlank { cfgJson })
                                                showAppNotice("Создано! Подписка скопирована")
                                                activeTab = "clients"
                                                refreshAll(true)
                                            }
                                            .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                    } else {
                                        val expAt = if (days > 0) (System.currentTimeMillis() / 1000L) + days * 86400L else 0L
                                        TunnelManager.editPanelClient(pUrl, pPass, editingId!!, fName.trim(), fMode, w, gb, expAt, maxD, fReset, fRooms.trim())
                                            .onSuccess {
                                                showAppNotice("Изменения сохранены")
                                                editingId = null
                                                activeTab = "clients"
                                                refreshAll(true)
                                            }
                                            .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                    }
                                    fSaving = false
                                }
                            },
                            modifier = Modifier.fillMaxWidth().height(48.dp),
                            shape = RoundedCornerShape(12.dp),
                        ) {
                            Text(if (fSaving) "Создание..." else if (editingId == null) "Создать и скопировать подписку" else "Сохранить изменения", fontWeight = FontWeight.Bold)
                        }
                    }
                }

                "sys" -> {
                    AppSectionCard(contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("Проверка доступности панели", fontWeight = FontWeight.Bold, fontSize = 14.sp, color = Color.White)
                        Text("Адрес: $pUrl", fontSize = 11.5.sp, color = TextMuted)
                        if (availCheckText.isNotBlank()) Text(availCheckText, fontSize = 12.sp, color = if (availCheckText.startsWith("✓")) Emerald else Rose)
                        Button(
                            onClick = {
                                availCheckText = "Проверка..."
                                scope.launch {
                                    val res = TunnelManager.fetchPanelStats(pUrl, pPass)
                                    availCheckText = if (res.ok) "✓ Панель доступна! Ответ: ${res.latencyMs} ms • TLS: ${if (res.tlsEnabled) "HTTPS" else "HTTP"}"
                                    else "✕ Недоступна: ${res.error}"
                                }
                            },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(12.dp),
                        ) { Text("Проверить доступность сейчас") }
                    }

                    AppSectionCard(contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("Ядро сервера и автообновление", fontWeight = FontWeight.Bold, fontSize = 14.sp, color = Color.White)
                        updInfo?.let { u ->
                            Text("Текущая: v${u.currentVersion} • GitHub: v${u.latestVersion.ifBlank { "?" }}", fontSize = 12.sp, color = TextMuted)
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                Text("Автообновление с GitHub", fontSize = 13.sp, color = Color.White)
                                Switch(
                                    checked = u.autoUpdate,
                                    onCheckedChange = { on ->
                                        scope.launch {
                                            TunnelManager.setPanelAutoUpdate(pUrl, pPass, on).onSuccess { resOn -> updInfo = u.copy(autoUpdate = resOn) }
                                        }
                                    },
                                )
                            }
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            OutlinedButton(
                                onClick = { scope.launch { TunnelManager.checkPanelServerUpdate(pUrl, pPass).onSuccess { updInfo = it; showAppNotice("Последняя: v${it.latestVersion}") } } },
                                modifier = Modifier.weight(1f),
                            ) { Text("Проверить", fontSize = 12.sp) }
                            Button(
                                enabled = !updBusy,
                                onClick = {
                                    updBusy = true
                                    scope.launch {
                                        TunnelManager.triggerPanelServerUpdate(pUrl, pPass)
                                            .onSuccess { v -> showAppNotice("Обновлено до v$v!"); delay(4000); refreshAll(false) }
                                            .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                        updBusy = false
                                    }
                                },
                                modifier = Modifier.weight(1f),
                            ) { Text(if (updBusy) "..." else "Обновить ядро", fontSize = 12.sp) }
                        }
                    }

                    AppSectionCard(contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("Логи ядра сервера", fontWeight = FontWeight.Bold, fontSize = 14.sp, color = Color.White)
                        ColorLogBox(
                            lines = stats?.logs ?: emptyList(),
                            onCopy = {
                                copyText(context, (stats?.logs ?: emptyList()).joinToString("\n"))
                                showAppNotice("Логи скопированы")
                            },
                        )
                    }
                }
            }
        }
        } // end Box(weight 1f)

        // Sleek Bottom Navigation Bar for Panel
        Surface(
            color = CardDark,
            border = BorderStroke(1.dp, BorderDark),
            modifier = Modifier.fillMaxWidth(),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.SpaceEvenly,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                val navItems = listOf(
                    Triple("dash", "Обзор", Icons.Rounded.Dashboard),
                    Triple("clients", "Клиенты (${clients.size})", Icons.Rounded.Group),
                    Triple("form", if (editingId == null) "Создать" else "Редакт.", Icons.Rounded.Add),
                    Triple("sys", "Система", Icons.Rounded.Settings),
                )
                navItems.forEach { (id, lbl, ico) ->
                    val sel = activeTab == id
                    val tint = if (sel) MaterialTheme.colorScheme.primary else TextMuted
                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .background(if (sel) MaterialTheme.colorScheme.primary.copy(alpha = 0.14f) else Color.Transparent, RoundedCornerShape(12.dp))
                            .clickable { if (id == "form" && activeTab != "form") openNewForm() else activeTab = id }
                            .padding(vertical = 6.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        Icon(ico, contentDescription = lbl, tint = tint, modifier = Modifier.size(20.dp))
                        Text(lbl, fontSize = 10.5.sp, fontWeight = if (sel) FontWeight.Bold else FontWeight.Medium, color = tint, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }
        }
    }

    delDev?.let { d ->
        AlertDialog(
            onDismissRequest = { delDev = null },
            title = { Text("Удалить «${d.name}»?", fontWeight = FontWeight.Bold) },
            text = { Text("Подписка и статистика клиента будут удалены.") },
            confirmButton = {
                Button(
                    onClick = {
                        delDev = null
                        scope.launch { TunnelManager.panelClientAction(pUrl, pPass, "delete", d.id); refreshAll(true) }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = Rose, contentColor = Color.White),
                ) { Text("Удалить") }
            },
            dismissButton = { OutlinedButton(onClick = { delDev = null }) { Text("Отмена") } },
        )
    }

    logsDev?.let { d ->
        AlertDialog(
            onDismissRequest = { logsDev = null },
            title = { Text("Логи: ${d.name}", fontWeight = FontWeight.Bold) },
            text = {
                ColorLogBox(
                    lines = d.logs,
                    onCopy = {
                        copyText(context, d.logs.joinToString("\n"))
                        showAppNotice("Логи скопированы")
                    },
                )
            },
            confirmButton = { OutlinedButton(onClick = { logsDev = null }) { Text("Закрыть") } },
        )
    }
}

@Composable
private fun DonutKpiBox(title: String, value: String, sub: String, pct: Float, accent: Color, modifier: Modifier = Modifier) {
    Surface(color = CardDark, shape = RoundedCornerShape(14.dp), border = BorderStroke(1.dp, BorderDark), modifier = modifier) {
        Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Box(modifier = Modifier.size(46.dp), contentAlignment = Alignment.Center) {
                Canvas(modifier = Modifier.fillMaxSize()) {
                    val stroke = Stroke(width = 7f, cap = StrokeCap.Round)
                    drawArc(Color(0xFF1E293B), startAngle = 0f, sweepAngle = 360f, useCenter = false, style = stroke)
                    val sweep = (pct.coerceIn(2f, 100f) / 100f) * 360f
                    drawArc(accent, startAngle = -90f, sweepAngle = sweep, useCenter = false, style = stroke)
                }
            }
            Column(verticalArrangement = Arrangement.spacedBy(1.dp)) {
                Text(title, fontSize = 10.sp, fontWeight = FontWeight.Bold, color = TextMuted)
                Text(value, fontSize = 17.sp, fontWeight = FontWeight.ExtraBold, color = Color.White, maxLines = 1)
                Text(sub, fontSize = 10.sp, color = TextMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

@Composable
private fun ActionIconBtn(icon: ImageVector, desc: String, tint: Color, onClick: () -> Unit) {
    Box(
        modifier = Modifier
            .size(34.dp)
            .background(tint.copy(alpha = 0.14f), RoundedCornerShape(9.dp))
            .clickable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Icon(icon, contentDescription = desc, tint = tint, modifier = Modifier.size(17.dp))
    }
}

@Composable
private fun ColorLogBox(lines: List<String>, onCopy: () -> Unit) {
    val listState = rememberLazyListState()
    LaunchedEffect(lines.size) {
        if (lines.isNotEmpty()) {
            listState.animateScrollToItem(lines.lastIndex)
        }
    }
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 140.dp, max = 260.dp)
                .background(Color(0xFF060910), RoundedCornerShape(12.dp))
                .padding(10.dp),
        ) {
            if (lines.isEmpty()) {
                Text("Событий пока нет", fontFamily = FontFamily.Monospace, fontSize = 11.sp, color = TextMuted)
            } else {
                LazyColumn(state = listState, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    items(lines) { line ->
                        val isErr = line.contains("[ERR]", true) || line.contains("ошиб", true) || line.contains("fatal", true) || line.contains("failed", true) || line.contains("лимит", true) || line.contains("откл", true) || line.contains("истёк", true) || line.contains("истек", true)
                        val col = when {
                            isErr -> Rose
                            line.contains("Auth OK", true) || line.contains("Создан", true) || line.contains("Подключ", true) || line.contains("Включ", true) || line.contains("актив", true) -> Emerald
                            line.contains("[PANEL]", true) || line.contains("[SSL]", true) || line.contains("сброс", true) -> Cyan
                            else -> Color(0xFFCBD5E1)
                        }
                        Text(line, fontFamily = FontFamily.Monospace, fontSize = 10.8.sp, lineHeight = 14.sp, color = col)
                    }
                }
            }
        }
        if (lines.isNotEmpty()) {
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                OutlinedButton(onClick = onCopy, contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp), modifier = Modifier.height(30.dp)) {
                    Icon(Icons.Rounded.ContentCopy, null, modifier = Modifier.size(13.dp))
                    Spacer(Modifier.width(4.dp))
                    Text("Копировать логи", fontSize = 11.sp)
                }
            }
        }
    }
}
