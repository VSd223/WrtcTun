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
import androidx.compose.material.icons.rounded.DeleteForever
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
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.window.Dialog
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt


@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ServerTab(
    srvCfg: ServerDeployConfig,
    clientRooms: String,
    uiState: TunnelUiState,
    onChange: (ServerDeployConfig) -> Unit,
    onDeploy: (String?) -> Unit,
    onAction: (String) -> Unit,
    onApplyToClient: () -> Unit,
) {
    val context = LocalContext.current
    val shareUri = remember(srvCfg.roomUrl, srvCfg.tunnelPassword, srvCfg.profile, srvCfg.sshHost) {
        TunnelManager.buildShareConfigUri(srvCfg)
    }
    val roomItems = remember(srvCfg.roomUrl) {
        srvCfg.roomUrl.split(',', ';', '\n', '\r', ' ', '\t')
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .distinct()
    }
    var selectedRooms by remember(roomItems) { mutableStateOf(roomItems.toSet()) }
    var dionSlugInput by remember { mutableStateOf("") }
    var savedServers by remember { mutableStateOf(TunnelManager.loadSavedServers(context)) }
    var saveServerName by remember { mutableStateOf("") }
    val sshKeyPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) {
            runCatching {
                context.contentResolver.openInputStream(uri)?.bufferedReader()?.use { it.readText() } ?: ""
            }.onSuccess { pem ->
                if (pem.isNotBlank()) {
                    onChange(srvCfg.copy(sshKey = pem))
                    showAppNotice("SSH-ключ загружен (${pem.length} симв.)")
                } else {
                    showAppNotice("Файл ключа пуст")
                }
            }.onFailure { e ->
                showAppNotice("Ошибка чтения ключа: ${e.message}")
            }
        }
    }
    var hasPasscode by remember { mutableStateOf(TunnelManager.hasServerPasscode(context)) }
    var isServersUnlocked by remember { mutableStateOf(!TunnelManager.hasServerPasscode(context)) }
    var lockInput by remember { mutableStateOf("") }
    var lockErr by remember { mutableStateOf("") }
    var showPasscodeDialog by remember { mutableStateOf(false) }
    var newPasscodeInput by remember { mutableStateOf("") }
    var serverSubTab by remember { mutableStateOf("list") } // list | install
    var showAddChoiceDialog by remember { mutableStateOf(false) }
    var deletingServer by remember { mutableStateOf<SavedServerEntry?>(null) }
    var showAddPanelServer by remember { mutableStateOf(false) }
    var addSrvName by remember { mutableStateOf("") }
    var addSrvUrl by remember { mutableStateOf("") }
    var addSrvPass by remember { mutableStateOf("") }
    var managingServer by remember { mutableStateOf<SavedServerEntry?>(null) }
    var mgrStats by remember { mutableStateOf<TunnelManager.PanelServerStats?>(null) }
    var mgrClients by remember { mutableStateOf<List<TunnelManager.PanelDeviceItem>>(emptyList()) }
    var mgrLoading by remember { mutableStateOf(false) }
    var mgrErr by remember { mutableStateOf("") }
    var mgrShowCreate by remember { mutableStateOf(false) }
    var mgrDevName by remember { mutableStateOf("") }
    var mgrDevMode by remember { mutableStateOf("turn_direct") }
    var mgrDevWorkers by remember { mutableStateOf("4") }
    var mgrDevLimitGb by remember { mutableStateOf("50") }
    var mgrDevDays by remember { mutableStateOf("30") }
    var mgrDevMaxDev by remember { mutableStateOf("0") }
        var mgrDomain by remember(managingServer?.id) { mutableStateOf(managingServer?.config?.panelDomain ?: "") }
        var mgrTlsBusy by remember(managingServer?.id) { mutableStateOf(false) }
        var mgrDeleteTarget by remember { mutableStateOf<TunnelManager.PanelDeviceItem?>(null) }
        var mgrUpdateInfo by remember(managingServer?.id) { mutableStateOf<TunnelManager.ServerUpdateInfo?>(null) }
        var mgrUpdatingSrv by remember(managingServer?.id) { mutableStateOf(false) }
    var mgrDevReset by remember { mutableStateOf("never") }
    var mgrLogsDevice by remember { mutableStateOf<TunnelManager.PanelDeviceItem?>(null) }
    val mgrScope = rememberCoroutineScope()
    var ktalkSubMode by remember { mutableStateOf("all") } // all | selected
    var generatingTurnShare by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(vertical = 4.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "Серверы VPS",
                style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.ExtraBold),
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.weight(1f),
            )
            if (isServersUnlocked) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                    OutlinedButton(
                        onClick = {
                            newPasscodeInput = ""
                            showPasscodeDialog = true
                        },
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                        modifier = Modifier.height(34.dp),
                    ) {
                        Text(if (hasPasscode) "🔒 Пароль" else "🔓 Пароль", fontSize = 11.sp)
                    }
                    Button(
                        onClick = { showAddChoiceDialog = true },
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                        modifier = Modifier.height(34.dp),
                    ) {
                        Icon(Icons.Rounded.Add, null, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("Добавить хост", fontSize = 11.5.sp)
                    }
                }
            }
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

        if (!isServersUnlocked) {
            AppSectionCard(
                contentPadding = PaddingValues(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    "🔒 Доступ к серверам защищён",
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                    color = Color.White,
                )
                Text(
                    "Введите специальный пароль, чтобы открыть список сохранённых VPS и настройки.",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                OutlinedTextField(
                    value = lockInput,
                    onValueChange = { lockInput = it; lockErr = "" },
                    label = { Text("Специальный пароль") },
                    visualTransformation = PasswordVisualTransformation(),
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (lockErr.isNotBlank()) {
                    Text(lockErr, color = Rose, fontSize = 12.sp)
                }
                Button(
                    onClick = {
                        if (TunnelManager.verifyServerPasscode(context, lockInput)) {
                            isServersUnlocked = true
                            lockInput = ""
                            lockErr = ""
                        } else {
                            lockErr = "Неверный пароль"
                        }
                    },
                    modifier = Modifier.fillMaxWidth().height(44.dp),
                    shape = RoundedCornerShape(12.dp),
                ) {
                    Text("Разблокировать", fontWeight = FontWeight.Bold)
                }
            }
        } else {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                FilterChip(
                    selected = serverSubTab == "list",
                    onClick = { serverSubTab = "list" },
                    label = { Text("Мои серверы (${savedServers.size})", fontSize = 12.sp) },
                    modifier = Modifier.weight(1f),
                )
                FilterChip(
                    selected = serverSubTab == "install",
                    onClick = { serverSubTab = "install" },
                    label = { Text("Установить / SSH", fontSize = 12.sp) },
                    modifier = Modifier.weight(1f),
                )
            }

        if (serverSubTab == "list") {
        AppSectionCard(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        "Сохранённые VPS (${savedServers.size})",
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = MaterialTheme.colorScheme.primary,
                    )
                    Text(
                        if (hasPasscode) "Защищено паролем и Keystore AES-256" else "Шифрование Keystore AES-256",
                        fontSize = 10.5.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                OutlinedTextField(
                    value = saveServerName,
                    onValueChange = { saveServerName = it },
                    placeholder = { Text("Название (или IP)", fontSize = 12.sp) },
                    singleLine = true,
                    shape = RoundedCornerShape(14.dp),
                    modifier = Modifier.weight(1f),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedBorderColor = MaterialTheme.colorScheme.primary,
                        unfocusedBorderColor = MaterialTheme.colorScheme.outline.copy(alpha = 0.35f),
                        focusedTextColor = Color.White,
                        unfocusedTextColor = Color.White,
                    ),
                )
                Button(
                    onClick = {
                        val host = srvCfg.sshHost.trim()
                        if (host.isBlank()) {
                            showAppNotice("Сначала введите IP сервера")
                            return@Button
                        }
                        val label = saveServerName.trim().ifBlank { "$host:${srvCfg.sshPort.trim().ifBlank { "22" }}" }
                        val id = "${host}_${srvCfg.sshPort.trim().ifBlank { "22" }}"
                        val entry = SavedServerEntry(id = id, name = label, config = srvCfg)
                        val updated = savedServers.filterNot { it.id == id } + entry
                        savedServers = updated
                        TunnelManager.saveSavedServers(context, updated)
                        saveServerName = ""
                        showAppNotice("Сервер «$label» сохранён")
                    },
                    shape = RoundedCornerShape(14.dp),
                    modifier = Modifier.height(48.dp),
                ) {
                    Text("Сохранить", fontSize = 12.sp, fontWeight = FontWeight.Bold)
                }
            }
            if (savedServers.isNotEmpty()) {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    savedServers.forEach { entry ->
                        val isCurrent = srvCfg.sshHost.trim() == entry.config.sshHost.trim() &&
                            srvCfg.sshHost.isNotBlank()
                        Surface(
                            color = if (isCurrent) MaterialTheme.colorScheme.primary.copy(alpha = 0.14f)
                            else MaterialTheme.colorScheme.surface,
                            shape = RoundedCornerShape(14.dp),
                            border = BorderStroke(
                                1.dp,
                                if (isCurrent) MaterialTheme.colorScheme.primary.copy(alpha = 0.55f)
                                else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f),
                            ),
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    onChange(entry.config)
                                    showAppNotice("Загружен: ${entry.name}")
                                },
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 12.dp, vertical = 8.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = entry.name,
                                        color = if (isCurrent) MaterialTheme.colorScheme.primary else Color.White,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(
                                        text = "${entry.config.sshHost}:${entry.config.sshPort} • ${entry.config.serverMode}" +
                                            if (entry.config.deployPanel) " • Панель :8088" else " • Без панели",
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        fontSize = 11.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                                val pUrl = entry.config.panelUrl.ifBlank {
                                    if (entry.config.sshHost.isNotBlank()) "http://${entry.config.sshHost.trim()}:8088" else ""
                                }
                                if (pUrl.isNotBlank()) {
                                    OutlinedButton(
                                        onClick = {
                                            managingServer = entry
                                            mgrStats = null
                                            mgrClients = emptyList()
                                            mgrErr = ""
                                            mgrShowCreate = false
                                            mgrLoading = true
                                            val pass = entry.config.panelPass.ifBlank { entry.config.tunnelPassword }
                                            mgrScope.launch {
                                                val st = TunnelManager.fetchPanelStats(pUrl, pass)
                                                mgrStats = st
                                                if (!st.ok) {
                                                    mgrErr = st.error
                                                } else {
                                                    TunnelManager.fetchPanelClients(pUrl, pass).onSuccess {
                                                        mgrClients = it
                                                    }.onFailure {
                                                        mgrErr = it.message ?: "Ошибка загрузки устройств"
                                                    }
                                                }
                                                mgrLoading = false
                                            }
                                        },
                                        shape = RoundedCornerShape(10.dp),
                                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp),
                                        modifier = Modifier.height(30.dp).padding(end = 6.dp),
                                    ) {
                                        Text("Управлять", fontSize = 11.sp)
                                    }
                                }
                                OutlinedButton(
                                    onClick = {
                                        onChange(entry.config)
                                        serverSubTab = "install"
                                    },
                                    shape = RoundedCornerShape(10.dp),
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                                    modifier = Modifier.height(30.dp).padding(end = 4.dp),
                                ) {
                                    Text("SSH", fontSize = 11.sp)
                                }
                                IconButton(
                                    onClick = { deletingServer = entry },
                                    modifier = Modifier.size(32.dp),
                                ) {
                                    Icon(
                                        Icons.Rounded.Delete,
                                        contentDescription = "Удалить",
                                        tint = MaterialTheme.colorScheme.error.copy(alpha = 0.8f),
                                        modifier = Modifier.size(18.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        } // end if (serverSubTab == "list")

        if (serverSubTab == "install") {
        AppSectionCard(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(
                "Доступ к серверу (SSH)",
                style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                color = MaterialTheme.colorScheme.primary,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = srvCfg.sshHost,
                    onValueChange = { onChange(srvCfg.copy(sshHost = it)) },
                    label = { Text("IP сервера") },
                    singleLine = true,
                    shape = RoundedCornerShape(16.dp),
                    modifier = Modifier.weight(2f),
                    colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = MaterialTheme.colorScheme.primary, unfocusedBorderColor = MaterialTheme.colorScheme.outline.copy(alpha = 0.35f), focusedTextColor = Color.White, unfocusedTextColor = Color.White),
                )
                OutlinedTextField(
                    value = srvCfg.sshPort,
                    onValueChange = { onChange(srvCfg.copy(sshPort = it)) },
                    label = { Text("Порт") },
                    singleLine = true,
                    shape = RoundedCornerShape(16.dp),
                    modifier = Modifier.weight(1f),
                    colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = MaterialTheme.colorScheme.primary, unfocusedBorderColor = MaterialTheme.colorScheme.outline.copy(alpha = 0.35f), focusedTextColor = Color.White, unfocusedTextColor = Color.White),
                )
            }

            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(
                    value = srvCfg.sshUser,
                    onValueChange = { onChange(srvCfg.copy(sshUser = it)) },
                    label = { Text("SSH логин") },
                    singleLine = true,
                    shape = RoundedCornerShape(16.dp),
                    modifier = Modifier.weight(1f),
                    colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = MaterialTheme.colorScheme.primary, unfocusedBorderColor = MaterialTheme.colorScheme.outline.copy(alpha = 0.35f), focusedTextColor = Color.White, unfocusedTextColor = Color.White),
                )
                OutlinedTextField(
                    value = srvCfg.sshPass,
                    onValueChange = { onChange(srvCfg.copy(sshPass = it)) },
                    label = { Text(if (srvCfg.sshKey.isNotBlank()) "Passphrase (опц.)" else "SSH пароль") },
                    singleLine = true,
                    shape = RoundedCornerShape(16.dp),
                    visualTransformation = PasswordVisualTransformation(),
                    modifier = Modifier.weight(1.5f),
                    colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = MaterialTheme.colorScheme.primary, unfocusedBorderColor = MaterialTheme.colorScheme.outline.copy(alpha = 0.35f), focusedTextColor = Color.White, unfocusedTextColor = Color.White),
                )
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                OutlinedButton(
                    onClick = { sshKeyPicker.launch(arrayOf("*/*")) },
                    modifier = Modifier.weight(1f),
                    shape = RoundedCornerShape(12.dp),
                    border = BorderStroke(1.dp, if (srvCfg.sshKey.isNotBlank()) Emerald else Cyan.copy(alpha = 0.6f)),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = if (srvCfg.sshKey.isNotBlank()) Emerald else Cyan),
                ) {
                    Text(
                        if (srvCfg.sshKey.isNotBlank()) "✓ SSH-ключ загружен (${srvCfg.sshKey.length} б)" else "Загрузить SSH-ключ (.pem)",
                        fontSize = 11.sp,
                        maxLines = 1,
                    )
                }
                if (srvCfg.sshKey.isNotBlank()) {
                    OutlinedButton(
                        onClick = { onChange(srvCfg.copy(sshKey = "")) },
                        shape = RoundedCornerShape(12.dp),
                        border = BorderStroke(1.dp, Rose.copy(alpha = 0.6f)),
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = Rose),
                    ) {
                        Text("Убрать", fontSize = 11.sp)
                    }
                }
            }
        }

        AppSectionCard(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(
                "Режим установки и панель",
                style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                color = MaterialTheme.colorScheme.primary,
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f).padding(end = 12.dp)) {
                    Text(
                        "Устанавливать веб-панель (:8088)",
                        color = Color.White,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Text(
                        if (srvCfg.deployPanel) "Панель управления будет запущена на порту 8088"
                        else "Сервер установится без веб-панели",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 11.sp,
                    )
                }
                Switch(
                    checked = srvCfg.deployPanel,
                    onCheckedChange = { onChange(srvCfg.copy(deployPanel = it)) },
                    colors = SwitchDefaults.colors(
                        checkedThumbColor = Color.White,
                        checkedTrackColor = WDTTColors.connected,
                    ),
                )
            }
            if (srvCfg.deployPanel) {
                OutlinedTextField(
                    value = srvCfg.panelDomain,
                    onValueChange = { onChange(srvCfg.copy(panelDomain = it)) },
                    label = { Text("Домен панели (для SSL HTTPS, необяз.)") },
                    placeholder = { Text("vpn.example.com") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                )
                Surface(
                    color = Emerald.copy(alpha = 0.12f),
                    shape = RoundedCornerShape(10.dp),
                    border = BorderStroke(1.dp, Emerald.copy(alpha = 0.4f)),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Text(
                        "✓ Авто-установка с панелью: все протоколы (DION, Jitsi, SFU/WS) поднимутся сами без ввода ссылок. Клиенты и подписки создаются внутри панели!",
                        color = Emerald,
                        fontSize = 11.5.sp,
                        modifier = Modifier.padding(10.dp),
                    )
                }
            }
            if (!srvCfg.deployPanel) {
            Text("Какие режимы поднять на сервере:", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 11.sp)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf(
                    "turn_direct" to "DION (Только TURN :51821)",
                    "turn_postgres" to "Jitsi (Только TURN :51823)",
                    "sfu" to "Kontur.Talk (SFU)",
                    "all" to "Все методы (SFU + TURN)",
                ).forEach { (m, label) ->
                    val isSelected = if (m == "sfu") {
                        srvCfg.serverMode == "sfu"
                    } else {
                        srvCfg.serverMode == m
                    }
                    FilterChip(
                        selected = isSelected,
                        onClick = {
                            onChange(srvCfg.copy(serverMode = m))
                            if ((m == "sfu" || m == "all") && (srvCfg.roomUrl.isBlank() || srvCfg.roomUrl.contains("example.ktalk.ru") || srvCfg.roomUrl.contains("meet.pesochnitsa.net") || srvCfg.roomUrl.contains("brx1aoj3inyn"))) {
                                TunnelManager.generateKtalkRoom(context, TunnelConfig(roomUrl = "wrtc://n4h2vol5.ktalk.ru/")) { newRoom ->
                                    onChange(srvCfg.copy(serverMode = m, roomUrl = newRoom))
                                }
                            }
                        },
                        label = { Text(label) },
                        colors = FilterChipDefaults.filterChipColors(
                            selectedContainerColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.2f),
                            selectedLabelColor = MaterialTheme.colorScheme.primary,
                        ),
                    )
                }
            }
            if (srvCfg.serverMode == "sfu") {
                Text("Протокол для Kontur.Talk:", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 11.sp)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf("all" to "Все протоколы (Видео + WS)", "selected" to "Только выбранные").forEach { (k, lbl) ->
                        FilterChip(
                            selected = ktalkSubMode == k,
                            onClick = { ktalkSubMode = k },
                            label = { Text(lbl, fontSize = 11.sp) },
                        )
                    }
                }
            }
        }

        if (srvCfg.serverMode == "turn_direct") {
            Surface(
                color = Amber.copy(alpha = 0.1f),
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, Amber.copy(alpha = 0.35f)),
                modifier = Modifier.fillMaxWidth(),
            ) {
                Text(
                    "Для DION (Только TURN) серверу не нужно заходить в звонки — генерировать комнаты не нужно. Клиент сам укажет ссылку DION.",
                    color = Amber,
                    fontSize = 11.sp,
                    modifier = Modifier.padding(12.dp),
                )
            }
        } else {
            AppSectionCard(
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text(
                    "Комнаты Kontur.Talk",
                    style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.primary,
                )
                OutlinedTextField(
                    value = srvCfg.roomUrl,
                    onValueChange = { onChange(srvCfg.copy(roomUrl = it)) },
                    label = { Text("Комнаты .ktalk.ru (через запятую или с новой строки)") },
                    singleLine = false,
                    minLines = 2,
                    maxLines = 4,
                    shape = RoundedCornerShape(14.dp),
                    modifier = Modifier.fillMaxWidth(),
                    colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = Emerald, unfocusedBorderColor = BorderDark, focusedTextColor = Color.White, unfocusedTextColor = Color.White),
                )
                OutlinedButton(
                    onClick = {
                        val existingLines = srvCfg.roomUrl.lineSequence().map { it.trim() }.filter { it.isNotEmpty() }.toList()
                        val baseRoom = if (uiState.discoveredDomains.isNotEmpty()) {
                            val unused = uiState.discoveredDomains.firstOrNull { d ->
                                existingLines.none { it.contains(d.domain, ignoreCase = true) }
                            }
                            (unused ?: uiState.discoveredDomains[existingLines.size % uiState.discoveredDomains.size]).roomUrl
                        } else {
                            existingLines.firstOrNull()?.split(',')?.firstOrNull()?.trim()
                                ?.ifBlank { "wrtc://n4h2vol5.ktalk.ru/brx1aoj3inyn" }
                                ?: "wrtc://n4h2vol5.ktalk.ru/brx1aoj3inyn"
                        }
                        TunnelManager.generateKtalkRoom(context, TunnelConfig(roomUrl = baseRoom)) { newRoom ->
                            val existing = srvCfg.roomUrl.trim()
                            val updated = if (existing.isBlank()) newRoom else "$existing\n$newRoom"
                            onChange(srvCfg.copy(roomUrl = updated))
                        }
                    },
                    modifier = Modifier.fillMaxWidth().height(42.dp),
                    shape = RoundedCornerShape(14.dp),
                    border = BorderStroke(1.dp, Emerald.copy(alpha = 0.5f)),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Emerald),
                ) {
                    Text("+ Сгенерировать комнату .ktalk.ru", fontSize = 12.sp)
                }
                if (srvCfg.sshHost.isNotBlank() && srvCfg.roomUrl.isNotBlank()) {
                    OutlinedButton(
                        onClick = { onDeploy(srvCfg.roomUrl) },
                        enabled = !uiState.deployRunning,
                        modifier = Modifier.fillMaxWidth().height(44.dp),
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.55f)),
                    ) {
                        Text("Накатить комнаты на сервер / панель", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                    }
                }
            }
        }

        OutlinedTextField(
            value = srvCfg.tunnelPassword,
            onValueChange = { onChange(srvCfg.copy(tunnelPassword = it)) },
            label = { Text("Пароль туннеля (PSK)") },
            singleLine = true,
            visualTransformation = PasswordVisualTransformation(),
            shape = RoundedCornerShape(14.dp),
            modifier = Modifier.fillMaxWidth(),
            colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = Emerald, unfocusedBorderColor = BorderDark, focusedTextColor = Color.White, unfocusedTextColor = Color.White),
        )

        OutlinedButton(
            onClick = {
                val (_, pass) = TunnelManager.generateRandomRoomAndPass()
                onChange(srvCfg.copy(tunnelPassword = pass))
            },
            modifier = Modifier.fillMaxWidth().height(44.dp),
            shape = RoundedCornerShape(14.dp),
            border = BorderStroke(1.dp, Cyan.copy(alpha = 0.5f)),
            colors = ButtonDefaults.outlinedButtonColors(contentColor = Cyan),
        ) {
            Text("Сгенерировать случайный пароль (PSK)", fontSize = 12.sp)
        }

        } // end if (!srvCfg.deployPanel)

        var showUninstallConfirm by remember { mutableStateOf(false) }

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
                    "Установка и удаление на VPS",
                    style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.primary,
                )
                if (uiState.deployStatus.isNotBlank()) {
                    Text(
                        uiState.deployStatus,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 11.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            Button(
                onClick = {
                    if (srvCfg.deployPanel) {
                        var upd = srvCfg.copy(serverMode = "all")
                        if (upd.tunnelPassword.isBlank()) {
                            val (_, genPass) = TunnelManager.generateRandomRoomAndPass()
                            upd = upd.copy(tunnelPassword = genPass)
                        }
                        onChange(upd)
                    }
                    onDeploy(null)
                },
                enabled = !uiState.deployRunning,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(48.dp),
                shape = RoundedCornerShape(16.dp),
                colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.primary, contentColor = Color.White),
            ) {
                if (uiState.deployRunning) {
                    CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp, color = Color.White)
                    Spacer(Modifier.width(8.dp))
                }
                val deployLabel = if (srvCfg.deployPanel) {
                    "Установить панель и все протоколы"
                } else if (srvCfg.serverMode == "tcp_direct" || srvCfg.serverMode == "turn_direct" || roomItems.isEmpty()) {
                    "Установить и запустить сервер"
                } else {
                    "Установить выбранные (${selectedRooms.size}/${roomItems.size})"
                }
                Text(deployLabel, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }

            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf("status" to "Статус", "restart" to "Рестарт", "logs" to "Логи", "stop" to "Стоп").forEach { (act, label) ->
                    OutlinedButton(
                        onClick = { onAction(act) },
                        enabled = !uiState.deployRunning,
                        modifier = Modifier
                            .weight(1f)
                            .height(42.dp),
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 4.dp, vertical = 6.dp),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = 0.4f)),
                    ) {
                        Text(label, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                }
            }

            OutlinedButton(
                onClick = { showUninstallConfirm = true },
                enabled = !uiState.deployRunning && srvCfg.sshHost.isNotBlank(),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(44.dp),
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.error.copy(alpha = 0.6f)),
                colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.error),
            ) {
                Icon(Icons.Rounded.DeleteForever, null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(6.dp))
                Text("Удалить сервер и панель с VPS", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
            }
        }

        if (showUninstallConfirm) {
            AlertDialog(
                onDismissRequest = { showUninstallConfirm = false },
                title = { Text("Удалить сервер с VPS?") },
                text = { Text("Служба wrtctun-server, ядро, веб-панель и список устройств будут полностью удалены с ${srvCfg.sshHost}.") },
                confirmButton = {
                    Button(
                        onClick = {
                            showUninstallConfirm = false
                            onAction("uninstall")
                        },
                        colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                    ) {
                        Text("Удалить", color = Color.White)
                    }
                },
                dismissButton = {
                    TextButton(onClick = { showUninstallConfirm = false }) {
                        Text("Отмена")
                    }
                },
            )
        }

        // 1-click web panel button + persistent panel credentials (shown after install)
        val hasPanelReady = srvCfg.sshHost.isNotBlank() && srvCfg.deployPanel &&
            (srvCfg.panelInstalled || (srvCfg.panelUser.isNotBlank() && srvCfg.panelPass.isNotBlank()))
        if (hasPanelReady) {
            val panelTargetUrl = srvCfg.panelUrl.ifBlank { "http://${srvCfg.sshHost.trim()}:8088" }
            OutlinedButton(
                onClick = {
                    runCatching {
                        context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(panelTargetUrl)))
                    }
                },
                modifier = Modifier
                    .fillMaxWidth()
                    .height(48.dp),
                shape = RoundedCornerShape(16.dp),
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)),
                colors = ButtonDefaults.outlinedButtonColors(contentColor = MaterialTheme.colorScheme.primary),
            ) {
                Icon(Icons.Rounded.Public, null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("Открыть веб-панель сервера (:8088)", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }

            if (srvCfg.panelUser.isNotBlank() || srvCfg.panelPass.isNotBlank()) {
                Card(
                    modifier = Modifier.fillMaxWidth(),
                    colors = CardDefaults.cardColors(containerColor = CardDark),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)),
                ) {
                    Column(
                        modifier = Modifier.padding(12.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                "Данные входа в веб-панель",
                                color = MaterialTheme.colorScheme.primary,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                            )
                            TextButton(
                                onClick = {
                                    val all = "URL: $panelTargetUrl\nЛогин: ${srvCfg.panelUser}\nПароль: ${srvCfg.panelPass}"
                                    copyText(context, all)
                                    showAppNotice("Данные панели скопированы")
                                },
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                                modifier = Modifier.height(28.dp),
                            ) {
                                Icon(Icons.Rounded.ContentCopy, null, modifier = Modifier.size(14.dp))
                                Spacer(Modifier.width(4.dp))
                                Text("Скопировать всё", fontSize = 11.sp)
                            }
                        }
                        if (srvCfg.panelUser.isNotBlank()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        copyText(context, srvCfg.panelUser)
                                        showAppNotice("Логин скопирован")
                                    }
                                    .padding(vertical = 2.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text("Логин: ${srvCfg.panelUser}", color = MaterialTheme.colorScheme.onSurface, fontSize = 12.sp, fontFamily = FontFamily.Monospace)
                                Icon(Icons.Rounded.ContentCopy, null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(15.dp))
                            }
                        }
                        if (srvCfg.panelPass.isNotBlank()) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable {
                                        copyText(context, srvCfg.panelPass)
                                        showAppNotice("Пароль скопирован")
                                    }
                                    .padding(vertical = 2.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text("Пароль: ${srvCfg.panelPass}", color = MaterialTheme.colorScheme.onSurface, fontSize = 12.sp, fontFamily = FontFamily.Monospace)
                                Icon(Icons.Rounded.ContentCopy, null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(15.dp))
                            }
                        }
                    }
                }
            }
        }

        Card(
            modifier = Modifier
                .fillMaxWidth()
                .clickable {
                    copyText(context, shareUri)
                    showAppNotice("Конфиг скопирован!")
                },
            colors = CardDefaults.cardColors(containerColor = CardDark),
            border = BorderStroke(1.dp, Cyan.copy(alpha = 0.45f)),
        ) {
            Column(Modifier.padding(12.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("Выдать конфиг (нажмите, чтобы скопировать)", color = Cyan, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                    Row {
                        IconButton(
                            onClick = {
                                copyText(context, shareUri)
                                showAppNotice("Конфиг скопирован")
                            },
                            modifier = Modifier.size(28.dp),
                        ) {
                            Icon(Icons.Rounded.ContentCopy, null, tint = Cyan, modifier = Modifier.size(16.dp))
                        }
                        Spacer(Modifier.width(6.dp))
                        IconButton(
                            onClick = {
                                val send = Intent(Intent.ACTION_SEND).apply {
                                    type = "text/plain"
                                    putExtra(Intent.EXTRA_TEXT, shareUri)
                                }
                                context.startActivity(Intent.createChooser(send, "Выдать конфиг WrtcTun"))
                            },
                            modifier = Modifier.size(28.dp),
                        ) {
                            Icon(Icons.Rounded.Share, null, tint = Emerald, modifier = Modifier.size(16.dp))
                        }
                    }
                }
                Text(
                    shareUri,
                    color = Color(0xFFD1D5DB),
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(8.dp))
                if (srvCfg.serverMode == "all") {
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        OutlinedButton(
                            onClick = {
                                val ktalkOnly = srvCfg.roomUrl.split(',', ';', '\n', '\r', ' ', '\t')
                                    .map { it.trim() }
                                    .filter { it.isNotEmpty() && !it.contains("dion.vc", ignoreCase = true) && !it.contains("meet.pesochnitsa.net", ignoreCase = true) }
                                    .joinToString(",")
                                    .ifBlank { srvCfg.roomUrl }
                                val sfuUri = TunnelManager.buildShareConfigUri(srvCfg.copy(serverMode = "sfu", roomUrl = ktalkOnly))
                                copyText(context, sfuUri)
                                showAppNotice("Конфиг Kontur.Talk (SFU) скопирован")
                            },
                            modifier = Modifier.weight(1f),
                            shape = RoundedCornerShape(12.dp),
                            contentPadding = PaddingValues(horizontal = 4.dp, vertical = 6.dp),
                            border = BorderStroke(1.dp, Cyan.copy(alpha = 0.5f)),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = Cyan),
                        ) {
                            Text("SFU", fontSize = 11.sp, maxLines = 1)
                        }
                        OutlinedButton(
                            enabled = !generatingTurnShare,
                            onClick = {
                                generatingTurnShare = true
                                TunnelManager.autoGenerateWorkingRooms(
                                    context = context,
                                    cfg = TunnelConfig(wrtcMode = "turn_direct", insecureTls = true),
                                    providerFilter = "dion",
                                    targetCount = 3,
                                ) { ok, packOrMsg ->
                                    generatingTurnShare = false
                                    val rooms = packOrMsg.lineSequence().map { it.trim() }.filter { it.startsWith("http") }.distinct().toList()
                                    if (ok && rooms.isNotEmpty()) {
                                        val joinedRooms = rooms.joinToString(",")
                                        val turnUri = TunnelManager.buildShareConfigUri(srvCfg.copy(serverMode = "turn_direct", roomUrl = joinedRooms))
                                        copyText(context, turnUri)
                                        showAppNotice("Конфиг DION (${rooms.size} раб. ссылки) скопирован")
                                    } else {
                                        showAppNotice(packOrMsg.ifBlank { "Не удалось найти рабочие комнаты DION" }, long = true)
                                    }
                                }
                            },
                            modifier = Modifier.weight(1f),
                            shape = RoundedCornerShape(12.dp),
                            contentPadding = PaddingValues(horizontal = 4.dp, vertical = 6.dp),
                            border = BorderStroke(1.dp, Amber.copy(alpha = 0.5f)),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = Amber),
                        ) {
                            Text(if (generatingTurnShare) "Поиск…" else "TURN", fontSize = 11.sp, maxLines = 1)
                        }
                    }
                    Spacer(Modifier.height(6.dp))
                }
                OutlinedButton(
                    onClick = onApplyToClient,
                    modifier = Modifier.fillMaxWidth(),
                    border = BorderStroke(1.dp, Emerald.copy(alpha = 0.5f)),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Emerald),
                ) {
                    Text("Применить в клиент", fontSize = 12.sp)
                }
            }
        }

        if (uiState.deployStatus.isNotEmpty()) {
            Text(
                uiState.deployStatus,
                color = if (uiState.deployStatus.startsWith("Ошибка")) Rose else Emerald,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
            )
        }

        if (uiState.deployLogs.isNotEmpty()) {
            Card(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(220.dp),
                colors = CardDefaults.cardColors(containerColor = Color(0xFF060910)),
                border = BorderStroke(1.dp, BorderDark),
            ) {
                LazyColumn(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(3.dp),
                ) {
                    items(uiState.deployLogs) { l ->
                        Text(
                            l,
                            color = if (l.contains("ERR") || l.contains("ОШИБКА")) Rose else Color(0xFFD1D5DB),
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                        )
                    }
                }
            }
        }
        } // end if (serverSubTab == "install")
        } // end if (!isServersUnlocked) else
    }

    if (showAddChoiceDialog) {
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { showAddChoiceDialog = false },
            title = { Text("Добавить хост", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text("Выберите способ добавления сервера:", fontSize = 12.sp, color = TextMuted)
                    Button(
                        onClick = {
                            showAddChoiceDialog = false
                            addSrvName = ""
                            addSrvUrl = ""
                            addSrvPass = ""
                            showAddPanelServer = true
                        },
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(12.dp),
                    ) {
                        Text("Добавить готовый VPS (по панели)", fontSize = 12.5.sp)
                    }
                    OutlinedButton(
                        onClick = {
                            showAddChoiceDialog = false
                            serverSubTab = "install"
                        },
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(12.dp),
                    ) {
                        Text("Установить новый VPS (по SSH)", fontSize = 12.5.sp)
                    }
                }
            },
            confirmButton = {
                OutlinedButton(onClick = { showAddChoiceDialog = false }) { Text("Закрыть") }
            },
        )
    }

    if (showPasscodeDialog) {
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { showPasscodeDialog = false },
            title = { Text("Пароль на раздел «Серверы»", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        "Задайте специальный пароль для защиты списка VPS. Оставьте поле пустым, чтобы убрать пароль.",
                        fontSize = 12.sp,
                        color = TextMuted,
                    )
                    OutlinedTextField(
                        value = newPasscodeInput,
                        onValueChange = { newPasscodeInput = it },
                        label = { Text("Новый пароль (пусто = без пароля)") },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        TunnelManager.setServerPasscode(context, newPasscodeInput.trim())
                        hasPasscode = TunnelManager.hasServerPasscode(context)
                        showPasscodeDialog = false
                        showAppNotice(if (hasPasscode) "Пароль на серверы установлен" else "Пароль снят")
                    },
                ) { Text("Сохранить") }
            },
            dismissButton = {
                OutlinedButton(onClick = { showPasscodeDialog = false }) { Text("Отмена") }
            },
        )
    }

    val srvToDelete = deletingServer
    if (srvToDelete != null) {
        Dialog(onDismissRequest = { deletingServer = null }) {
            AppSectionCard(
                contentPadding = PaddingValues(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    "Удалить сервер?",
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                    color = WDTTColors.terminalRed,
                )
                Text(
                    "Сервер «${srvToDelete.name}» будет удалён из сохранённых.",
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    fontSize = 13.sp,
                )
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        onClick = { deletingServer = null },
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.weight(1f).height(44.dp),
                    ) {
                        Text("Отмена")
                    }
                    Button(
                        onClick = {
                            val updated = savedServers.filterNot { it.id == srvToDelete.id }
                            savedServers = updated
                            TunnelManager.saveSavedServers(context, updated)
                            deletingServer = null
                            showAppNotice("Сервер удалён")
                        },
                        shape = RoundedCornerShape(14.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                        modifier = Modifier.weight(1f).height(44.dp),
                    ) {
                        Text("Удалить", fontWeight = FontWeight.Bold, color = Color.White)
                    }
                }
            }
        }
    }

    if (showAddPanelServer) {
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { showAddPanelServer = false },
            title = { Text("Добавить установленный сервер", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = addSrvName,
                        onValueChange = { addSrvName = it },
                        label = { Text("Название (например: МСК VPS)") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    OutlinedTextField(
                        value = addSrvUrl,
                        onValueChange = { addSrvUrl = it },
                        label = { Text("URL панели (http(s)://ip:порт/путь)") },
                        placeholder = { Text("https://vpn.site.ru:8443/wt_xxxx") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    OutlinedTextField(
                        value = addSrvPass,
                        onValueChange = { addSrvPass = it },
                        label = { Text("Пароль панели") },
                        singleLine = true,
                        visualTransformation = PasswordVisualTransformation(),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        val u = addSrvUrl.trim().trimEnd('/')
                        if (u.isBlank() || !u.startsWith("http")) {
                            showAppNotice("Укажите полный http:// или https:// URL панели")
                            return@Button
                        }
                        val hostOnly = runCatching { java.net.URI(u).host ?: "" }.getOrDefault("")
                        val nm = addSrvName.trim().ifBlank { hostOnly.ifBlank { "WrtcTun VPS" } }
                        val id = "panel_${System.currentTimeMillis()}"
                        val entry = SavedServerEntry(
                            id = id,
                            name = nm,
                            config = ServerDeployConfig(
                                sshHost = hostOnly,
                                deployPanel = true,
                                panelUrl = u,
                                panelPass = addSrvPass.trim(),
                                panelInstalled = true,
                            ),
                        )
                        val updated = savedServers + entry
                        savedServers = updated
                        TunnelManager.saveSavedServers(context, updated)
                        showAddPanelServer = false
                        showAppNotice("Сервер добавлен (зашифровано Keystore)")
                    },
                ) { Text("Сохранить") }
            },
            dismissButton = {
                OutlinedButton(onClick = { showAddPanelServer = false }) { Text("Отмена") }
            },
        )
    }

    managingServer?.let { srv ->
        val pUrl = srv.config.panelUrl.ifBlank { "http://${srv.config.sshHost.trim()}:8088" }
        val pPass = srv.config.panelPass.ifBlank { srv.config.tunnelPassword }
        val reloadMgr = {
            mgrLoading = true
            mgrErr = ""
            mgrScope.launch {
                val st = TunnelManager.fetchPanelStats(pUrl, pPass)
                mgrStats = st
                if (!st.ok) {
                    mgrErr = st.error
                } else {
                    TunnelManager.fetchPanelClients(pUrl, pPass).onSuccess {
                        mgrClients = it
                    }.onFailure {
                        mgrErr = it.message ?: "Ошибка"
                    }
                    TunnelManager.checkPanelServerUpdate(pUrl, pPass).onSuccess { mgrUpdateInfo = it }
                }
                mgrLoading = false
            }
        }
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { managingServer = null },
            title = {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(srv.name, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                    Text(
                        if (mgrLoading) "…" else "Обновить",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.clickable { if (!mgrLoading) reloadMgr() },
                    )
                }
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 460.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    mgrUpdateInfo?.let { upd ->
                        if (upd.hasUpdate) {
                            Surface(
                                color = Emerald.copy(alpha = 0.14f),
                                shape = RoundedCornerShape(10.dp),
                                border = BorderStroke(1.dp, Emerald.copy(alpha = 0.5f)),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Text(
                                        "Доступно обновление сервера: v${upd.latestVersion} (сейчас v${upd.currentVersion})",
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = Emerald,
                                    )
                                    Button(
                                        enabled = !mgrUpdatingSrv,
                                        onClick = {
                                            mgrUpdatingSrv = true
                                            mgrScope.launch {
                                                TunnelManager.triggerPanelServerUpdate(pUrl, pPass)
                                                    .onSuccess { newV ->
                                                        showAppNotice("Сервер обновлён до v$newV! Перезапуск...")
                                                        kotlinx.coroutines.delay(4000)
                                                        reloadMgr()
                                                    }
                                                    .onFailure { err ->
                                                        if (srv.config.sshPass.isNotBlank() || srv.config.sshKey.isNotBlank()) {
                                                            TunnelManager.serverUpdateBinary(context, srv.config)
                                                            showAppNotice("Запущено обновление готового бинарника по SSH...")
                                                        } else {
                                                            showAppNotice("Ошибка обновления: ${err.message}")
                                                        }
                                                    }
                                                mgrUpdatingSrv = false
                                            }
                                        },
                                        modifier = Modifier.fillMaxWidth(),
                                        colors = ButtonDefaults.buttonColors(containerColor = Emerald, contentColor = Color.Black),
                                    ) {
                                        Text(if (mgrUpdatingSrv) "Скачивание и обновление..." else "Скачать и обновить сервер", fontSize = 12.sp, fontWeight = FontWeight.Bold)
                                    }
                                }
                            }
                        }
                        Surface(
                            color = MaterialTheme.colorScheme.surface,
                            shape = RoundedCornerShape(10.dp),
                            border = BorderStroke(1.dp, BorderDark),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 6.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(Modifier.weight(1f)) {
                                    Text("Ядро v${upd.currentVersion}", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = Color.White)
                                    Text("Автообновление с GitHub", fontSize = 10.sp, color = TextMuted)
                                }
                                Switch(
                                    checked = upd.autoUpdate,
                                    onCheckedChange = { on ->
                                        mgrScope.launch {
                                            TunnelManager.setPanelAutoUpdate(pUrl, pPass, on)
                                                .onSuccess { resOn ->
                                                    mgrUpdateInfo = upd.copy(autoUpdate = resOn)
                                                    showAppNotice(if (resOn) "Автообновление сервера включено" else "Автообновление отключено")
                                                }
                                                .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                        }
                                    },
                                )
                            }
                        }
                    }
                    if (mgrErr.isNotBlank()) {
                        Text(mgrErr, color = MaterialTheme.colorScheme.error, fontSize = 12.sp)
                    }
                    mgrStats?.takeIf { it.ok }?.let { st ->
                        Surface(
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
                            shape = RoundedCornerShape(12.dp),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                Text(
                                    "CPU: ${String.format("%.1f", st.cpuPct)}% • RAM: ${st.ramUsedMb.toInt()}/${st.ramTotalMb.toInt()} MB",
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = Color.White,
                                )
                                Text(
                                    "Онлайн: ${st.usersOnline} устр. • Воркеры: ${st.workersActive} • Стаб.: ${String.format("%.1f", st.stabilityPct)}%",
                                    fontSize = 11.5.sp,
                                    color = Emerald,
                                )
                                Text(
                                    "DION :${st.dionPort} • Jitsi :${st.jitsiPort} • TX/RX: ${formatBytes(st.uplinkBytes)} / ${formatBytes(st.downlinkBytes)}",
                                    fontSize = 11.sp,
                                    color = TextMuted,
                                )
                            }
                        }
                    }

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("Устройства (${mgrClients.size})", fontWeight = FontWeight.Bold, fontSize = 13.sp)
                        OutlinedButton(
                            onClick = { mgrShowCreate = !mgrShowCreate },
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp),
                            modifier = Modifier.height(30.dp),
                        ) {
                            Text(if (mgrShowCreate) "Скрыть" else "+ Устройство", fontSize = 11.sp)
                        }
                    }

                    if (mgrShowCreate) {
                        Surface(
                            color = MaterialTheme.colorScheme.surface,
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.4f)),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                OutlinedTextField(value = mgrDevName, onValueChange = { mgrDevName = it }, label = { Text("Имя") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    listOf("turn_direct" to "DION", "turn_postgres" to "Jitsi", "media_video" to "SFU").forEach { (mVal, mLbl) ->
                                        FilterChip(
                                            selected = mgrDevMode == mVal,
                                            onClick = { mgrDevMode = mVal },
                                            label = { Text(mLbl, fontSize = 11.sp) },
                                        )
                                    }
                                }
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    OutlinedTextField(value = mgrDevWorkers, onValueChange = { mgrDevWorkers = it }, label = { Text("Ворк.") }, singleLine = true, modifier = Modifier.weight(1f))
                                    OutlinedTextField(value = mgrDevLimitGb, onValueChange = { mgrDevLimitGb = it }, label = { Text("ГБ") }, singleLine = true, modifier = Modifier.weight(1f))
                                    OutlinedTextField(value = mgrDevDays, onValueChange = { mgrDevDays = it }, label = { Text("Дней") }, singleLine = true, modifier = Modifier.weight(1f))
                                    OutlinedTextField(value = mgrDevMaxDev, onValueChange = { mgrDevMaxDev = it }, label = { Text("Устр.") }, singleLine = true, modifier = Modifier.weight(1f))
                                }
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                    FilterChip(
                                        selected = (mgrDevMaxDev.toIntOrNull() ?: 0) == 0,
                                        onClick = { mgrDevMaxDev = "0" },
                                        label = { Text("Устр: Безлимит", fontSize = 11.sp) },
                                    )
                                    FilterChip(
                                        selected = (mgrDevLimitGb.toDoubleOrNull() ?: 0.0) == 0.0,
                                        onClick = { mgrDevLimitGb = "0" },
                                        label = { Text("ГБ: Безлимит", fontSize = 11.sp) },
                                    )
                                }
                                Button(
                                    onClick = {
                                        mgrScope.launch {
                                            val res = TunnelManager.createPanelClient(
                                                pUrl,
                                                pPass,
                                                mgrDevName.trim().ifBlank { "Phone" },
                                                mgrDevMode,
                                                mgrDevWorkers.toIntOrNull() ?: 4,
                                                mgrDevLimitGb.toDoubleOrNull() ?: 0.0,
                                                mgrDevDays.toIntOrNull() ?: 30,
                                                mgrDevMaxDev.toIntOrNull() ?: 0,
                                                mgrDevReset,
                                            )
                                            res.onSuccess { (subUrl, cfgJson) ->
                                                copyText(context, subUrl.ifBlank { cfgJson })
                                                showAppNotice("Создано! Подписка скопирована в буфер")
                                                mgrShowCreate = false
                                                mgrDevName = ""
                                                reloadMgr()
                                            }.onFailure {
                                                showAppNotice("Ошибка: ${it.message}")
                                            }
                                        }
                                    },
                                    modifier = Modifier.fillMaxWidth(),
                                ) { Text("Создать и скопировать подписку", fontSize = 12.sp) }
                            }
                        }
                    }

                    mgrClients.forEach { dev ->
                        Surface(
                            color = MaterialTheme.colorScheme.surface,
                            shape = RoundedCornerShape(10.dp),
                            border = BorderStroke(1.dp, BorderDark),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(dev.name, fontWeight = FontWeight.Bold, fontSize = 13.sp, color = Color.White, modifier = Modifier.weight(1f))
                                    Text(
                                        if (dev.enabled) dev.status else "выкл",
                                        fontSize = 11.sp,
                                        color = if (dev.enabled && dev.status == "active") Emerald else Rose,
                                    )
                                }
                                val limTxt = if (dev.limitGb > 0) "${dev.limitGb} GB" else "Безлимит"
                                val devTxt = if (dev.maxDevices > 0) "${dev.maxDevices} устр." else "Безлимит"
                                Text(
                                    "${dev.mode} • ${dev.workers}w • ${formatBytes(dev.usedBytes)}/$limTxt • Макс: $devTxt",
                                    fontSize = 11.sp,
                                    color = TextMuted,
                                )
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    Text(
                                        "Подписка",
                                        fontSize = 11.sp,
                                        color = Cyan,
                                        modifier = Modifier.clickable {
                                            val sub = "${pUrl.trimEnd('/')}/sub/${dev.subHash}"
                                            copyText(context, sub)
                                            showAppNotice("Подписка скопирована")
                                        },
                                    )
                                    Text(
                                        "JSON",
                                        fontSize = 11.sp,
                                        color = Emerald,
                                        modifier = Modifier.clickable {
                                            mgrScope.launch {
                                                TunnelManager.fetchPanelClientConfig(pUrl, pPass, dev.id)
                                                    .onSuccess { (_, jsonCfg) ->
                                                        copyText(context, jsonCfg)
                                                        showAppNotice("JSON-конфиг скопирован")
                                                    }
                                                    .onFailure { showAppNotice("Ошибка: ${it.message}") }
                                            }
                                        },
                                    )
                                    Text(
                                        "Логи (${dev.logs.size})",
                                        fontSize = 11.sp,
                                        color = MaterialTheme.colorScheme.primary,
                                        modifier = Modifier.clickable { mgrLogsDevice = dev },
                                    )
                                    Text(
                                        if (dev.enabled) "Выкл" else "Вкл",
                                        fontSize = 11.sp,
                                        color = Amber,
                                        modifier = Modifier.clickable {
                                            mgrScope.launch {
                                                TunnelManager.panelClientAction(pUrl, pPass, "toggle", dev.id)
                                                reloadMgr()
                                            }
                                        },
                                    )
                                    Text(
                                        "Сброс ГБ",
                                        fontSize = 11.sp,
                                        color = TextMuted,
                                        modifier = Modifier.clickable {
                                            mgrScope.launch {
                                                TunnelManager.panelClientAction(pUrl, pPass, "reset_traffic", dev.id)
                                                reloadMgr()
                                            }
                                        },
                                    )
                                    Text(
                                        "Удалить",
                                        fontSize = 11.sp,
                                        color = Rose,
                                        modifier = Modifier.clickable { mgrDeleteTarget = dev },
                                    )
                                }
                            }
                        }
                    }
                    Surface(
                        color = MaterialTheme.colorScheme.surface,
                        shape = RoundedCornerShape(10.dp),
                        border = BorderStroke(1.dp, BorderDark),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text("Домен и SSL-сертификат (HTTPS)", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = Color.White)
                            OutlinedTextField(
                                value = mgrDomain,
                                onValueChange = { mgrDomain = it },
                                label = { Text("Домен панели") },
                                placeholder = { Text("vpn.example.com") },
                                singleLine = true,
                                modifier = Modifier.fillMaxWidth(),
                            )
                            Button(
                                enabled = !mgrTlsBusy && mgrDomain.isNotBlank(),
                                onClick = {
                                    mgrTlsBusy = true
                                    mgrScope.launch {
                                        TunnelManager.issuePanelTls(pUrl, pPass, mgrDomain)
                                            .onSuccess { newUrl ->
                                                showAppNotice("SSL выпущен! Новый адрес: $newUrl")
                                                val updatedEntry = srv.copy(config = srv.config.copy(panelUrl = newUrl, panelDomain = mgrDomain.trim()))
                                                val updatedList = savedServers.map { if (it.id == srv.id) updatedEntry else it }
                                                savedServers = updatedList
                                                TunnelManager.saveSavedServers(context, updatedList)
                                            }
                                            .onFailure { err ->
                                                if (srv.config.sshPass.isNotBlank() || srv.config.sshKey.isNotBlank()) {
                                                    TunnelManager.serverIssueCert(context, srv.config, mgrDomain)
                                                    showAppNotice("Запущен выпуск SSL по SSH...")
                                                } else {
                                                    showAppNotice("Ошибка SSL: ${err.message}")
                                                }
                                            }
                                        mgrTlsBusy = false
                                    }
                                },
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                Text(if (mgrTlsBusy) "Выпуск SSL..." else "Выпустить SSL (Let's Encrypt)", fontSize = 12.sp)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                OutlinedButton(onClick = { managingServer = null }) { Text("Закрыть") }
            },
        )

        mgrDeleteTarget?.let { delDev ->
            androidx.compose.material3.AlertDialog(
                onDismissRequest = { mgrDeleteTarget = null },
                title = { Text("Удалить «${delDev.name}»?", fontWeight = FontWeight.Bold) },
                text = { Text("Ссылка подписки и статистика клиента будут удалены.") },
                confirmButton = {
                    Button(
                        onClick = {
                            mgrDeleteTarget = null
                            mgrScope.launch {
                                TunnelManager.panelClientAction(pUrl, pPass, "delete", delDev.id)
                                reloadMgr()
                                showAppNotice("Удалено: ${delDev.name}")
                            }
                        },
                        colors = ButtonDefaults.buttonColors(containerColor = Rose, contentColor = Color.White),
                    ) { Text("Удалить") }
                },
                dismissButton = {
                    OutlinedButton(onClick = { mgrDeleteTarget = null }) { Text("Отмена") }
                },
            )
        }
    }

    mgrLogsDevice?.let { dev ->
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { mgrLogsDevice = null },
            title = { Text("Логи: ${dev.name}", fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    if (dev.logs.isEmpty()) "Событий и ошибок пока нет" else dev.logs.joinToString("\n"),
                    fontFamily = FontFamily.Monospace,
                    fontSize = 11.sp,
                    modifier = Modifier.heightIn(max = 300.dp).verticalScroll(rememberScrollState()),
                )
            },
            confirmButton = {
                OutlinedButton(onClick = { mgrLogsDevice = null }) { Text("Закрыть") }
            },
        )
    }
}


