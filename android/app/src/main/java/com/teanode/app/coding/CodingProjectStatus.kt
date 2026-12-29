package com.teanode.app.coding

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Check
import androidx.compose.material.icons.outlined.QuestionMark
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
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
internal fun CodingProjectStatus(teamProject: TeamProject, showNext: Boolean = false, showPicture: Boolean = false, showPaused: Boolean = true) {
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
        if (teamProject.isPaused && showPaused) {
            val until = teamProject.pausedUntil?.let { moment -> shortMomentText(moment) }
            Text(if (until == null) stringResource(R.string.coding_status_paused) else stringResource(R.string.coding_status_paused_until, until),
                color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.labelLarge)
        }
        val headline = report.headlineText.ifEmpty { teamProject.lead?.openingText.orEmpty() }
        if (headline.isNotEmpty()) Text(inlineMarkdown(headline), style = MaterialTheme.typography.bodyLarge, maxLines = if (report.headlineText.isEmpty()) 2 else Int.MAX_VALUE)
        if (report.projectSteps.isNotEmpty()) CodingProjectSteps(report.projectSteps)
        if (showPicture && teamProject.pictureUrl.isNotEmpty()) {
            FeedMediaImage(teamProject.pictureUrl, report.projectName, Modifier.fillMaxWidth().aspectRatio(16f / 9f).background(MaterialTheme.colorScheme.surfaceContainerHighest, RoundedCornerShape(12.dp)))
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

@Composable
internal fun CodingProjectSteps(steps: List<CodingProjectStep>) {
    if (steps.isEmpty()) return
    val activeColor = MaterialTheme.colorScheme.primary
    val waitingColor = MaterialTheme.colorScheme.tertiary
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val track = MaterialTheme.colorScheme.outlineVariant
    val fontScale = LocalDensity.current.fontScale
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val totalWidth = if (fontScale > 1.3f) maxOf(maxWidth, 92.dp * steps.size) else maxWidth
        val itemWidth = totalWidth / steps.size
        val lastDone = steps.indexOfLast { step -> step.stepState == "done" }
        Box(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())) {
            Box(Modifier.width(totalWidth)) {
                Canvas(Modifier.fillMaxWidth().height(26.dp)) {
                    val firstCenter = itemWidth.toPx() / 2f
                    val lastCenter = size.width - firstCenter
                    drawLine(track, Offset(firstCenter, size.height / 2f), Offset(lastCenter, size.height / 2f), 2.dp.toPx())
                    if (lastDone >= 0) drawLine(activeColor, Offset(firstCenter, size.height / 2f),
                        Offset(firstCenter + lastDone * itemWidth.toPx(), size.height / 2f), 2.dp.toPx())
                }
                Row {
                    steps.forEach { step ->
                        val spokenLabel = when (step.stepState) {
                            "done" -> stringResource(R.string.coding_status_step_done)
                            "in_progress" -> stringResource(R.string.coding_status_step_working)
                            "waiting_for_person" -> stringResource(R.string.coding_status_step_waiting)
                            "not_started" -> stringResource(R.string.coding_status_step_not_started)
                            else -> step.stepState
                        }
                        val isEmphasized = step.stepState == "in_progress" || step.stepState == "waiting_for_person"
                        Column(Modifier.width(itemWidth).semantics { contentDescription = "${step.stepLabel}, $spokenLabel" },
                            horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Box(Modifier.size(26.dp), contentAlignment = Alignment.Center) {
                                Canvas(Modifier.size(23.dp)) {
                                    when (step.stepState) {
                                        "done" -> drawCircle(activeColor)
                                        "waiting_for_person" -> drawCircle(waitingColor)
                                        "in_progress" -> { drawCircle(activeColor, style = Stroke(3.dp.toPx())); drawCircle(activeColor, radius = 4.dp.toPx()) }
                                        else -> drawCircle(muted, style = Stroke(2.dp.toPx()))
                                    }
                                }
                                if (step.stepState == "done") Icon(Icons.Outlined.Check, null, Modifier.size(17.dp), tint = MaterialTheme.colorScheme.onPrimary)
                                if (step.stepState == "waiting_for_person") Icon(Icons.Outlined.QuestionMark, null, Modifier.size(17.dp), tint = MaterialTheme.colorScheme.onTertiary)
                            }
                            Text(step.stepLabel, maxLines = 1, overflow = TextOverflow.Ellipsis,
                                style = MaterialTheme.typography.labelSmall, fontWeight = if (isEmphasized) FontWeight.Bold else FontWeight.Normal,
                                color = if (isEmphasized) MaterialTheme.colorScheme.onSurface else muted)
                            if (step.stepState !in listOf("done", "in_progress", "waiting_for_person", "not_started")) Text(step.stepState, style = MaterialTheme.typography.labelSmall)
                        }
                    }
                }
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
        Text(stringResource(if (activity.mergedAts.isEmpty()) R.string.coding_status_activity_sessions else R.string.coding_status_activity), style = MaterialTheme.typography.titleSmall)
        Canvas(Modifier.fillMaxWidth().height(90.dp)) {
            drawRect(background)
            val stepWidth = size.width / maxOf(1, values.size - 1)
            values.zipWithNext().forEachIndexed { index, pair ->
                val first = pair.first ?: return@forEachIndexed
                val second = pair.second ?: return@forEachIndexed
                val firstX = stepWidth * index
                val secondX = stepWidth * (index + 1)
                val firstY = size.height * (1f - (first / peak).toFloat())
                val secondY = size.height * (1f - (second / peak).toFloat())
                drawPath(Path().apply { moveTo(firstX, size.height); lineTo(firstX, firstY); lineTo(secondX, secondY); lineTo(secondX, size.height); close() }, lineColor.copy(alpha = 0.16f))
                drawLine(lineColor, Offset(firstX, firstY), Offset(secondX, secondY), strokeWidth = 3.dp.toPx())
            }
            activity.mergedAts.forEach { mergedAt ->
                if (activity.activityStepMinutes <= 0) return@forEach
                val start = runCatching { java.time.Instant.parse(activity.activityStartsAt).toEpochMilli() }.getOrNull() ?: return@forEach
                val merge = runCatching { java.time.Instant.parse(mergedAt).toEpochMilli() }.getOrNull() ?: return@forEach
                val index = (merge - start).toDouble() / (activity.activityStepMinutes * 60_000.0)
                val level = activityLevelAt(values, index) ?: return@forEach
                val x = (index / maxOf(1, values.size - 1) * size.width).toFloat()
                val y = size.height * (1f - (level / peak).toFloat().coerceIn(0f, 1f))
                drawLine(lineColor.copy(alpha = 0.45f), Offset(x, y), Offset(x, size.height), 1.dp.toPx())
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
