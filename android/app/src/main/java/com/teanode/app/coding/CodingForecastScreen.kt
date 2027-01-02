package com.teanode.app.coding

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Inbox
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.feed.feedEpochMS
import com.teanode.app.session.LocalConnection
import com.teanode.app.ui.components.EmptyState
import com.teanode.app.ui.components.LoadedContent
import com.teanode.app.ui.components.TeaNodeScreen
import com.teanode.app.ui.components.rememberLoad
import com.teanode.kit.coding.CodingForecast
import com.teanode.kit.coding.CodingUsageWindow
import com.teanode.kit.coding.codingForecasts
import com.teanode.kit.coding.codingLeadMessages
import java.text.DateFormat
import java.text.NumberFormat
import java.util.Date
import kotlin.math.abs
import kotlin.math.roundToInt

@Composable
internal fun CodingInboxScreen(projectId: String, onBack: () -> Unit) {
    val connection = LocalConnection.current
    val inbox = rememberLoad(connection, projectId) { connection.codingLeadMessages(projectId) }
    TeaNodeScreen(title = stringResource(R.string.coding_lead_messages), onBack = onBack) { padding ->
        LoadedContent(inbox, Modifier.padding(padding), isEmpty = { reports -> reports.isEmpty() },
            empty = { EmptyState(Icons.Outlined.Inbox, stringResource(R.string.coding_lead_none)) }) { reports ->
            LazyColumn {
                items(reports, key = { report -> report.id }) { report ->
                    Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(report.senderName, style = MaterialTheme.typography.titleMedium)
                        SelectionContainer { Text(report.messageText) }
                        var isExpanded by remember { mutableStateOf(false) }
                        Row(Modifier.fillMaxWidth().clickable { isExpanded = !isExpanded }, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            if (report.isUrgent) WarningText(stringResource(R.string.coding_team_urgent))
                            MutedText(stringResource(if (report.toldAt == null) R.string.coding_lead_waiting else R.string.coding_lead_told))
                            val createdAt = feedEpochMS(report.createdAt)
                            MutedText(if (isExpanded && createdAt != null) DateFormat.getDateTimeInstance().format(Date(createdAt)) else agoText(report.createdAt))
                        }
                    }
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                }
            }
        }
    }
}

@Composable
internal fun ForecastText(window: CodingUsageWindow) {
    val forecast = window.forecast ?: return
    val reset = window.resetsAt ?: return
    if (forecast.isStale) {
        MutedText(stringResource(R.string.coding_forecast_old, agoText(forecast.observedAt)))
        return
    }
    val words = if (feedEpochMS(forecast.projectedAt) == feedEpochMS(reset)) {
        stringResource(R.string.coding_forecast_reset, forecast.projectedPercent.roundToInt(), shortMomentText(reset))
    } else {
        stringResource(R.string.coding_forecast_exhaustion, shortMomentText(forecast.projectedAt), shortMomentText(reset))
    }
    if (forecast.isWarning) WarningText(words) else MutedText(words)
    if (forecast.isAverage) MutedText(stringResource(R.string.coding_forecast_average))
}

@Composable
internal fun CodingForecastScreen(accountKey: String, onBack: () -> Unit) {
    val connection = LocalConnection.current
    val forecasts = rememberLoad(connection, accountKey) { connection.codingForecasts() }
    TeaNodeScreen(title = stringResource(R.string.coding_forecast), onBack = onBack) { padding ->
        LoadedContent(forecasts, Modifier.padding(padding)) { accounts ->
            val account = accounts.firstOrNull { candidate -> candidate.accountKey == accountKey }
            if (account == null) {
                MutedText(stringResource(R.string.coding_forecast_missing), Modifier.padding(16.dp))
            } else {
                LazyColumn {
                    item { Text(account.accountName, Modifier.padding(16.dp), style = MaterialTheme.typography.titleLarge) }
                    items(account.usageWindows) { window ->
                        TeamCard {
                            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                val label = if (window == account.longWindow) R.string.coding_team_week else R.string.coding_team_hours
                                UsageLine(stringResource(label), window, window.forecast?.isWarning == true)
                                ForecastText(window)
                                window.forecast?.let { forecast -> UsageChart(window, forecast) }
                            }
                        }
                    }
                }
            }
        }
    }
}

