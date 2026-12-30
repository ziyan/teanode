package com.teanode.app.coding

import android.graphics.Paint
import android.text.format.DateFormat
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.charts.ChartPalette
import com.teanode.app.ui.components.openWebPage
import com.teanode.kit.coding.CodingProjectActivity
import java.text.NumberFormat
import java.text.SimpleDateFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.ZonedDateTime
import java.util.Date
import kotlin.math.abs
import kotlin.math.ceil

private val scaleWidth = 28.dp

@Composable
internal fun CodingProjectActivityGraph(activity: CodingProjectActivity, postedAt: String? = null) {
    val zone = ZoneId.systemDefault()
    val hours = remember(activity, zone) { activity.hours(zone) }
    if (hours.isEmpty()) return
    val context = LocalContext.current
    val locale = LocalConfiguration.current.locales[0]
    val timeFormat = DateFormat.getTimeFormat(context)
    val isFeed = postedAt != null
    val today = LocalDate.now(zone)
    val dayFormat = DateFormat.getMediumDateFormat(context)
    @Composable fun day(moment: ZonedDateTime) = when (moment.toLocalDate()) {
        today -> stringResource(R.string.coding_activity_today)
        today.minusDays(1) -> stringResource(R.string.coding_activity_yesterday)
        else -> dayFormat.format(Date.from(moment.toInstant()))
    }
    val numberFormat = remember(locale) { NumberFormat.getNumberInstance(locale).apply { maximumFractionDigits = 1 } }
    fun time(moment: ZonedDateTime): String {
        val label = timeFormat.format(Date.from(moment.toInstant()))
        return if (zone.rules.getValidOffsets(moment.toLocalDateTime()).size > 1) "$label UTC${moment.offset}" else label
    }
    @Composable fun sessions(average: Double?, unit: Int = R.string.coding_activity_average) = if (average == null) stringResource(R.string.coding_status_no_readings)
        else stringResource(unit, numberFormat.format(average))
    @Composable fun period(): String {
        if (postedAt == null) return stringResource(R.string.coding_activity_day)
        val end = runCatching { Instant.parse(postedAt).atZone(zone) }.getOrElse {
            Instant.parse(activity.activityStartsAt).atZone(zone).plusMinutes(activity.activityStepMinutes.toLong() * activity.workingSessionCounts.size)
        }
        return if (end.toLocalDate() == today) stringResource(R.string.coding_activity_until, time(end))
            else stringResource(R.string.coding_activity_until_day, day(end), time(end))
    }
    @Composable fun hourLabel(hour: ActivityHour) = stringResource(
        R.string.coding_activity_hour, day(hour.start), time(hour.start), time(hour.start.plusHours(1)),
    )
    var selectedStart by rememberSaveable { mutableStateOf<Long?>(null) }
    val chosen = hours.find { it.start.toEpochSecond() == selectedStart }
    fun select(hour: ActivityHour, toggle: Boolean) {
        val start = hour.start.toEpochSecond()
        selectedStart = if (toggle && selectedStart == start) null else start
    }
    val sessionTitle = stringResource(R.string.coding_status_activity_sessions)
    val mergeTitle = stringResource(R.string.coding_activity_merged)
    val mergeCount = hours.sumOf { it.mergeCount }
    val background = MaterialTheme.colorScheme.surfaceContainerLow
    val highlight = MaterialTheme.colorScheme.onSurface.copy(alpha = 0.08f)
    val sessionColor = ChartPalette.seriesColor(0)
    val mergeColor = ChartPalette.seriesColor(1)
    Column(Modifier.fillMaxWidth().padding(horizontal = if (!isFeed) 16.dp else 0.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(if (chosen == null) period() else hourLabel(chosen),
            style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Column(Modifier.fillMaxWidth().background(background, RoundedCornerShape(16.dp)).padding(12.dp)) {
            ActivityLegend(sessionColor, sessionTitle,
                if (chosen == null) sessions(activity.latestReading, if (isFeed) R.string.coding_activity_end else R.string.coding_activity_now)
                else sessions(chosen.averageSessions))
            Box(Modifier.fillMaxWidth()) {
                Column(Modifier.fillMaxWidth().drawBehind {
                    if (chosen != null) {
                        val width = size.width - scaleWidth.toPx()
                        drawRect(highlight, Offset(chosen.leftFraction * width, 0f), Size((chosen.rightFraction - chosen.leftFraction) * width, size.height))
                    }
                }) {
                    ActivityPlot(activity.workingSessionCounts, hours, chosen, sessionColor, true)
                    if (mergeCount > 0) {
                        ActivityLegend(mergeColor, mergeTitle, if (chosen == null) stringResource(R.string.coding_activity_total, mergeCount)
                            else stringResource(R.string.coding_activity_hourly, chosen.mergeCount))
                        ActivityPlot(activity.workingSessionCounts, hours, chosen, mergeColor, false)
                    }
                }
                Row(Modifier.matchParentSize().padding(end = scaleWidth).testTag("project-activity").pointerInput(hours, isFeed) {
                    awaitEachGesture {
                        val down = awaitFirstDown()
                        down.consume()
                        var isDragging = false
                        while (true) {
                            val change = awaitPointerEvent().changes.firstOrNull { it.id == down.id } ?: break
                            if (change.isConsumed) break
                            val movement = change.position - down.position
                            if (!isDragging && movement.getDistance() > viewConfiguration.touchSlop) {
                                // Feed owns sideways swipes to dismiss a card.
                                if (isFeed || abs(movement.y) >= abs(movement.x)) break
                                isDragging = true
                            }
                            if (isDragging || !change.pressed) {
                                change.consume()
                                val fraction = change.position.x / size.width
                                select(hours.firstOrNull { fraction < it.rightFraction } ?: hours.last(), !isDragging)
                            }
                            if (!change.pressed) break
                        }
                    }
                }) {
                    hours.forEach { hour ->
                        val label = hourLabel(hour) + ", " + sessionTitle + " " + sessions(hour.averageSessions) +
                            ", " + mergeTitle + " " + stringResource(R.string.coding_activity_hourly, hour.mergeCount)
                        Box(Modifier.weight(hour.rightFraction - hour.leftFraction).fillMaxHeight().semantics {
                            contentDescription = label
                            selected = hour == chosen
                            onClick { select(hour, true); true }
                        })
                    }
                }
            }
            val axisFormat = if (DateFormat.is24HourFormat(context)) timeFormat else SimpleDateFormat(DateFormat.getBestDateTimePattern(locale, "ha"), locale)
            val ticks = hours.filter { it.isTimeLabel }
                .map { it.leftFraction to axisFormat.format(Date.from(it.start.toInstant())) }
            val muted = MaterialTheme.colorScheme.onSurfaceVariant
            Canvas(Modifier.fillMaxWidth().height(18.dp)) {
                val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = muted.toArgb(); textSize = 11.dp.toPx() }
                ticks.forEach { (fraction, label) ->
                    val width = paint.measureText(label)
                    val left = (fraction * (size.width - scaleWidth.toPx()) - width / 2).coerceIn(0f, maxOf(0f, size.width - width))
                    drawContext.canvas.nativeCanvas.drawText(label, left, size.height * 0.8f, paint)
                }
            }
        }
        if (!isFeed && chosen != null && chosen.mergedItems.isNotEmpty()) {
            Text(stringResource(R.string.coding_activity_items, time(chosen.start), time(chosen.start.plusHours(1))),
                style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
            chosen.mergedItems.forEach { item ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text(item.itemTitle, modifier = Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                    TextButton(onClick = { openWebPage(context, item.itemUrl) }, enabled = item.itemUrl.isNotEmpty()) { Text(item.itemLabel) }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ActivityLegend(color: Color, title: String, summary: String) {
    FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Box(Modifier.size(9.dp).background(color, RoundedCornerShape(2.dp)))
            Text(title, style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(end = 8.dp))
        }
        Text(summary, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun ActivityPlot(samples: List<Double?>, hours: List<ActivityHour>, chosen: ActivityHour?, color: Color, isSessions: Boolean) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val grid = MaterialTheme.colorScheme.outlineVariant
    val peak = if (isSessions) samples.filterNotNull().maxOrNull() ?: 0.0 else hours.maxOf { it.mergeCount }.toDouble()
    val middle = maxOf(1, ceil(peak / 2).toInt())
    Canvas(Modifier.fillMaxWidth().height(if (isSessions) 112.dp else 78.dp).padding(vertical = 10.dp)) {
        val width = size.width - scaleWidth.toPx()
        val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { this.color = muted.toArgb(); textSize = 11.dp.toPx(); textAlign = Paint.Align.RIGHT }
        fun level(amount: Double) = size.height * (1 - amount / (middle * 2)).toFloat()
        for (tick in listOf(0, middle, middle * 2)) {
            val height = level(tick.toDouble())
            drawLine(grid, Offset(0f, height), Offset(width, height))
            drawContext.canvas.nativeCanvas.drawText(tick.toString(), size.width, height + 4.dp.toPx(), paint)
        }
        if (isSessions) {
            var previous: Offset? = null
            samples.forEachIndexed { index, sample ->
                val point = sample?.let { Offset(width * (index + 0.5f) / samples.size, level(it)) }
                val start = previous
                if (point != null && start != null) {
                    drawPath(Path().apply {
                        moveTo(start.x, size.height)
                        lineTo(start.x, start.y)
                        lineTo(point.x, point.y)
                        lineTo(point.x, size.height)
                        close()
                    }, color.copy(alpha = 0.14f))
                    drawLine(color, start, point, 2.dp.toPx())
                } else if (point != null && samples.getOrNull(index + 1) == null) {
                    drawCircle(color, 2.dp.toPx(), point)
                }
                previous = point
            }
            chosen?.averageSessions?.let { average ->
                drawCircle(color, 4.dp.toPx(), Offset(width * (chosen.leftFraction + chosen.rightFraction) / 2, level(average)))
            }
        } else {
            hours.filter { it.mergeCount > 0 }.forEach { hour ->
                val top = level(hour.mergeCount.toDouble())
                val barWidth = width * (hour.rightFraction - hour.leftFraction)
                drawRoundRect(color, Offset(width * hour.leftFraction + barWidth * 0.1f, top), Size(barWidth * 0.8f, size.height - top),
                    CornerRadius(2.dp.toPx()), alpha = ChartPalette.markOpacity(hour == chosen, chosen != null))
            }
        }
    }
}
