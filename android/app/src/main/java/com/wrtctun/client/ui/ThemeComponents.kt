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
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.ui.composed
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.toArgb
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


internal val BgDark = Color(0xFF0B0E14)
internal val CardDark = Color(0xFF121620)
internal val SurfaceVariantDark = Color(0xFF1C2230)
internal val BorderDark = Color(0xFF263042)
internal val Emerald = Color(0xFF4CAF50)
internal val Cyan = Color(0xFF42A5F5)
internal val Amber = Color(0xFFFFA726)
internal val Rose = Color(0xFFEF5350)
internal val TextMuted = Color(0xFF94A3B8)

internal object WDTTColors {
    val connected = Color(0xFF4CAF50)
    val warning = Color(0xFFFFA726)
    val terminalBg = Color(0xFF1A1A2E)
    val terminalBgDark = Color(0xFF0D0D1A)
    val terminalText = Color(0xFFE0E0E0)
    val terminalGreen = Color(0xFF4CAF50)
    val terminalBlue = Color(0xFF42A5F5)
    val terminalRed = Color(0xFFEF5350)
    val terminalCounter = Color(0xFF1E88E5)
}

@Composable
fun AppSectionCard(
    modifier: Modifier = Modifier,
    contentPadding: PaddingValues = PaddingValues(18.dp),
    verticalArrangement: Arrangement.Vertical = Arrangement.spacedBy(16.dp),
    content: @Composable ColumnScope.() -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(28.dp),
        color = lerp(colors.surface, colors.surfaceVariant, 0.10f),
        border = BorderStroke(1.dp, colors.outlineVariant.copy(alpha = 0.26f)),
        shadowElevation = 2.dp,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(contentPadding),
            verticalArrangement = verticalArrangement,
            content = content,
        )
    }
}


internal data class ProxyNavItem(
    val id: Int,
    val label: String,
    val icon: ImageVector,
)

internal fun Modifier.animatedPerimeterGlow(
    cornerRadius: androidx.compose.ui.unit.Dp,
    glowColor: Color,
    secondaryGlowColor: Color,
    baseColor: Color,
    strokeWidth: androidx.compose.ui.unit.Dp = 1.4.dp,
    durationMs: Int = 6200,
): Modifier = composed {
    val transition = rememberInfiniteTransition(label = "perimeter_glow")
    val angle by transition.animateFloat(
        initialValue = 0f,
        targetValue = 360f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = durationMs, easing = androidx.compose.animation.core.LinearEasing),
            repeatMode = RepeatMode.Restart,
        ),
        label = "perimeter_angle",
    )
    this.drawWithContent {
        drawContent()
        val strokePx = strokeWidth.toPx()
        val halfStroke = strokePx / 2f
        val r = cornerRadius.toPx()
        val topLeft = androidx.compose.ui.geometry.Offset(halfStroke, halfStroke)
        val rectSize = androidx.compose.ui.geometry.Size(size.width - strokePx, size.height - strokePx)
        val cr = androidx.compose.ui.geometry.CornerRadius(r, r)

        drawRoundRect(
            color = baseColor,
            topLeft = topLeft,
            size = rectSize,
            cornerRadius = cr,
            style = androidx.compose.ui.graphics.drawscope.Stroke(width = strokePx),
        )

        val cx = size.width / 2f
        val cy = size.height / 2f
        val shader = android.graphics.SweepGradient(
            cx,
            cy,
            intArrayOf(
                android.graphics.Color.TRANSPARENT,
                glowColor.copy(alpha = 0.85f).toArgb(),
                secondaryGlowColor.copy(alpha = 0.65f).toArgb(),
                android.graphics.Color.TRANSPARENT,
                android.graphics.Color.TRANSPARENT,
                glowColor.copy(alpha = 0.45f).toArgb(),
                android.graphics.Color.TRANSPARENT,
            ),
            floatArrayOf(0f, 0.08f, 0.16f, 0.28f, 0.50f, 0.60f, 0.72f),
        )
        val matrix = android.graphics.Matrix().apply { setRotate(angle, cx, cy) }
        shader.setLocalMatrix(matrix)
        val paint = androidx.compose.ui.graphics.Paint().apply {
            isAntiAlias = true
            style = androidx.compose.ui.graphics.PaintingStyle.Stroke
            this.strokeWidth = strokePx
            asFrameworkPaint().shader = shader
        }
        drawContext.canvas.drawRoundRect(
            left = halfStroke,
            top = halfStroke,
            right = size.width - halfStroke,
            bottom = size.height - halfStroke,
            radiusX = r,
            radiusY = r,
            paint = paint,
        )
    }
}