private data class UsagePoint(val momentMs: Long, val usedPercent: Double)

@Composable
private fun UsageChart(window: CodingUsageWindow, forecast: CodingForecast) {
    val resetMs = window.resetsAt?.let { reset -> feedEpochMS(reset) } ?: return
    val durationMs = window.windowMinutes * 60_000L
    if (durationMs <= 0) return
    val startMs = resetMs - durationMs
    val last = UsagePoint(feedEpochMS(forecast.observedAt) ?: return, window.usedPercent)
    val projection = feedEpochMS(forecast.projectedAt)?.takeUnless { forecast.isStale }?.let { moment -> UsagePoint(moment, forecast.projectedPercent) }
    val points = remember(forecast) {
        forecast.samples.mapNotNull { sample -> feedEpochMS(sample.observedAt)?.let { moment -> UsagePoint(moment, sample.usedPercent) } } + last
    }
    var selected by remember(forecast) { mutableStateOf(last) }
    val accent = MaterialTheme.colorScheme.primary
    val projectedColor = if (forecast.isWarning) askingColor else accent
    val rules = mutedColor()
    val dateFormat = DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT)
    val percent = NumberFormat.getNumberInstance().apply { maximumFractionDigits = 1 }.format(selected.usedPercent)
    Text(stringResource(R.string.coding_forecast_point, percent, dateFormat.format(Date(selected.momentMs))), style = MaterialTheme.typography.bodyMedium)
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Column(Modifier.height(172.dp), verticalArrangement = Arrangement.SpaceBetween) {
            listOf(100, 50, 0).forEach { tick -> MutedText("$tick%") }
        }
        Canvas(Modifier.weight(1f).height(172.dp).padding(vertical = 8.dp).pointerInput(forecast) {
            detectTapGestures(onPress = { position ->
                val moment = startMs + (position.x.toDouble() / size.width * durationMs).toLong()
                selected = if (projection != null && moment > last.momentMs && projection.momentMs > last.momentMs) {
                    val fraction = ((moment - last.momentMs).toDouble() / (projection.momentMs - last.momentMs)).coerceAtMost(1.0)
                    UsagePoint(minOf(moment, projection.momentMs), last.usedPercent + fraction * (projection.usedPercent - last.usedPercent))
                } else points.minBy { point -> abs(point.momentMs - moment) }
            })
        }) {
            fun point(reading: UsagePoint) = Offset(
                size.width * ((reading.momentMs - startMs).toFloat() / durationMs).coerceIn(0f, 1f),
                size.height * (1f - reading.usedPercent.toFloat() / 100f),
            )
            listOf(0f, size.height / 2f, size.height).forEach { height ->
                drawLine(rules.copy(alpha = 0.5f), Offset(0f, height), Offset(size.width, height), 1.dp.toPx())
            }
            drawLine(rules, Offset(size.width, 0f), Offset(size.width, size.height), 1.dp.toPx())
            points.zipWithNext { before, after -> drawLine(accent, point(before), point(after), 2.dp.toPx()) }
            if (projection != null) {
                drawLine(projectedColor, point(last), point(projection), 2.dp.toPx(),
                    pathEffect = PathEffect.dashPathEffect(floatArrayOf(5.dp.toPx(), 4.dp.toPx())))
            }
            drawCircle(accent, 4.dp.toPx(), point(selected))
        }
    }
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        MutedText(dateFormat.format(Date(startMs)))
        MutedText(dateFormat.format(Date(resetMs)))
    }
    if (projection != null) MutedText(stringResource(R.string.coding_forecast_dashed))
}
