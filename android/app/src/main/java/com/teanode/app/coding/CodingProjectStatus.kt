package com.teanode.app.coding

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.feed.FeedMediaImage
import com.teanode.kit.coding.CodingProjectActivity
import com.teanode.kit.coding.CodingProjectStep
import com.teanode.kit.coding.TeamProject
import kotlin.math.roundToInt
import kotlin.math.floor

/** The part of a project status shared by its card and its own page. */
@Composable
internal fun CodingProjectStatus(teamProject: TeamProject, showNext: Boolean = false, showPicture: Boolean = false) {
    val report = teamProject.project
    val fraction = teamProject.progressFraction ?: report.progressFraction
    val change = teamProject.progressChange
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        if (fraction != null) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("${(fraction * 100).roundToInt()}%", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
                if (change != null && change != 0f) {
                    val points = (change * 100).roundToInt()
                    Text(if (points > 0) "+$points" else "$points", color = if (points > 0) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            CodingProjectProgress(fraction, change)
        }
        if (teamProject.isPaused) {
            val until = teamProject.pausedUntil?.let { moment -> shortMomentText(moment) }
            Text(if (until == null) stringResource(R.string.coding_status_paused) else stringResource(R.string.coding_status_paused_until, until),
                color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.labelLarge)
        }
        val headline = report.headlineText.ifEmpty { teamProject.lead?.openingText.orEmpty() }
        if (headline.isNotEmpty()) Text(headline, style = MaterialTheme.typography.bodyLarge, maxLines = if (report.headlineText.isEmpty()) 2 else Int.MAX_VALUE)
        if (report.projectSteps.isNotEmpty()) CodingProjectSteps(report.projectSteps)
        if (showPicture && teamProject.pictureUrl.isNotEmpty()) {
            FeedMediaImage(teamProject.pictureUrl, report.projectName, Modifier.fillMaxWidth().height(170.dp).background(MaterialTheme.colorScheme.surfaceContainerHighest, RoundedCornerShape(12.dp)))
        }
        if (showNext && report.nextText.isNotEmpty()) Text(stringResource(R.string.coding_status_next, report.nextText))
    }
}

@Composable
internal fun CodingProjectProgress(fraction: Float, change: Float?) {
    val color = MaterialTheme.colorScheme.primary
    val background = MaterialTheme.colorScheme.surfaceContainerHighest
    val previous = (fraction - (change ?: 0f)).coerceIn(0f, 1f)
    Canvas(Modifier.fillMaxWidth().height(8.dp).semantics { contentDescription = "${(fraction * 100).roundToInt()}%" }) {
        drawRect(background)
        drawRect(color.copy(alpha = 0.62f), size = Size(size.width * previous, size.height))
        if (fraction > previous) drawRect(color, topLeft = Offset(size.width * previous, 0f), size = Size(size.width * (fraction - previous), size.height))
        if (fraction < previous) drawRect(color.copy(alpha = 0.35f), topLeft = Offset(size.width * fraction, 0f), size = Size(size.width * (previous - fraction), size.height))
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun CodingProjectSteps(steps: List<CodingProjectStep>) {
    FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        steps.forEach { step ->
            val (symbol, label, color) = when (step.stepState) {
                "done" -> Triple("✓", R.string.coding_status_step_done, MaterialTheme.colorScheme.primary)
                "in_progress" -> Triple("◐", R.string.coding_status_step_working, MaterialTheme.colorScheme.primary)
                "waiting_for_person" -> Triple("?", R.string.coding_status_step_waiting, MaterialTheme.colorScheme.tertiary)
                "not_started" -> Triple("○", R.string.coding_status_step_not_started, MaterialTheme.colorScheme.onSurfaceVariant)
                else -> Triple(step.stepState, R.string.coding_status_step_not_started, MaterialTheme.colorScheme.onSurfaceVariant)
            }
            val spokenLabel = if (step.stepState in listOf("done", "in_progress", "waiting_for_person", "not_started")) stringResource(label) else step.stepState
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp),
                modifier = Modifier.semantics { contentDescription = "${step.stepLabel}, $spokenLabel" }) {
                Text(symbol, color = color, fontWeight = FontWeight.Bold)
                Text(step.stepLabel, style = MaterialTheme.typography.labelMedium)
            }
        }
    }
}

/** A day of session activity, with one marker for each merged change. */
@Composable
internal fun CodingProjectActivityGraph(activity: CodingProjectActivity) {
    val values = activity.workingSessionCounts
    if (values.isEmpty()) return
    val lineColor = MaterialTheme.colorScheme.primary
    val background = MaterialTheme.colorScheme.surfaceContainerHighest
    val peak = maxOf(1.0, values.filterNotNull().maxOrNull() ?: 1.0)
    Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(stringResource(R.string.coding_status_activity), style = MaterialTheme.typography.titleSmall)
        Canvas(Modifier.fillMaxWidth().height(90.dp)) {
            drawRect(background)
            val stepWidth = size.width / maxOf(1, values.size - 1)
            values.zipWithNext().forEachIndexed { index, pair ->
                val first = pair.first ?: return@forEachIndexed
                val second = pair.second ?: return@forEachIndexed
                drawLine(lineColor, Offset(stepWidth * index, size.height * (1f - (first / peak).toFloat())),
                    Offset(stepWidth * (index + 1), size.height * (1f - (second / peak).toFloat())), strokeWidth = 3.dp.toPx())
            }
            activity.mergedAts.forEach { mergedAt ->
                if (activity.activityStepMinutes <= 0) return@forEach
                val start = runCatching { java.time.Instant.parse(activity.activityStartsAt).toEpochMilli() }.getOrNull() ?: return@forEach
                val merge = runCatching { java.time.Instant.parse(mergedAt).toEpochMilli() }.getOrNull() ?: return@forEach
                val index = (merge - start).toDouble() / (activity.activityStepMinutes * 60_000.0)
                val level = activityLevelAt(values, index) ?: return@forEach
                val x = (index / maxOf(1, values.size - 1) * size.width).toFloat()
                val y = size.height * (1f - (level / peak).toFloat().coerceIn(0f, 1f))
                drawCircle(lineColor, radius = 4.dp.toPx(), center = Offset(x, y))
            }
        }
    }
}

internal fun activityLevelAt(values: List<Double?>, index: Double): Double? {
    if (!index.isFinite() || index < 0 || index > values.lastIndex.toDouble()) return null
    val beforeIndex = floor(index).toInt()
    val before = values[beforeIndex] ?: return null
    if (index == beforeIndex.toDouble()) return before
    val after = values.getOrNull(beforeIndex + 1) ?: return null
    return before + (after - before) * (index - beforeIndex)
}