@Composable
internal fun ProxyNavigationBar(
    navItems: List<ProxyNavItem>,
    pagerProgress: Float,
    onTabSelected: (Int) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = MaterialTheme.colorScheme
    val isDark = colors.background.luminance() < 0.22f
    val selectedColor = colors.primary
    val unselectedColor = colors.onSurfaceVariant.copy(alpha = 0.55f)
    val shellColor = if (isDark) colors.surface.copy(alpha = 0.84f) else colors.surface.copy(alpha = 0.95f)
    val shellBorder = colors.outlineVariant.copy(alpha = 0.35f)
    val indicatorColor = colors.primary.copy(alpha = 0.18f)
    val dragVisualIndex = pagerProgress

    BoxWithConstraints(
        modifier = modifier
            .fillMaxWidth()
            .windowInsetsPadding(WindowInsets.safeDrawing.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Bottom))
            .padding(horizontal = 10.dp, vertical = 8.dp),
    ) {
        val trackPadding = 8.dp
        val itemWidth = (maxWidth - trackPadding * 2) / navItems.size
        val animatedItemWidth by androidx.compose.animation.core.animateDpAsState(
            targetValue = itemWidth,
            animationSpec = spring(
                dampingRatio = 0.85f,
                stiffness = Spring.StiffnessMediumLow,
            ),
            label = "nav_item_width",
        )
        val indicatorOffset = trackPadding + animatedItemWidth * dragVisualIndex
        val animatedIndicatorOffset by androidx.compose.animation.core.animateDpAsState(
            targetValue = indicatorOffset,
            animationSpec = spring(
                dampingRatio = 0.88f,
                stiffness = Spring.StiffnessMedium,
            ),
            label = "nav_indicator_offset",
        )

        Surface(
            shape = RoundedCornerShape(28.dp),
            color = shellColor,
            tonalElevation = 0.dp,
            shadowElevation = 10.dp,
            modifier = Modifier
                .fillMaxWidth()
                .animatedPerimeterGlow(
                    cornerRadius = 28.dp,
                    glowColor = colors.primary,
                    secondaryGlowColor = colors.tertiary,
                    baseColor = shellBorder,
                    strokeWidth = 1.4.dp,
                    durationMs = 6500,
                ),
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(72.dp),
            ) {
                Surface(
                    shape = RoundedCornerShape(20.dp),
                    color = indicatorColor,
                    border = BorderStroke(1.dp, colors.primary.copy(alpha = 0.24f)),
                    modifier = Modifier
                        .offset { IntOffset(x = animatedIndicatorOffset.roundToPx(), y = 0) }
                        .padding(vertical = 8.dp)
                        .width(animatedItemWidth)
                        .fillMaxHeight(),
                ) {}

                Row(
                    modifier = Modifier
                        .fillMaxSize()
                        .animateContentSize(
                            animationSpec = spring(
                                dampingRatio = 0.85f,
                                stiffness = Spring.StiffnessMediumLow,
                            ),
                        )
                        .padding(horizontal = trackPadding, vertical = 6.dp),
                ) {
                    navItems.forEachIndexed { index, item ->
                        val emphasis = (1f - abs(index - dragVisualIndex)).coerceIn(0f, 1f)
                        val iconColor = lerp(unselectedColor, selectedColor, emphasis)
                        val iconScale by androidx.compose.animation.core.animateFloatAsState(
                            targetValue = 0.94f + 0.18f * emphasis,
                            animationSpec = spring(
                                dampingRatio = Spring.DampingRatioMediumBouncy,
                                stiffness = Spring.StiffnessMediumLow,
                            ),
                            label = "nav_icon_scale_$index",
                        )
                        val interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() }

                        Column(
                            modifier = Modifier
                                .weight(1f)
                                .fillMaxHeight()
                                .clip(RoundedCornerShape(22.dp))
                                .clickable(
                                    interactionSource = interactionSource,
                                    indication = null,
                                ) { onTabSelected(index) },
                            verticalArrangement = Arrangement.Center,
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            Icon(
                                imageVector = item.icon,
                                contentDescription = item.label,
                                tint = iconColor,
                                modifier = Modifier
                                    .size(21.dp)
                                    .scale(iconScale),
                            )
                            Spacer(Modifier.height(3.dp))
                            Text(
                                text = item.label,
                                fontSize = if (itemWidth < 68.dp) 9.sp else 10.sp,
                                fontWeight = if (emphasis > 0.5f) FontWeight.Bold else FontWeight.Medium,
                                color = iconColor,
                                maxLines = 1,
                                softWrap = false,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.padding(horizontal = 2.dp),
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
internal fun AppBackdrop(modifier: Modifier = Modifier) {
    val colors = MaterialTheme.colorScheme
    val baseBrush = remember(colors.background, colors.surface, colors.surfaceVariant) {
        Brush.verticalGradient(
            colors = listOf(
                lerp(colors.background, colors.surface, 0.18f),
                colors.background,
                lerp(colors.surfaceVariant, colors.background, 0.72f),
            ),
        )
    }
    val topGlow = colors.primary.copy(alpha = 0.055f)
    val leftGlow = colors.tertiary.copy(alpha = 0.035f)
    val bottomGlow = colors.primary.copy(alpha = 0.03f)

    Box(
        modifier = modifier
            .background(baseBrush)
            .drawBehind {
                drawCircle(
                    brush = Brush.radialGradient(
                        colors = listOf(topGlow, Color.Transparent),
                        center = Offset(size.width * 0.8f, size.height * 0.08f),
                        radius = size.width * 0.75f,
                    ),
                    center = Offset(size.width * 0.8f, size.height * 0.08f),
                    radius = size.width * 0.75f,
                )
                drawCircle(
                    brush = Brush.radialGradient(
                        colors = listOf(leftGlow, Color.Transparent),
                        center = Offset(size.width * 0.12f, size.height * 0.42f),
                        radius = size.width * 0.65f,
                    ),
                    center = Offset(size.width * 0.12f, size.height * 0.42f),
                    radius = size.width * 0.65f,
                )
                drawCircle(
                    brush = Brush.radialGradient(
                        colors = listOf(bottomGlow, Color.Transparent),
                        center = Offset(size.width * 0.65f, size.height * 0.92f),
                        radius = size.width * 0.7f,
                    ),
                    center = Offset(size.width * 0.65f, size.height * 0.92f),
                    radius = size.width * 0.7f,
                )
            },
    )
}


@Composable
fun StatCard(
    title: String,
    value: String,
    sub: String,
    color: Color,
    icon: ImageVector? = null,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier,
        color = lerp(MaterialTheme.colorScheme.surface, MaterialTheme.colorScheme.surfaceVariant, 0.10f),
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.26f)),
        shape = RoundedCornerShape(24.dp),
        shadowElevation = 2.dp,
    ) {
        Column(Modifier.padding(14.dp)) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                if (icon != null) {
                    Icon(icon, null, tint = color, modifier = Modifier.size(14.dp))
                }
                Text(title, color = TextMuted, fontSize = 11.sp, maxLines = 1, softWrap = false, overflow = TextOverflow.Ellipsis)
            }
            Spacer(Modifier.height(4.dp))
            Text(value, color = color, fontSize = 19.sp, fontWeight = FontWeight.Bold, maxLines = 1, softWrap = false, overflow = TextOverflow.Ellipsis)
            Text(sub, color = TextMuted, fontSize = 10.5.sp, maxLines = 1, softWrap = false, overflow = TextOverflow.Ellipsis)
        }
    }
}


