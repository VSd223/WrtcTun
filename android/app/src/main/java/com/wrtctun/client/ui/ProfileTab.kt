package com.wrtctun.client

import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.widget.Toast
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.ContentPaste
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Public
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.FloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

@OptIn(ExperimentalLayoutApi::class, ExperimentalFoundationApi::class)
@Composable
fun ProfileTab(
    cfg: TunnelConfig,
    srvHost: String,
    onChange: (TunnelConfig) -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val uiState by TunnelManager.state.collectAsState()
    var savedProfiles by remember { mutableStateOf(TunnelManager.loadSavedProfiles(context)) }
    var activeProfileId by remember { mutableStateOf(TunnelManager.loadActiveProfileId(context)) }
    LaunchedEffect(uiState.profilesVersion) {
        savedProfiles = TunnelManager.loadSavedProfiles(context)
        activeProfileId = TunnelManager.loadActiveProfileId(context)
    }
    val pingResults = uiState.pingResults
    val pingingAll = uiState.pingRunning
    val activePingId = uiState.activePingId
    var pingDotCount by remember { mutableStateOf(1) }
    LaunchedEffect(pingingAll, activePingId) {
        if (!pingingAll && activePingId == null) {
            pingDotCount = 1
        } else {
            while (pingingAll || activePingId != null) {
                kotlinx.coroutines.delay(350)
                pingDotCount = (pingDotCount % 3) + 1
            }
        }
    }

    var selectedIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var showMassDeleteDialog by remember { mutableStateOf(false) }
    var generatingDionRoom by remember { mutableStateOf(false) }
    var menuEntry by remember { mutableStateOf<SavedProfileEntry?>(null) }
    val inSelectionMode = selectedIds.isNotEmpty()

    var showAddMenu by remember { mutableStateOf(false) }
    var showUrlDialog by remember { mutableStateOf(false) }
    var importUrlInput by remember { mutableStateOf("") }
    var isImportingUrl by remember { mutableStateOf(false) }

    var showJsonDialog by remember { mutableStateOf(false) }
    var editingEntry by remember { mutableStateOf<SavedProfileEntry?>(null) }
    var deletingEntry by remember { mutableStateOf<SavedProfileEntry?>(null) }
    var isCreatingNew by remember { mutableStateOf(false) }

    val jsonPretty = remember(cfg, srvHost) {
        TunnelManager.decodeConfigToJsonPretty(cfg, srvHost)
    }

    Box(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            if (inSelectionMode) {
                Surface(
                    color = MaterialTheme.colorScheme.primary.copy(alpha = 0.14f),
                    shape = RoundedCornerShape(14.dp),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.45f)),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = "Выбрано: ${selectedIds.size}",
                            style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                            color = Color.White,
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                            OutlinedButton(
                                onClick = {
                                    selectedIds = if (selectedIds.size == savedProfiles.size) {
                                        emptySet()
                                    } else {
                                        savedProfiles.map { it.id }.toSet()
                                    }
                                },
                                shape = RoundedCornerShape(10.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            ) {
                                Text(if (selectedIds.size == savedProfiles.size) "Снять" else "Все", fontSize = 11.sp)
                            }
                            Button(
                                onClick = { showMassDeleteDialog = true },
                                shape = RoundedCornerShape(10.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            ) {
                                Text("Удалить", fontSize = 11.sp, color = Color.White)
                            }
                            IconButton(
                                onClick = { selectedIds = emptySet() },
                                modifier = Modifier.size(30.dp),
                            ) {
                                Icon(
                                    Icons.Rounded.Close,
                                    contentDescription = "Отмена",
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.size(18.dp),
                                )
                            }
                        }
                    }
                }
            } else {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 4.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "Профили",
                        style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.ExtraBold),
                        color = MaterialTheme.colorScheme.primary,
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                        if (savedProfiles.isNotEmpty()) {
                            val anyPinging = pingingAll || activePingId != null
                            val pingLabel = if (anyPinging) {
                                "Пингую" + ".".repeat(pingDotCount)
                            } else {
                                "Пинг"
                            }
                            OutlinedButton(
                                onClick = {
                                    if (anyPinging) {
                                        TunnelManager.cancelPing()
                                    } else {
                                        TunnelManager.startPingAllProfiles(context, savedProfiles, srvHost)
                                    }
                                },
                                shape = RoundedCornerShape(12.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                                border = BorderStroke(
                                    1.dp,
                                    if (anyPinging) MaterialTheme.colorScheme.error.copy(alpha = 0.7f)
                                    else MaterialTheme.colorScheme.primary.copy(alpha = 0.5f),
                                ),
                            ) {
                                if (anyPinging) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(11.dp),
                                        strokeWidth = 1.8.dp,
                                        color = MaterialTheme.colorScheme.error,
                                    )
                                    Spacer(Modifier.width(5.dp))
                                }
                                Text(
                                    pingLabel,
                                    fontSize = 11.sp,
                                    color = if (anyPinging) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary,
                                )
                            }
                        }
                        OutlinedButton(
                            onClick = { showJsonDialog = true },
                            shape = RoundedCornerShape(12.dp),
                            contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.5f)),
                        ) {
                            Text("JSON", fontSize = 11.sp)
                        }
                    }
                }
            }

            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.3f))

            if (savedProfiles.isEmpty()) {
                AppSectionCard(
                    contentPadding = PaddingValues(20.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Text(
                        "Нет сохранённых профилей",
                        style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                        color = Color.White,
                    )
                    Text(
                        "Нажмите кнопку «+» внизу справа, чтобы создать профиль вручную или импортировать из буфера / ссылки.",
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 12.sp,
                    )
                    val hasValidCurrent = cfg.serverUdp.isNotBlank() || (cfg.roomUrl.isNotBlank() && cfg.password.isNotBlank())
                    if (!BuildConfig.CLIENT_ONLY && hasValidCurrent) {
                        OutlinedButton(
                            onClick = {
                                val label = cfg.serverUdp.trim().ifBlank { cfg.wrtcMode }
                                val entry = SavedProfileEntry(
                                    id = "prof_${System.currentTimeMillis()}",
                                    name = label,
                                    config = cfg,
                                )
                                val updated = listOf(entry)
                                savedProfiles = updated
                                activeProfileId = entry.id
                                TunnelManager.saveSavedProfiles(context, updated)
                            },
                            shape = RoundedCornerShape(14.dp),
                        ) {
                            Text("Добавить текущий конфиг в список", fontSize = 12.sp)
                        }
                    }
                }
            } else {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    savedProfiles.forEach { entry ->
                        val isSelected = activeProfileId == entry.id
                        val isChecked = entry.id in selectedIds
                        val ms = pingResults[entry.id]
                        val isThisPinging = activePingId == entry.id
                        val pingText = when {
                            isThisPinging -> "Пингую" + ".".repeat(pingDotCount)
                            ms == null -> "Пинг"
                            ms < 0L -> "Таймаут"
                            else -> "${ms} мс"
                        }
                        val pingColor = when {
                            isThisPinging -> WDTTColors.warning
                            ms == null -> MaterialTheme.colorScheme.primary
                            ms < 0L -> WDTTColors.terminalRed
                            ms < 120L -> WDTTColors.connected
                            else -> WDTTColors.warning
                        }
                        Surface(
                            color = when {
                                isChecked -> MaterialTheme.colorScheme.error.copy(alpha = 0.14f)
                                isSelected -> MaterialTheme.colorScheme.primary.copy(alpha = 0.12f)
                                else -> MaterialTheme.colorScheme.surface
                            },
                            shape = RoundedCornerShape(18.dp),
                            border = BorderStroke(
                                1.dp,
                                when {
                                    isChecked -> MaterialTheme.colorScheme.error.copy(alpha = 0.7f)
                                    isSelected -> MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
                                    else -> MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)
                                },
                            ),
                            modifier = Modifier
                                .fillMaxWidth()
                                .combinedClickable(
                                    onClick = {
                                        if (inSelectionMode) {
                                            selectedIds = if (isChecked) selectedIds - entry.id else selectedIds + entry.id
                                        } else {
                                            activeProfileId = entry.id
                                            TunnelManager.saveActiveProfileId(context, entry.id)
                                            onChange(entry.config)
                                            showAppNotice("Активен: ${entry.name}")
                                        }
                                    },
                                    onLongClick = {
                                        selectedIds = if (isChecked) selectedIds - entry.id else selectedIds + entry.id
                                    },
                                ),
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 12.dp, vertical = 12.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    modifier = Modifier.weight(1f).padding(end = 6.dp),
                                ) {
                                    if (inSelectionMode) {
                                        Checkbox(
                                            checked = isChecked,
                                            onCheckedChange = { checked ->
                                                selectedIds = if (checked) selectedIds + entry.id else selectedIds - entry.id
                                            },
                                            modifier = Modifier.size(22.dp),
                                        )
                                        Spacer(Modifier.width(8.dp))
                                    } else {
                                        Box(
                                            modifier = Modifier
                                                .width(4.dp)
                                                .height(36.dp)
                                                .clip(RoundedCornerShape(2.dp))
                                                .background(if (isSelected) WDTTColors.connected else MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f)),
                                        )
                                        Spacer(Modifier.width(10.dp))
                                    }
                                    Column {
                                        Text(
                                            text = entry.name,
                                            color = if (isSelected) MaterialTheme.colorScheme.primary else Color.White,
                                            fontSize = 14.sp,
                                            fontWeight = FontWeight.Bold,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        Text(
                                            text = "${entry.config.wrtcMode.uppercase()} • ${entry.config.serverUdp.ifBlank { entry.config.roomUrl.lines().firstOrNull() ?: "" }}",
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            fontSize = 11.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                }
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Surface(
                                        color = pingColor.copy(alpha = 0.14f),
                                        shape = RoundedCornerShape(10.dp),
                                        border = BorderStroke(1.dp, pingColor.copy(alpha = 0.45f)),
                                        modifier = Modifier.clickable {
                                            if (isThisPinging) {
                                                TunnelManager.cancelPing()
                                                return@clickable
                                            }
                                            if (uiState.pingRunning) return@clickable
                                            TunnelManager.startPingProfile(context, entry, srvHost)
                                        },
                                    ) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                                        ) {
                                            if (isThisPinging) {
                                                CircularProgressIndicator(
                                                    modifier = Modifier.size(10.dp),
                                                    strokeWidth = 1.5.dp,
                                                    color = pingColor,
                                                )
                                            }
                                            Text(
                                                text = pingText,
                                                color = pingColor,
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.Bold,
                                            )
                                        }
                                    }
                                    if (!inSelectionMode) {
                                        IconButton(
                                            onClick = { menuEntry = entry },
                                            modifier = Modifier.size(30.dp),
                                        ) {
                                            Icon(
                                                Icons.Rounded.MoreVert,
                                                contentDescription = "Меню",
                                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                                modifier = Modifier.size(18.dp),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.height(72.dp))
        }

        // Затемнённый фон при открытии нижнего меню "+"
        AnimatedVisibility(
            visible = showAddMenu,
            enter = fadeIn(),
            exit = fadeOut(),
            modifier = Modifier.matchParentSize(),
        ) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color.Black.copy(alpha = 0.45f))
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                    ) { showAddMenu = false },
            )
        }

        // Выезжающие снизу кнопки над "+"
        val fabRotation by animateFloatAsState(
            targetValue = if (showAddMenu) 45f else 0f,
            animationSpec = spring(dampingRatio = Spring.DampingRatioMediumBouncy),
            label = "fab_rot",
        )
        Column(
            modifier = Modifier
                .align(Alignment.BottomEnd)
                .padding(end = 16.dp, bottom = 16.dp),
            horizontalAlignment = Alignment.End,
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            AnimatedVisibility(
                visible = showAddMenu,
                enter = fadeIn() + expandVertically(expandFrom = Alignment.Bottom) + slideInVertically { it / 2 },
                exit = fadeOut() + shrinkVertically(shrinkTowards = Alignment.Bottom) + slideOutVertically { it / 2 },
            ) {
                Column(
                    horizontalAlignment = Alignment.End,
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    val hasValidCurrent = cfg.serverUdp.isNotBlank() || (cfg.roomUrl.isNotBlank() && cfg.password.isNotBlank())
                    if (!BuildConfig.CLIENT_ONLY && hasValidCurrent) {
                        Surface(
                            shape = RoundedCornerShape(16.dp),
                            color = MaterialTheme.colorScheme.surface,
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.55f)),
                            shadowElevation = 6.dp,
                            modifier = Modifier.clickable {
                                showAddMenu = false
                                isCreatingNew = true
                                editingEntry = SavedProfileEntry(
                                    id = "prof_${System.currentTimeMillis()}",
                                    name = "Новый профиль",
                                    config = TunnelConfig(
                                        wrtcMode = "turn_direct",
                                        serverUdp = if (srvHost.isNotBlank()) "${srvHost.trim()}:51821" else "",
                                    ),
                                )
                            },
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Icon(Icons.Rounded.Add, null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                                Text("Создать вручную", color = Color.White, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                            }
                        }
                    }

                    Surface(
                        shape = RoundedCornerShape(16.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, WDTTColors.connected.copy(alpha = 0.55f)),
                        shadowElevation = 6.dp,
                        modifier = Modifier.clickable {
                            showAddMenu = false
                            val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                            val clip = cm.primaryClip?.getItemAt(0)?.text?.toString() ?: ""
                            val items = TunnelManager.parseMultipleConfigs(clip)
                            if (items.isNotEmpty()) {
                                val added = items.mapIndexed { idx, (name, c) ->
                                    SavedProfileEntry(
                                        id = "imp_${System.currentTimeMillis()}_$idx",
                                        name = name,
                                        config = c,
                                    )
                                }
                                val updated = savedProfiles + added
                                savedProfiles = updated
                                TunnelManager.saveSavedProfiles(context, updated)
                                activeProfileId = added.first().id
                                onChange(added.first().config)
                                showAppNotice("Импортировано профилей: ${items.size}")
                            } else {
                                showAppNotice("В буфере нет валидного конфига")
                            }
                        },
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(Icons.Rounded.ContentPaste, null, tint = WDTTColors.connected, modifier = Modifier.size(18.dp))
                            Text("Импорт из буфера", color = Color.White, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                        }
                    }

                    Surface(
                        shape = RoundedCornerShape(16.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.tertiary.copy(alpha = 0.55f)),
                        shadowElevation = 6.dp,
                        modifier = Modifier.clickable {
                            showAddMenu = false
                            showUrlDialog = true
                        },
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(Icons.Rounded.Public, null, tint = MaterialTheme.colorScheme.tertiary, modifier = Modifier.size(18.dp))
                            Text("Импорт из ссылки", color = Color.White, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }

            FloatingActionButton(
                onClick = { showAddMenu = !showAddMenu },
                containerColor = MaterialTheme.colorScheme.primary,
                contentColor = Color.White,
                shape = CircleShape,
            ) {
                Icon(
                    Icons.Rounded.Add,
                    contentDescription = "Добавить профиль",
                    modifier = Modifier.rotate(fabRotation),
                )
            }
        }
    }

    // Диалог импорта из ссылки
    if (showUrlDialog) {
        Dialog(onDismissRequest = { if (!isImportingUrl) showUrlDialog = false }) {
            AppSectionCard(
                contentPadding = PaddingValues(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    "Импорт из ссылки",
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                    color = MaterialTheme.colorScheme.primary,
                )
                OutlinedTextField(
                    value = importUrlInput,
                    onValueChange = { importUrlInput = it },
                    placeholder = { Text("https://... или wrtctun://wtcfg1:...", fontSize = 12.sp) },
                    singleLine = true,
                    shape = RoundedCornerShape(14.dp),
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        onClick = { showUrlDialog = false },
                        enabled = !isImportingUrl,
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.weight(1f).height(44.dp),
                    ) {
                        Text("Отмена")
                    }
                    Button(
                        onClick = {
                            if (importUrlInput.isBlank() || isImportingUrl) return@Button
                            isImportingUrl = true
                            scope.launch {
                                val loaded = TunnelManager.importFromUrl(importUrlInput)
                                isImportingUrl = false
                                if (loaded.isNotEmpty()) {
                                    val added = loaded.mapIndexed { idx, (name, c) ->
                                        SavedProfileEntry(
                                            id = "url_${System.currentTimeMillis()}_$idx",
                                            name = name,
                                            config = c,
                                        )
                                    }
                                    val updated = savedProfiles + added
                                    savedProfiles = updated
                                    TunnelManager.saveSavedProfiles(context, updated)
                                    activeProfileId = added.first().id
                                    onChange(added.first().config)
                                    importUrlInput = ""
                                    showUrlDialog = false
                                    showAppNotice("Загружено профилей: ${loaded.size}")
                                } else {
                                    showAppNotice("Не удалось загрузить конфиг по ссылке", long = true)
                                }
                            }
                        },
                        enabled = !isImportingUrl && importUrlInput.isNotBlank(),
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.weight(1f).height(44.dp),
                    ) {
                        if (isImportingUrl) {
                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = Color.White)
                        } else {
                            Text("Загрузить", fontWeight = FontWeight.Bold)
                        }
                    }
                }
            }
        }
    }

    // Диалог просмотра JSON
    if (showJsonDialog) {
        Dialog(onDismissRequest = { showJsonDialog = false }) {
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
                        "Конфиг в JSON",
                        style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                        color = MaterialTheme.colorScheme.primary,
                    )
                    IconButton(onClick = { showJsonDialog = false }, modifier = Modifier.size(28.dp)) {
                        Icon(Icons.Rounded.Close, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                Surface(
                    color = Color(0xFF080C14),
                    shape = RoundedCornerShape(14.dp),
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.35f)),
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 360.dp)
                        .verticalScroll(rememberScrollState()),
                ) {
                    Text(
                        text = jsonPretty,
                        color = WDTTColors.terminalGreen,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        lineHeight = 16.sp,
                        modifier = Modifier.padding(12.dp),
                    )
                }
            }
        }
    }

    // Диалог редактора конфига (открывается только при создании или редактировании)
    val curEdit = editingEntry
    if (curEdit != null && !BuildConfig.CLIENT_ONLY) {
        var showEditPass by remember(curEdit.id) { mutableStateOf(false) }
        Dialog(
            onDismissRequest = { editingEntry = null },
            properties = DialogProperties(usePlatformDefaultWidth = false),
        ) {
            AppSectionCard(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 12.dp),
                contentPadding = PaddingValues(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = if (isCreatingNew) "Новый конфиг" else "Редактор: ${curEdit.name}",
                        style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                        color = MaterialTheme.colorScheme.primary,
                    )
                    IconButton(onClick = { editingEntry = null }, modifier = Modifier.size(28.dp)) {
                        Icon(Icons.Rounded.Close, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 520.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Text("Основное", color = MaterialTheme.colorScheme.primary, fontSize = 11.sp, fontWeight = FontWeight.Bold)
                    OutlinedTextField(
                        value = curEdit.name,
                        onValueChange = { editingEntry = curEdit.copy(name = it) },
                        label = { Text("Название профиля") },
                        singleLine = true,
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth(),
                    )

                    val editHasDion = curEdit.config.roomUrl.contains("dion.vc", ignoreCase = true)
                    val editHasPostgres = curEdit.config.roomUrl.contains("postgrespro.ru", ignoreCase = true)
                    val editHasKtalk = curEdit.config.roomUrl.contains("ktalk.ru", ignoreCase = true)
                    val editKtalkModes = listOf(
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
                    val editModes = when {
                        editHasDion && !editHasKtalk && !editHasPostgres -> listOf("turn_direct" to "TURN (DION)")
                        editHasPostgres && !editHasKtalk && !editHasDion -> listOf("turn_postgres" to "Jitsi (МСК)")
                        editHasKtalk && !editHasDion && !editHasPostgres -> editKtalkModes
                        else -> listOf(
                            "turn_direct" to "TURN (DION)",
                            "turn_postgres" to "Jitsi (МСК)",
                        ) + editKtalkModes
                    }
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        editModes.forEach { (m, lbl) ->
                            FilterChip(
                                selected = curEdit.config.wrtcMode == m,
                                onClick = {
                                    editingEntry = curEdit.copy(config = curEdit.config.copy(wrtcMode = m))
                                    val curUrl = curEdit.config.roomUrl.trim()
                                    if (m == "turn_direct" && !curUrl.contains("dion.vc", ignoreCase = true)) {
                                        generatingDionRoom = true
                                        TunnelManager.autoGenerateWorkingRooms(
                                            context = context,
                                            cfg = curEdit.config.copy(wrtcMode = "turn_direct", insecureTls = true),
                                            providerFilter = "dion",
                                            targetCount = 1,
                                        ) { ok, packOrMsg ->
                                            generatingDionRoom = false
                                            val rooms = packOrMsg.lineSequence().map { it.trim() }.filter { it.startsWith("http") }.distinct().toList()
                                            if (ok && rooms.isNotEmpty()) {
                                                val merged = rooms.joinToString("\n")
                                                editingEntry = editingEntry?.let { it.copy(config = it.config.copy(roomUrl = merged, wrtcMode = "turn_direct")) }
                                            }
                                        }
                                    } else if (m == "turn_postgres" && !curUrl.contains("postgrespro.ru", ignoreCase = true)) {
                                        val rnd = (100000..999999).random()
                                        val pgUrl = "wrtc://jitsi.postgrespro.ru/room$rnd"
                                        editingEntry = curEdit.copy(config = curEdit.config.copy(roomUrl = pgUrl, wrtcMode = "turn_postgres"))
                                    } else if (m != "turn_direct" && m != "turn_postgres" && (curUrl.isBlank() || curUrl.contains("dion.vc", ignoreCase = true) || curUrl.contains("postgrespro.ru", ignoreCase = true))) {
                                        TunnelManager.generateKtalkRoom(context, curEdit.config.copy(roomUrl = "wrtc://n4h2vol5.ktalk.ru/")) { newRoom ->
                                            editingEntry = editingEntry?.let { it.copy(config = it.config.copy(roomUrl = newRoom, wrtcMode = m)) }
                                        }
                                    }
                                },
                                label = { Text(lbl, fontSize = 11.sp) },
                                leadingIcon = if (curEdit.config.wrtcMode == m) {
                                    { Icon(Icons.Rounded.Check, null, modifier = Modifier.size(14.dp)) }
                                } else null,
                            )
                        }
                    }

                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
                    Text("Сервер и доступ", color = MaterialTheme.colorScheme.primary, fontSize = 11.sp, fontWeight = FontWeight.Bold)

                    OutlinedTextField(
                        value = curEdit.config.serverUdp,
                        onValueChange = { editingEntry = curEdit.copy(config = curEdit.config.copy(serverUdp = it)) },
                        label = { Text("IP:Порт сервера") },
                        placeholder = { Text("1.2.3.4:51821") },
                        singleLine = true,
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth(),
                    )

                    OutlinedTextField(
                        value = curEdit.config.password,
                        onValueChange = { editingEntry = curEdit.copy(config = curEdit.config.copy(password = it)) },
                        label = { Text("Пароль туннеля") },
                        singleLine = true,
                        visualTransformation = if (showEditPass) VisualTransformation.None else PasswordVisualTransformation(),
                        trailingIcon = {
                            Text(
                                text = if (showEditPass) "Скрыть" else "Показ.",
                                color = MaterialTheme.colorScheme.primary,
                                fontSize = 11.sp,
                                fontWeight = FontWeight.SemiBold,
                                modifier = Modifier
                                    .padding(end = 10.dp)
                                    .clickable { showEditPass = !showEditPass },
                            )
                        },
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth(),
                    )

                    OutlinedTextField(
                        value = curEdit.config.roomUrl,
                        onValueChange = { nextRoom ->
                            val autoMode = TunnelManager.resolveModeForRoom(nextRoom, curEdit.config.wrtcMode)
                            editingEntry = curEdit.copy(config = curEdit.config.copy(roomUrl = nextRoom, wrtcMode = autoMode))
                        },
                        label = { Text(if (curEdit.config.wrtcMode == "turn_direct") "Звонки (DION)" else "Звонки / Комнаты") },
                        minLines = 2,
                        maxLines = 4,
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth(),
                    )

                    val showDionGen = editHasDion || curEdit.config.wrtcMode == "turn_direct"
                    val showJitsiGen = editHasPostgres || curEdit.config.wrtcMode == "turn_postgres"
                    val showKtalkGen = editHasKtalk || (!showDionGen && !showJitsiGen)
                    val showAllGen = !editHasDion && !editHasPostgres && !editHasKtalk && curEdit.config.roomUrl.isBlank()

                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (showAllGen || showKtalkGen) {
                            OutlinedButton(
                                onClick = {
                                    TunnelManager.generateKtalkRoom(context, curEdit.config.copy(roomUrl = "wrtc://n4h2vol5.ktalk.ru/")) { newRoom ->
                                        val autoMode = TunnelManager.resolveModeForRoom(newRoom, curEdit.config.wrtcMode)
                                        editingEntry = curEdit.copy(config = curEdit.config.copy(roomUrl = newRoom, wrtcMode = autoMode))
                                        showAppNotice("Случайная комната Kontur.Talk создана")
                                    }
                                },
                                shape = RoundedCornerShape(10.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            ) {
                                Text("+ Kontur.Talk", fontSize = 11.sp)
                            }
                        }
                        if (showAllGen || showJitsiGen) {
                            OutlinedButton(
                                onClick = {
                                    val rnd = (100000..999999).random()
                                    val pgUrl = "wrtc://jitsi.postgrespro.ru/room$rnd"
                                    editingEntry = curEdit.copy(config = curEdit.config.copy(roomUrl = pgUrl, wrtcMode = "turn_postgres"))
                                    showAppNotice("Ссылка Jitsi (МСК) создана")
                                },
                                shape = RoundedCornerShape(10.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            ) {
                                Text("+ Jitsi", fontSize = 11.sp)
                            }
                        }
                        if (showAllGen || showDionGen) {
                            OutlinedButton(
                                enabled = !generatingDionRoom,
                                onClick = {
                                    generatingDionRoom = true
                                    TunnelManager.autoGenerateWorkingRooms(
                                        context = context,
                                        cfg = curEdit.config.copy(wrtcMode = "turn_direct"),
                                        providerFilter = "dion",
                                        targetCount = 1,
                                    ) { ok, packOrMsg ->
                                        generatingDionRoom = false
                                        val rooms = packOrMsg.lineSequence().map { it.trim() }.filter { it.startsWith("http") }.distinct().toList()
                                        if (ok && rooms.isNotEmpty()) {
                                            val cur = curEdit.config.roomUrl.trim()
                                            val existingLines = if (cur.contains("ktalk.ru") || cur.contains("postgrespro.ru") || cur.isEmpty()) emptyList() else cur.lines().map { it.trim() }.filter { it.isNotEmpty() }
                                            val merged = (existingLines + rooms).distinct().joinToString("\n")
                                            val autoMode = TunnelManager.resolveModeForRoom(merged, curEdit.config.wrtcMode)
                                            editingEntry = curEdit.copy(config = curEdit.config.copy(roomUrl = merged, wrtcMode = autoMode))
                                            showAppNotice("Добавлено рабочих DION: ${rooms.size} шт.")
                                        } else {
                                            showAppNotice(packOrMsg.ifBlank { "Не удалось найти рабочие комнаты DION" }, long = true)
                                        }
                                    }
                                },
                                shape = RoundedCornerShape(10.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                            ) {
                                Text(if (generatingDionRoom) "Поиск DION…" else "+ DION", fontSize = 11.sp)
                            }
                        }
                    }

                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))
                    Text("Параметры режима", color = MaterialTheme.colorScheme.primary, fontSize = 11.sp, fontWeight = FontWeight.Bold)

                    if (curEdit.config.wrtcMode == "turn_direct" || curEdit.config.wrtcMode == "turn_postgres") {
                        Text("Транспорт TURN (DION):", color = TextMuted, fontSize = 12.sp)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            listOf("auto" to "Auto", "udp" to "UDP", "tcp" to "TCP/TLS", "both" to "UDP+TCP").forEach { (tp, tLabel) ->
                                FilterChip(
                                    selected = curEdit.config.turnProto == tp,
                                    onClick = { editingEntry = curEdit.copy(config = curEdit.config.copy(turnProto = tp)) },
                                    label = { Text(tLabel, fontSize = 11.sp) },
                                    colors = FilterChipDefaults.filterChipColors(
                                        selectedContainerColor = Amber.copy(alpha = 0.2f),
                                        selectedLabelColor = Amber,
                                    ),
                                )
                            }
                        }
                        FilterChip(
                            selected = curEdit.config.turnBalance,
                            onClick = { editingEntry = curEdit.copy(config = curEdit.config.copy(turnBalance = !curEdit.config.turnBalance)) },
                            label = { Text(if (curEdit.config.turnBalance) "Балансировка TURN: Вкл" else "Балансировка TURN: Выкл", fontSize = 11.sp) },
                        )
                    } else {
                        Text("Контроль полосы (BWE):", color = TextMuted, fontSize = 12.sp)
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            listOf("twcc", "rtcp_only", "off").forEach { b ->
                                FilterChip(
                                    selected = curEdit.config.bweMode == b,
                                    onClick = { editingEntry = curEdit.copy(config = curEdit.config.copy(bweMode = b)) },
                                    label = { Text(b, fontSize = 11.sp) },
                                )
                            }
                        }

                        val maxEditW = 12
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text("Воркеры", color = TextMuted, fontSize = 12.sp)
                            Text(
                                "${curEdit.config.workers.coerceIn(1, maxEditW)}",
                                color = MaterialTheme.colorScheme.primary,
                                fontWeight = FontWeight.Bold,
                                fontSize = 12.sp,
                            )
                        }
                        Slider(
                            value = curEdit.config.workers.coerceIn(1, maxEditW).toFloat(),
                            onValueChange = { raw ->
                                val v = raw.roundToInt().coerceIn(1, maxEditW)
                                editingEntry = curEdit.copy(config = curEdit.config.copy(workers = v))
                            },
                            valueRange = 1f..maxEditW.toFloat(),
                            colors = SliderDefaults.colors(
                                thumbColor = MaterialTheme.colorScheme.primary,
                                activeTrackColor = MaterialTheme.colorScheme.primary,
                            ),
                        )
                    }
                }

                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        onClick = { editingEntry = null },
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.weight(1f).height(46.dp),
                    ) {
                        Text("Отмена")
                    }
                    Button(
                        onClick = {
                            if (curEdit.config.serverUdp.isBlank() && curEdit.config.roomUrl.isBlank()) {
                                showAppNotice("Укажите IP:Порт или ссылку на звонок")
                                return@Button
                            }
                            val finalName = curEdit.name.trim().ifBlank {
                                curEdit.config.serverUdp.trim().ifBlank { curEdit.config.wrtcMode }
                            }
                            val finalEntry = curEdit.copy(name = finalName)
                            val updated = if (isCreatingNew) {
                                savedProfiles + finalEntry
                            } else {
                                savedProfiles.map { if (it.id == finalEntry.id) finalEntry else it }
                            }
                            savedProfiles = updated
                            TunnelManager.saveSavedProfiles(context, updated)
                            activeProfileId = finalEntry.id
                            onChange(finalEntry.config)
                            editingEntry = null
                            showAppNotice("Профиль сохранён")
                        },
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.weight(1f).height(46.dp),
                    ) {
                        Text("Сохранить", fontWeight = FontWeight.Bold)
                    }
                }
            }
        }
    }

    // Подтверждение удаления профиля
    val toDelete = deletingEntry
    if (toDelete != null) {
        Dialog(onDismissRequest = { deletingEntry = null }) {
            AppSectionCard(
                contentPadding = PaddingValues(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    "Удалить профиль?",
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                    color = WDTTColors.terminalRed,
                )
                Text(
                    "Профиль «${toDelete.name}» будет удалён из списка.",
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    fontSize = 13.sp,
                )
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        onClick = { deletingEntry = null },
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.weight(1f).height(44.dp),
                    ) {
                        Text("Отмена")
                    }
                    Button(
                        onClick = {
                            val updated = savedProfiles.filterNot { it.id == toDelete.id }
                            savedProfiles = updated
                            TunnelManager.saveSavedProfiles(context, updated)
                            if (activeProfileId == toDelete.id) activeProfileId = null
                            deletingEntry = null
                            showAppNotice("Профиль удалён")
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

    if (showMassDeleteDialog && selectedIds.isNotEmpty()) {
        Dialog(onDismissRequest = { showMassDeleteDialog = false }) {
            AppSectionCard(
                contentPadding = PaddingValues(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    "Удалить профили (${selectedIds.size})?",
                    style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                    color = WDTTColors.terminalRed,
                )
                Text(
                    "Выбранные профили будут удалены из списка без возможности восстановления.",
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    fontSize = 13.sp,
                )
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        onClick = { showMassDeleteDialog = false },
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.weight(1f).height(44.dp),
                    ) {
                        Text("Отмена")
                    }
                    Button(
                        onClick = {
                            val count = selectedIds.size
                            val updated = savedProfiles.filterNot { it.id in selectedIds }
                            savedProfiles = updated
                            TunnelManager.saveSavedProfiles(context, updated)
                            if (activeProfileId in selectedIds) activeProfileId = null
                            selectedIds = emptySet()
                            showMassDeleteDialog = false
                            showAppNotice("Удалено профилей: $count")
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

    val curMenu = menuEntry
    if (curMenu != null) {
        val hasValidMenuCfg = curMenu.config.serverUdp.isNotBlank() ||
            (curMenu.config.roomUrl.isNotBlank() && curMenu.config.password.isNotBlank())
        Dialog(onDismissRequest = { menuEntry = null }) {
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
                            text = curMenu.name,
                            style = MaterialTheme.typography.titleMedium.copy(fontWeight = FontWeight.Bold),
                            color = Color.White,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Text(
                            text = curMenu.config.wrtcMode,
                            color = MaterialTheme.colorScheme.primary,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                        )
                    }
                    IconButton(
                        onClick = { menuEntry = null },
                        modifier = Modifier.size(30.dp),
                    ) {
                        Icon(
                            Icons.Rounded.Close,
                            contentDescription = "Закрыть",
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                }

                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.25f))

                if (!BuildConfig.CLIENT_ONLY && hasValidMenuCfg) {
                    Surface(
                        color = SurfaceVariantDark.copy(alpha = 0.65f),
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, BorderDark),
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                menuEntry = null
                                val uri = TunnelManager.encodeProtectedConfig(curMenu.config, srvHost)
                                val shareIntent = Intent(Intent.ACTION_SEND).apply {
                                    type = "text/plain"
                                    putExtra(Intent.EXTRA_TEXT, uri)
                                }
                                context.startActivity(Intent.createChooser(shareIntent, "Поделиться конфигом"))
                            },
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Surface(
                                color = Cyan.copy(alpha = 0.16f),
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier.size(34.dp),
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Icon(Icons.Rounded.Share, contentDescription = null, tint = Cyan, modifier = Modifier.size(18.dp))
                                }
                            }
                            Column {
                                Text("Поделиться", color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                                Text("Отправить защищённый конфиг", color = TextMuted, fontSize = 11.sp)
                            }
                        }
                    }

                    Surface(
                        color = SurfaceVariantDark.copy(alpha = 0.65f),
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, BorderDark),
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                menuEntry = null
                                val uri = TunnelManager.encodeProtectedConfig(curMenu.config, srvHost)
                                copyText(context, uri)
                                showAppNotice("Защищённый конфиг скопирован")
                            },
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Surface(
                                color = Emerald.copy(alpha = 0.16f),
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier.size(34.dp),
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Icon(Icons.Rounded.ContentCopy, contentDescription = null, tint = Emerald, modifier = Modifier.size(18.dp))
                                }
                            }
                            Column {
                                Text("Копировать", color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                                Text("Скопировать ссылку в буфер обмена", color = TextMuted, fontSize = 11.sp)
                            }
                        }
                    }

                    Surface(
                        color = SurfaceVariantDark.copy(alpha = 0.65f),
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, BorderDark),
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                menuEntry = null
                                isCreatingNew = false
                                editingEntry = curMenu
                            },
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Surface(
                                color = MaterialTheme.colorScheme.primary.copy(alpha = 0.16f),
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier.size(34.dp),
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Icon(Icons.Rounded.Tune, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                                }
                            }
                            Column {
                                Text("Редактировать", color = Color.White, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                                Text("Настройки профиля и режима", color = TextMuted, fontSize = 11.sp)
                            }
                        }
                    }
                }

                Surface(
                    color = Rose.copy(alpha = 0.10f),
                    shape = RoundedCornerShape(14.dp),
                    border = BorderStroke(1.dp, Rose.copy(alpha = 0.35f)),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable {
                            menuEntry = null
                            deletingEntry = curMenu
                        },
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Surface(
                            color = Rose.copy(alpha = 0.18f),
                            shape = RoundedCornerShape(10.dp),
                            modifier = Modifier.size(34.dp),
                        ) {
                            Box(contentAlignment = Alignment.Center) {
                                Icon(Icons.Rounded.Delete, contentDescription = null, tint = Rose, modifier = Modifier.size(18.dp))
                            }
                        }
                        Column {
                            Text("Удалить", color = Rose, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                            Text("Убрать профиль из списка", color = Rose.copy(alpha = 0.75f), fontSize = 11.sp)
                        }
                    }
                }
            }
        }
    }
}
