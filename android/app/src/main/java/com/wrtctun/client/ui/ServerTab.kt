package com.wrtctun.client

import android.content.Intent
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.ArrowForward
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Dns
import androidx.compose.material.icons.rounded.Group
import androidx.compose.material.icons.rounded.Key
import androidx.compose.material.icons.rounded.Lock
import androidx.compose.material.icons.rounded.LockOpen
import androidx.compose.material.icons.rounded.Public
import androidx.compose.material.icons.rounded.Save
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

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
    var savedServers by remember(uiState.serverConfigVersion) { mutableStateOf(TunnelManager.loadSavedServers(context)) }

    // Passcode lock
    val hasPasscode = false
    val isServersUnlocked = true
    var lockInput by remember { mutableStateOf("") }
    var lockErr by remember { mutableStateOf("") }
    var showPasscodeDialog by remember { mutableStateOf(false) }
    var newPasscodeInput by remember { mutableStateOf("") }

    // Navigation: list -> hub -> install (or users modal)
    var screenMode by remember { mutableStateOf("list") } // list | hub | install
    var selectedServer by remember { mutableStateOf<SavedServerEntry?>(null) }
    var sshAuthMethod by remember { mutableStateOf(if (srvCfg.sshKey.isNotBlank()) "key" else "pass") }
    var showSecretsCard by remember { mutableStateOf(false) }
    var showUninstallConfirm by remember { mutableStateOf(false) }
    var showAddChoiceDialog by remember { mutableStateOf(false) }
    var deletingServer by remember { mutableStateOf<SavedServerEntry?>(null) }
    var confirmVpsWipe by remember { mutableStateOf(false) }

    // Add ready VPS dialog
    var showAddPanelServer by remember { mutableStateOf(false) }
    var addSrvName by remember { mutableStateOf("") }
    var addSrvUrl by remember { mutableStateOf("") }
    var addSrvUser by remember { mutableStateOf("") }
    var addSrvPass by remember { mutableStateOf("") }

    // Batch update dialog
    var showBatchUpdateDialog by remember { mutableStateOf(false) }
    var batchUpdating by remember { mutableStateOf(false) }
    var batchStatusText by remember { mutableStateOf("") }

    // Users & Subscriptions management modal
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
    var mgrDevReset by remember { mutableStateOf("never") }
    var mgrLogsDevice by remember { mutableStateOf<TunnelManager.PanelDeviceItem?>(null) }
    var mgrDeleteTarget by remember { mutableStateOf<TunnelManager.PanelDeviceItem?>(null) }
    var mgrDomain by remember(managingServer?.id) { mutableStateOf(managingServer?.config?.panelDomain ?: "") }
    var mgrTlsBusy by remember(managingServer?.id) { mutableStateOf(false) }
    var mgrUpdateInfo by remember(managingServer?.id) { mutableStateOf<TunnelManager.ServerUpdateInfo?>(null) }
    var mgrUpdatingSrv by remember(managingServer?.id) { mutableStateOf(false) }

    val mgrScope = rememberCoroutineScope()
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
            }.onFailure { e -> showAppNotice("Ошибка чтения ключа: ${e.message}") }
        }
    }

    val openManageUsers: (SavedServerEntry) -> Unit = { entry ->
        managingServer = entry
    }

    managingServer?.let { activeSrv ->
        ServerPanelScreen(
            srv = activeSrv,
            onBack = { managingServer = null },
            onUpdateSavedEntry = { updatedEntry ->
                val updatedList = savedServers.map { if (it.id == updatedEntry.id) updatedEntry else it }
                savedServers = updatedList
                selectedServer = updatedEntry
                managingServer = updatedEntry
                TunnelManager.saveSavedServers(context, updatedList)
            },
        )
        return
    }

    Box(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            if (!isServersUnlocked) {
                Text(
                    text = "Серверы",
                    style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.ExtraBold),
                    color = Color.White,
                )
                Text("Управление вашими VPS", fontSize = 12.sp, color = TextMuted)
                AppSectionCard(
                    contentPadding = PaddingValues(18.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Text("🔒 Раздел защищён паролем", fontWeight = FontWeight.Bold, fontSize = 15.sp, color = Color.White)
                    Text("Введите специальный пароль, чтобы открыть список серверов и настройки.", fontSize = 12.sp, color = TextMuted)
                    OutlinedTextField(
                        value = lockInput,
                        onValueChange = { lockInput = it; lockErr = "" },
                        label = { Text("Специальный пароль") },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    if (lockErr.isNotBlank()) Text(lockErr, color = Rose, fontSize = 12.sp)
                    Button(
                        onClick = {
                            if (TunnelManager.verifyServerPasscode(context, lockInput)) {
                                lockInput = ""
                                lockErr = ""
                            } else {
                                lockErr = "Неверный пароль"
                            }
                        },
                        modifier = Modifier.fillMaxWidth().height(46.dp),
                        shape = RoundedCornerShape(14.dp),
                    ) { Text("Разблокировать", fontWeight = FontWeight.Bold) }
                }
            } else if (screenMode == "list") {
                // WrtcTun Original Server Dashboard List
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "Серверы WrtcTun",
                            style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.ExtraBold),
                            color = MaterialTheme.colorScheme.primary,
                        )
                        Text(
                            if (hasPasscode) "🔒 Пароль + Keystore AES-256 • ${savedServers.size} шт." else "Keystore AES-256 • ${savedServers.size} шт.",
                            fontSize = 11.5.sp,
                            color = TextMuted,
                        )
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalAlignment = Alignment.CenterVertically) {
                        if (savedServers.isNotEmpty()) {
                            IconButton(onClick = { batchStatusText = ""; showBatchUpdateDialog = true }) {
                                Icon(Icons.Rounded.CloudUpload, contentDescription = "Обновить все", tint = Cyan)
                            }
                        }

                    }
                }

                // Top 2-button quick add strip (unique WrtcTun layout, no bottom FAB)
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(
                        onClick = {
                            selectedServer = null
                            onChange(ServerDeployConfig(deployPanel = true, roomUrl = "", panelPort = (15000..55000).random().toString()))
                            screenMode = "install"
                        },
                        modifier = Modifier.weight(1f).height(44.dp),
                        shape = RoundedCornerShape(14.dp),
                    ) {
                        Icon(Icons.Rounded.Add, null, modifier = Modifier.size(17.dp))
                        Spacer(Modifier.width(5.dp))
                        Text("Новый VPS", fontSize = 12.5.sp, fontWeight = FontWeight.Bold)
                    }
                    OutlinedButton(
                        onClick = {
                            addSrvName = ""
                            addSrvUrl = ""
                            addSrvUser = ""
                            addSrvPass = ""
                            showAddPanelServer = true
                        },
                        modifier = Modifier.weight(1f).height(44.dp),
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.5f)),
                    ) {
                        Text("+ Готовый VPS", fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold)
                    }
                }

                if (savedServers.isEmpty()) {
                    AppSectionCard(
                        contentPadding = PaddingValues(20.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text("Список серверов пуст", fontWeight = FontWeight.Bold, fontSize = 15.sp, color = Color.White)
                        Text(
                            "Нажмите «+ Новый VPS» для быстрой установки на чистый сервер или «+ Готовый VPS» для подключения к существующей панели.",
                            fontSize = 12.sp,
                            color = TextMuted,
                        )
                    }
                } else {
                    savedServers.forEach { entry ->
                        val pPort = entry.config.panelPort.ifBlank { "8088" }
                        val pUrl = entry.config.panelUrl.ifBlank {
                            if (entry.config.sshHost.isNotBlank()) "http://${entry.config.sshHost.trim()}:$pPort" else ""
                        }
                        val isHttps = pUrl.startsWith("https://")
                        Surface(
                            color = CardDark,
                            shape = RoundedCornerShape(16.dp),
                            border = BorderStroke(1.dp, BorderDark),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Row(
                                        modifier = Modifier.weight(1f),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                                    ) {
                                        Box(
                                            modifier = Modifier
                                                .width(4.dp)
                                                .height(34.dp)
                                                .background(if (entry.config.deployPanel) Emerald else Amber, RoundedCornerShape(99.dp)),
                                        )
                                        Column {
                                            Text(entry.name, fontWeight = FontWeight.Bold, fontSize = 15.sp, color = Color.White, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                            val metaTxt = buildString {
                                                append(entry.config.sshHost.ifBlank { pUrl })
                                                if (entry.config.deployPanel) append(" • ${if (isHttps) "HTTPS" else "HTTP"} :$pPort")
                                                else append(" • Без панели")
                                            }
                                            Text(metaTxt, fontSize = 11.5.sp, color = TextMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        }
                                    }
                                    IconButton(onClick = { deletingServer = entry }, modifier = Modifier.size(30.dp)) {
                                        Icon(Icons.Rounded.Delete, contentDescription = "Удалить", tint = Rose.copy(alpha = 0.85f), modifier = Modifier.size(18.dp))
                                    }
                                }
                                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    if (entry.config.deployPanel && pUrl.isNotBlank()) {
                                        Button(
                                            onClick = { openManageUsers(entry) },
                                            modifier = Modifier.weight(1f).height(36.dp),
                                            shape = RoundedCornerShape(10.dp),
                                            contentPadding = PaddingValues(horizontal = 10.dp),
                                        ) {
                                            Text("Панель управления", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                                        }
                                        IconButton(
                                            onClick = { runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(pUrl))) } },
                                            modifier = Modifier.size(36.dp).background(MaterialTheme.colorScheme.primary.copy(alpha = 0.14f), RoundedCornerShape(10.dp)),
                                        ) {
                                            Icon(Icons.Rounded.Public, contentDescription = "Браузер", tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                                        }
                                    }
                                    OutlinedButton(
                                        onClick = {
                                            selectedServer = entry
                                            onChange(entry.config)
                                            sshAuthMethod = if (entry.config.sshKey.isNotBlank()) "key" else "pass"
                                            screenMode = "install"
                                        },
                                        modifier = if (entry.config.deployPanel) Modifier.height(36.dp) else Modifier.weight(1f).height(36.dp),
                                        shape = RoundedCornerShape(10.dp),
                                        contentPadding = PaddingValues(horizontal = 12.dp),
                                    ) {
                                        Text("SSH / Настройка", fontSize = 11.5.sp)
                                    }
                                }
                            }
                        }
                    }
                }
                        } else {
                // WrtcTun Clean Install / SSH Configuration Screen
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        IconButton(onClick = { screenMode = "list" }) {
                            Icon(Icons.AutoMirrored.Rounded.ArrowBack, null, tint = Color.White)
                        }
                        Column {
                            Text(if (selectedServer == null) "Новый сервер VPS" else selectedServer!!.name, fontSize = 17.sp, fontWeight = FontWeight.Bold, color = Color.White)
                            Text("Установка и SSH-управление", fontSize = 11.sp, color = TextMuted)
                        }
                    }
                    IconButton(onClick = {
                        val host = srvCfg.sshHost.trim()
                        if (host.isBlank()) {
                            showAppNotice("Укажите IP / домен сервера")
                        } else {
                            val id = selectedServer?.id ?: "${host}_${srvCfg.sshPort.trim().ifBlank { "22" }}"
                            val name = selectedServer?.name ?: host
                            val entry = SavedServerEntry(id = id, name = name, config = srvCfg)
                            val updated = listOf(entry) + savedServers.filterNot { it.id == id }
                            savedServers = updated
                            selectedServer = entry
                            TunnelManager.saveSavedServers(context, updated)
                            showAppNotice("Сервер сохранён в Keystore")
                        }
                    }) {
                        Icon(Icons.Rounded.Save, contentDescription = "Сохранить", tint = MaterialTheme.colorScheme.primary)
                    }
                }

                // Main SSH + Port + Panel card
                AppSectionCard(
                    contentPadding = PaddingValues(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = srvCfg.sshHost,
                            onValueChange = { onChange(srvCfg.copy(sshHost = it)) },
                            label = { Text("IP / домен") },
                            placeholder = { Text("192.168.1.1") },
                            singleLine = true,
                            modifier = Modifier.weight(1.4f),
                        )
                        OutlinedTextField(
                            value = srvCfg.sshUser,
                            onValueChange = { onChange(srvCfg.copy(sshUser = it)) },
                            label = { Text("Логин") },
                            singleLine = true,
                            modifier = Modifier.weight(1f),
                        )
                    }

                    Text("Вход на сервер", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.primary)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilterChip(
                            selected = sshAuthMethod == "pass",
                            onClick = { sshAuthMethod = "pass" },
                            label = { Text("Пароль", fontSize = 12.sp) },
                            modifier = Modifier.weight(1f),
                        )
                        FilterChip(
                            selected = sshAuthMethod == "key",
                            onClick = { sshAuthMethod = "key" },
                            label = { Text("SSH-ключ", fontSize = 12.sp) },
                            modifier = Modifier.weight(1f),
                        )
                    }

                    if (sshAuthMethod == "pass") {
                        OutlinedTextField(
                            value = srvCfg.sshPass,
                            onValueChange = { onChange(srvCfg.copy(sshPass = it)) },
                            label = { Text("Пароль SSH") },
                            visualTransformation = PasswordVisualTransformation(),
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    } else {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            OutlinedButton(
                                onClick = { sshKeyPicker.launch(arrayOf("*/*")) },
                                modifier = Modifier.weight(1f),
                                shape = RoundedCornerShape(12.dp),
                            ) {
                                Text(
                                    if (srvCfg.sshKey.isBlank()) "Выбрать SSH-ключ (.pem)" else "Ключ загружен ✓",
                                    fontSize = 12.sp,
                                )
                            }
                            if (srvCfg.sshKey.isNotBlank()) {
                                TextButton(onClick = { onChange(srvCfg.copy(sshKey = "")) }) {
                                    Text("Убрать", color = Rose, fontSize = 12.sp)
                                }
                            }
                        }
                    }

                    OutlinedTextField(
                        value = srvCfg.sshPort,
                        onValueChange = { onChange(srvCfg.copy(sshPort = it.filter { c -> c.isDigit() }.take(5))) },
                        label = { Text("Порт SSH") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("Устанавливать веб-панель", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = Color.White)
                            Text(
                                if (srvCfg.deployPanel) "Все протоколы + проверка порта" else "Ручной режим без панели",
                                fontSize = 11.sp,
                                color = TextMuted,
                            )
                        }
                        Switch(
                            checked = srvCfg.deployPanel,
                            onCheckedChange = { onChange(srvCfg.copy(deployPanel = it)) },
                            colors = SwitchDefaults.colors(checkedThumbColor = Color.White, checkedTrackColor = Emerald),
                        )
                    }
                    if (srvCfg.deployPanel) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            OutlinedTextField(
                                value = srvCfg.panelUser,
                                onValueChange = { onChange(srvCfg.copy(panelUser = it)) },
                                label = { Text("Логин панели") },
                                placeholder = { Text("авто") },
                                singleLine = true,
                                modifier = Modifier.weight(1f),
                            )
                            OutlinedTextField(
                                value = srvCfg.panelPass,
                                onValueChange = { onChange(srvCfg.copy(panelPass = it)) },
                                label = { Text("Пароль панели") },
                                placeholder = { Text("авто") },
                                singleLine = true,
                                modifier = Modifier.weight(1f),
                            )
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            OutlinedTextField(
                                value = srvCfg.panelPort,
                                onValueChange = { onChange(srvCfg.copy(panelPort = it.filter { c -> c.isDigit() }.take(5))) },
                                label = { Text("Порт панели") },
                                placeholder = { Text("случайный") },
                                singleLine = true,
                                modifier = Modifier.weight(1f),
                            )
                            OutlinedButton(
                                onClick = { onChange(srvCfg.copy(panelPort = (15000..55000).random().toString())) },
                                shape = RoundedCornerShape(12.dp),
                                contentPadding = PaddingValues(horizontal = 12.dp),
                                modifier = Modifier.height(52.dp),
                            ) { Text("🎲 Порт", fontSize = 11.5.sp) }
                        }
                        OutlinedTextField(
                            value = srvCfg.panelDomain,
                            onValueChange = { onChange(srvCfg.copy(panelDomain = it)) },
                            label = { Text("Домен панели (SSL HTTPS, необяз.)") },
                            placeholder = { Text("vpn.example.com") },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }

                    if (!srvCfg.deployPanel) {
                        Text("Режим без панели:", fontSize = 11.sp, color = TextMuted)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            listOf("turn_direct" to "DION", "turn_postgres" to "Jitsi", "sfu" to "Kontur.Talk", "all" to "Все").forEach { (m, lbl) ->
                                FilterChip(
                                    selected = srvCfg.serverMode == m,
                                    onClick = { onChange(srvCfg.copy(serverMode = m)) },
                                    label = { Text(lbl, fontSize = 11.sp) },
                                )
                            }
                        }
                        OutlinedTextField(
                            value = srvCfg.tunnelPassword,
                            onValueChange = { onChange(srvCfg.copy(tunnelPassword = it)) },
                            label = { Text("Пароль туннеля (PSK)") },
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth(),
                        )
                        if (srvCfg.serverMode == "sfu" || srvCfg.serverMode == "all") {
                            OutlinedTextField(
                                value = srvCfg.roomUrl,
                                onValueChange = { onChange(srvCfg.copy(roomUrl = it)) },
                                label = { Text("Комната Kontur.Talk") },
                                singleLine = true,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }

                Button(
                    onClick = {
                        var upd = srvCfg
                        if (upd.deployPanel) {
                            upd = upd.copy(serverMode = "all")
                            if (upd.tunnelPassword.isBlank()) {
                                val (_, genPass) = TunnelManager.generateRandomRoomAndPass()
                                upd = upd.copy(tunnelPassword = genPass)
                            }
                            if (upd.panelPort.isBlank()) {
                                upd = upd.copy(panelPort = (15000..55000).random().toString())
                            }
                            onChange(upd)
                        }
                        onDeploy(null)
                    },
                    enabled = !uiState.deployRunning && srvCfg.sshHost.isNotBlank(),
                    modifier = Modifier.fillMaxWidth().height(48.dp),
                    shape = RoundedCornerShape(14.dp),
                ) {
                    if (uiState.deployRunning) {
                        CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp, color = Color.White)
                        Spacer(Modifier.width(8.dp))
                    } else {
                        Icon(Icons.Rounded.CloudUpload, null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                    }
                    val isAlreadyInstalled = selectedServer != null || srvCfg.panelInstalled
                    Text(
                        if (isAlreadyInstalled) {
                            "Переустановить / обновить"
                        } else if (srvCfg.deployPanel) {
                            "Установить панель и сервер"
                        } else {
                            "Установить сервер"
                        },
                        fontWeight = FontWeight.Bold,
                        fontSize = 13.5.sp,
                    )
                }

                // Compact SSH quick actions
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf("status" to "Статус", "restart" to "Рестарт", "logs" to "Логи", "update" to "Обн. ядро").forEach { (act, lbl) ->
                        OutlinedButton(
                            onClick = { onAction(act) },
                            enabled = !uiState.deployRunning && srvCfg.sshHost.isNotBlank(),
                            modifier = Modifier.weight(1f).height(36.dp),
                            shape = RoundedCornerShape(10.dp),
                            contentPadding = PaddingValues(horizontal = 4.dp),
                        ) { Text(lbl, fontSize = 11.sp, maxLines = 1) }
                    }
                }

                OutlinedButton(
                    onClick = { showUninstallConfirm = true },
                    enabled = !uiState.deployRunning && srvCfg.sshHost.isNotBlank(),
                    modifier = Modifier.fillMaxWidth().height(38.dp),
                    shape = RoundedCornerShape(10.dp),
                    border = BorderStroke(1.dp, Rose.copy(alpha = 0.6f)),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Rose),
                ) {
                    Icon(Icons.Rounded.Delete, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("Полностью удалить с VPS", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                }

                if (srvCfg.deployPanel && (srvCfg.panelInstalled || srvCfg.panelUrl.isNotBlank()) && srvCfg.sshHost.isNotBlank()) {
                    val pPortShow = srvCfg.panelPort.ifBlank { "8088" }
                    val targetUrl = srvCfg.panelUrl.ifBlank { "http://${srvCfg.sshHost.trim()}:$pPortShow" }
                    AppSectionCard(
                        contentPadding = PaddingValues(14.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text("✓ Веб-панель готова", fontWeight = FontWeight.Bold, fontSize = 13.5.sp, color = Emerald)
                        Row(
                            modifier = Modifier.fillMaxWidth().clickable { copyText(context, targetUrl); showAppNotice("URL скопирован") },
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text("URL: $targetUrl", fontSize = 11.5.sp, color = Color.White, fontFamily = FontFamily.Monospace, modifier = Modifier.weight(1f))
                            Icon(Icons.Rounded.ContentCopy, null, tint = TextMuted, modifier = Modifier.size(15.dp))
                        }
                        if (srvCfg.panelUser.isNotBlank()) {
                            Row(
                                modifier = Modifier.fillMaxWidth().clickable { copyText(context, srvCfg.panelUser); showAppNotice("Логин скопирован") },
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text("Логин: ${srvCfg.panelUser}", fontSize = 12.sp, color = Color.White, fontFamily = FontFamily.Monospace)
                                Icon(Icons.Rounded.ContentCopy, null, tint = TextMuted, modifier = Modifier.size(15.dp))
                            }
                        }
                        if (srvCfg.panelPass.isNotBlank()) {
                            Row(
                                modifier = Modifier.fillMaxWidth().clickable { copyText(context, srvCfg.panelPass); showAppNotice("Пароль скопирован") },
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Text("Пароль: ${srvCfg.panelPass}", fontSize = 12.sp, color = Color.White, fontFamily = FontFamily.Monospace)
                                Icon(Icons.Rounded.ContentCopy, null, tint = TextMuted, modifier = Modifier.size(15.dp))
                            }
                        }
                        OutlinedButton(
                            onClick = { runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, android.net.Uri.parse(targetUrl))) } },
                            modifier = Modifier.fillMaxWidth().height(40.dp),
                            shape = RoundedCornerShape(12.dp),
                        ) {
                            Icon(Icons.Rounded.Public, null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("Открыть панель в браузере", fontSize = 12.sp)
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
                        modifier = Modifier.fillMaxWidth().height(200.dp),
                        colors = CardDefaults.cardColors(containerColor = Color(0xFF060910)),
                        border = BorderStroke(1.dp, BorderDark),
                    ) {
                        val logListState = rememberLazyListState()
                        LaunchedEffect(uiState.deployLogs.size) {
                            if (uiState.deployLogs.isNotEmpty()) {
                                logListState.animateScrollToItem(uiState.deployLogs.lastIndex)
                            }
                        }
                        LazyColumn(
                            state = logListState,
                            modifier = Modifier.fillMaxSize().padding(10.dp),
                            verticalArrangement = Arrangement.spacedBy(3.dp),
                        ) {
                            items(uiState.deployLogs) { l ->
                                val col = when {
                                    l.contains("ERR", true) || l.contains("ОШИБКА", true) || l.contains("не активен", true) -> Rose
                                    l.contains("ГОТОВО", true) || l.contains("FAST_OK", true) || l.contains("актив", true) || l.contains("✓") -> Emerald
                                    l.contains("[PANEL]", true) || l.contains("[SSL]", true) -> Cyan
                                    else -> Color(0xFFD1D5DB)
                                }
                                Text(l, color = col, fontSize = 11.sp, lineHeight = 14.sp, fontFamily = FontFamily.Monospace)
                            }
                        }
                    }
                }
            }
        }

    }

    // DIALOGS
    if (showAddChoiceDialog) {
        AlertDialog(
            onDismissRequest = { showAddChoiceDialog = false },
            title = { Text("Добавить сервер", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Button(
                        onClick = {
                            showAddChoiceDialog = false
                            selectedServer = null
                            onChange(ServerDeployConfig(deployPanel = true, roomUrl = "", panelPort = (15000..55000).random().toString()))
                            screenMode = "install"
                        },
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(12.dp),
                    ) { Text("Установить новый VPS (по SSH)") }
                    OutlinedButton(
                        onClick = {
                            showAddChoiceDialog = false
                            addSrvName = ""
                            addSrvUrl = ""
                            addSrvPass = ""
                            showAddPanelServer = true
                        },
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(12.dp),
                    ) { Text("Добавить готовый VPS (по панели)") }
                }
            },
            confirmButton = { OutlinedButton(onClick = { showAddChoiceDialog = false }) { Text("Закрыть") } },
        )
    }

    if (showPasscodeDialog) {
        AlertDialog(
            onDismissRequest = { showPasscodeDialog = false },
            title = { Text("Пароль на раздел «Серверы»", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("Оставьте пустым, чтобы убрать пароль.", fontSize = 12.sp, color = TextMuted)
                    OutlinedTextField(
                        value = newPasscodeInput,
                        onValueChange = { newPasscodeInput = it },
                        label = { Text("Специальный пароль") },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            },
            confirmButton = {
                Button(onClick = {
                    TunnelManager.setServerPasscode(context, newPasscodeInput.trim())
                    
                    showPasscodeDialog = false
                    showAppNotice(if (hasPasscode) "Пароль установлен" else "Пароль снят")
                }) { Text("Сохранить") }
            },
            dismissButton = { OutlinedButton(onClick = { showPasscodeDialog = false }) { Text("Отмена") } },
        )
    }

    if (showAddPanelServer) {
        AlertDialog(
            onDismissRequest = { showAddPanelServer = false },
            title = { Text("Добавить готовый VPS", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(value = addSrvName, onValueChange = { addSrvName = it }, label = { Text("Название (напр. Нидерланды)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(value = addSrvUrl, onValueChange = { addSrvUrl = it }, label = { Text("Ссылка на панель") }, placeholder = { Text("https://vpn.site.ru:24819/wt_...") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(value = addSrvUser, onValueChange = { addSrvUser = it }, label = { Text("Логин панели") }, placeholder = { Text("admin_...") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    OutlinedTextField(value = addSrvPass, onValueChange = { addSrvPass = it }, label = { Text("Пароль панели") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                }
            },
            confirmButton = {
                Button(
                    enabled = addSrvUrl.isNotBlank() && addSrvPass.isNotBlank(),
                    onClick = {
                        val rawUrl = addSrvUrl.trim().let { if (it.startsWith("http://") || it.startsWith("https://")) it else "https://$it" }
                        val uri = runCatching { android.net.Uri.parse(rawUrl) }.getOrNull()
                        val hostOnly = uri?.host ?: addSrvUrl.trim()
                        val portOnly = uri?.port?.takeIf { it > 0 }?.toString() ?: ""
                        val entry = SavedServerEntry(
                            id = "${hostOnly}_${System.currentTimeMillis() % 10000}",
                            name = addSrvName.trim().ifBlank { hostOnly },
                            config = ServerDeployConfig(
                                sshHost = hostOnly,
                                deployPanel = true,
                                panelUrl = rawUrl,
                                panelPort = portOnly,
                                panelUser = addSrvUser.trim(),
                                panelPass = addSrvPass.trim(),
                                tunnelPassword = addSrvPass.trim(),
                                panelInstalled = true,
                            ),
                        )
                        val updated = listOf(entry) + savedServers
                        savedServers = updated
                        TunnelManager.saveSavedServers(context, updated)
                        showAddPanelServer = false
                        showAppNotice("Сервер добавлен (зашифровано Keystore)")
                    },
                ) { Text("Сохранить") }
            },
            dismissButton = { OutlinedButton(onClick = { showAddPanelServer = false }) { Text("Отмена") } },
        )
    }

    if (showBatchUpdateDialog) {
        AlertDialog(
            onDismissRequest = { if (!batchUpdating) showBatchUpdateDialog = false },
            title = { Text("Обновить все серверы", fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("Скачает готовое ядро последнего релиза GitHub на все сохранённые серверы (${savedServers.size} шт.).", fontSize = 12.sp, color = TextMuted)
                    if (batchStatusText.isNotBlank()) Text(batchStatusText, fontSize = 11.5.sp, color = Emerald)
                }
            },
            confirmButton = {
                Button(
                    enabled = !batchUpdating,
                    onClick = {
                        batchUpdating = true
                        mgrScope.launch {
                            var okCnt = 0
                            savedServers.forEach { s ->
                                val portStr = s.config.panelPort.ifBlank { "8088" }
                                val pUrl = s.config.panelUrl.ifBlank { if (s.config.sshHost.isNotBlank()) "http://${s.config.sshHost.trim()}:$portStr" else "" }
                                val pass = s.config.panelPass.ifBlank { s.config.tunnelPassword }
                                batchStatusText = "Обновление ${s.name}..."
                                if (pUrl.isNotBlank() && TunnelManager.triggerPanelServerUpdate(pUrl, pass).isSuccess) {
                                    okCnt++
                                }
                            }
                            batchStatusText = "Готово! Обновлено: $okCnt / ${savedServers.size}"
                            batchUpdating = false
                        }
                    },
                ) { Text(if (batchUpdating) "Обновление..." else "Обновить все") }
            },
            dismissButton = { OutlinedButton(enabled = !batchUpdating, onClick = { showBatchUpdateDialog = false }) { Text("Закрыть") } },
        )
    }

    if (showUninstallConfirm) {
        AlertDialog(
            onDismissRequest = { showUninstallConfirm = false },
            title = { Text("Удалить сервер?", fontWeight = FontWeight.Bold) },
            text = { Text("Выберите: удалить только из списка в приложении или полностью удалить службу с VPS.") },
            confirmButton = {
                Button(
                    onClick = {
                        showUninstallConfirm = false
                        onAction("uninstall")
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = Rose, contentColor = Color.White),
                ) { Text("Удалить с VPS") }
            },
            dismissButton = {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    selectedServer?.let { sel ->
                        TextButton(onClick = {
                            val updated = savedServers.filterNot { it.id == sel.id }
                            savedServers = updated
                            TunnelManager.saveSavedServers(context, updated)
                            showUninstallConfirm = false
                            selectedServer = null
                            screenMode = "list"
                        }) { Text("Из списка", color = Amber) }
                    }
                    TextButton(onClick = { showUninstallConfirm = false }) { Text("Отмена") }
                }
            },
        )
    }

    val srvToDelete = deletingServer
    if (srvToDelete != null) {
        val hasSshCreds = srvToDelete.config.sshHost.isNotBlank() &&
            (srvToDelete.config.sshPass.isNotBlank() || srvToDelete.config.sshKey.isNotBlank())
        Dialog(onDismissRequest = { deletingServer = null; confirmVpsWipe = false }) {
            AppSectionCard(contentPadding = PaddingValues(18.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                if (!confirmVpsWipe) {
                    Text("Удалить «${srvToDelete.name}»?", fontWeight = FontWeight.Bold, color = Color.White, fontSize = 16.sp)
                    Text(
                        if (hasSshCreds) {
                            "Можно убрать сервер только из списка в приложении или полностью удалить службу и панель с VPS."
                        } else {
                            "Сервер будет удалён из списка в приложении."
                        },
                        fontSize = 12.sp,
                        color = TextMuted,
                    )
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Button(
                            onClick = {
                                val updated = savedServers.filterNot { it.id == srvToDelete.id }
                                savedServers = updated
                                TunnelManager.saveSavedServers(context, updated)
                                deletingServer = null
                                confirmVpsWipe = false
                            },
                            modifier = Modifier.fillMaxWidth(),
                            colors = ButtonDefaults.buttonColors(containerColor = Amber, contentColor = Color.Black),
                        ) { Text("Удалить только из списка", fontWeight = FontWeight.Bold) }
                        if (hasSshCreds) {
                            Button(
                                onClick = { confirmVpsWipe = true },
                                modifier = Modifier.fillMaxWidth(),
                                colors = ButtonDefaults.buttonColors(containerColor = Rose, contentColor = Color.White),
                            ) { Text("Полностью удалить с VPS", fontWeight = FontWeight.Bold) }
                        }
                        TextButton(
                            onClick = { deletingServer = null; confirmVpsWipe = false },
                            modifier = Modifier.align(Alignment.End),
                        ) { Text("Отмена") }
                    }
                } else {
                    Text("Подтверждение удаления с VPS", fontWeight = FontWeight.Bold, color = Rose, fontSize = 16.sp)
                    Text(
                        "Точно остановить wrtctun-server и удалить все файлы (/etc/wrtctun, службу и панель) на ${srvToDelete.config.sshHost}?",
                        fontSize = 12.sp,
                        color = Color.White,
                    )
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                        TextButton(onClick = { confirmVpsWipe = false }) { Text("Назад") }
                        Spacer(Modifier.width(6.dp))
                        Button(
                            onClick = {
                                val cfgToWipe = srvToDelete.config
                                val updated = savedServers.filterNot { it.id == srvToDelete.id }
                                savedServers = updated
                                TunnelManager.saveSavedServers(context, updated)
                                selectedServer = null
                                onChange(cfgToWipe)
                                onAction("uninstall")
                                deletingServer = null
                                confirmVpsWipe = false
                                screenMode = "install"
                            },
                            colors = ButtonDefaults.buttonColors(containerColor = Rose, contentColor = Color.White),
                        ) { Text("Да, удалить с VPS", fontWeight = FontWeight.Bold) }
                    }
                }
            }
        }
    }

}