internal fun copyText(context: Context, text: String) {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
    cm.setPrimaryClip(ClipData.newPlainText("WrtcTun", text))
}

internal fun formatBytes(bytes: Long): String {
    return when {
        bytes < 1024 -> "$bytes B"
        bytes < 1024 * 1024 -> String.format("%.1f KB", bytes / 1024.0)
        bytes < 1024L * 1024 * 1024 -> String.format("%.2f MB", bytes / (1024.0 * 1024.0))
        else -> String.format("%.2f GB", bytes / (1024.0 * 1024.0 * 1024.0))
    }
}

internal object AppNoticeManager {
    private val scope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.Dispatchers.Main + kotlinx.coroutines.SupervisorJob())
    private var dismissJob: kotlinx.coroutines.Job? = null
    val message = kotlinx.coroutines.flow.MutableStateFlow<String?>(null)

    fun show(text: String, durationMs: Long = 2600L) {
        dismissJob?.cancel()
        message.value = text
        dismissJob = scope.launch {
            kotlinx.coroutines.delay(durationMs)
            message.value = null
        }
    }
}

internal fun showAppNotice(text: String, long: Boolean = false) {
    AppNoticeManager.show(text, if (long) 3600L else 2600L)
}

@Composable
internal fun AppNoticeOverlay(modifier: Modifier = Modifier) {
    val msg by AppNoticeManager.message.collectAsState()
    var lastText by remember { mutableStateOf("") }
    if (!msg.isNullOrBlank()) {
        lastText = msg!!
    }
    AnimatedVisibility(
        visible = !msg.isNullOrBlank(),
        enter = slideInVertically(
            initialOffsetY = { it + 60 },
            animationSpec = spring(dampingRatio = 0.78f, stiffness = 420f),
        ) + fadeIn(tween(200)),
        exit = slideOutVertically(
            targetOffsetY = { it + 60 },
            animationSpec = tween(220),
        ) + fadeOut(tween(180)),
        modifier = modifier,
    ) {
        Surface(
            shape = RoundedCornerShape(18.dp),
            color = Color(0xFFF8FAFC).copy(alpha = 0.96f),
            border = BorderStroke(1.dp, Color(0xFFE2E8F0)),
            shadowElevation = 12.dp,
            modifier = Modifier
                .padding(horizontal = 18.dp)
                .fillMaxWidth()
                .clickable { AppNoticeManager.message.value = null },
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 11.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Box(
                    modifier = Modifier
                        .size(26.dp)
                        .clip(CircleShape)
                        .background(Color(0xFF0F172A).copy(alpha = 0.08f)),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.ErrorOutline,
                        contentDescription = null,
                        tint = Color(0xFF0F172A),
                        modifier = Modifier.size(17.dp),
                    )
                }
                Text(
                    text = lastText,
                    color = Color(0xFF0F172A),
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}

