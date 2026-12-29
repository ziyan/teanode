package com.teanode.app.coding

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.Card
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.kit.coding.TeamAccount
import com.teanode.kit.coding.TeamComputer
import kotlin.math.roundToInt

/** A compact look at the limits and machines; pressing it opens their detail page. */
@Composable
internal fun CodingResourcesStrip(accounts: List<TeamAccount>, computers: List<TeamComputer>, onOpen: () -> Unit) {
    Card(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp).clickable(onClick = onOpen)) {
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(14.dp), horizontalArrangement = Arrangement.spacedBy(20.dp)) {
            if (accounts.isNotEmpty()) Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.coding_team_accounts), style = MaterialTheme.typography.titleSmall)
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    accounts.forEach { account -> CodingAccountRing(account) }
                }
            }
            if (computers.isNotEmpty()) Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.coding_team_computers), style = MaterialTheme.typography.titleSmall)
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    computers.forEach { computer -> CodingComputerSample(computer) }
                }
            }
        }
    }
}

@Composable
private fun CodingAccountRing(account: TeamAccount) {
    val short = account.usageWindows.firstOrNull { it.windowMinutes == 300 } ?: account.shortWindow
    val week = account.usageWindows.firstOrNull { it.windowMinutes == 10080 } ?: account.longWindow
    val shortLeft = if (short?.hasReset == true) 100 else short?.leftPercent ?: 0
    val weekLeft = if (week?.hasReset == true) 100 else week?.leftPercent ?: 0
    val lesser = minOf(shortLeft, weekLeft)
    val ringColor = if (account.isUsageLow || account.isUsedUp) MaterialTheme.colorScheme.tertiary else MaterialTheme.colorScheme.primary
    val trackColor = MaterialTheme.colorScheme.outlineVariant
    Column(Modifier.width(86.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        androidx.compose.foundation.layout.Box(Modifier.size(66.dp), contentAlignment = Alignment.Center) {
            Canvas(Modifier.size(66.dp)) {
                val outer = 5.dp.toPx()
                val inner = 5.dp.toPx()
                drawArc(trackColor, -90f, 360f, false, style = Stroke(outer))
                drawArc(ringColor.copy(alpha = 0.72f), -90f, 3.6f * weekLeft.coerceIn(0, 100), false, style = Stroke(outer, cap = StrokeCap.Round))
                val inset = 10.dp.toPx()
                drawArc(trackColor, -90f, 360f, false, topLeft = androidx.compose.ui.geometry.Offset(inset, inset),
                    size = androidx.compose.ui.geometry.Size(size.width - 2 * inset, size.height - 2 * inset), style = Stroke(inner))
                drawArc(ringColor, -90f, 3.6f * shortLeft.coerceIn(0, 100), false, topLeft = androidx.compose.ui.geometry.Offset(inset, inset),
                    size = androidx.compose.ui.geometry.Size(size.width - 2 * inset, size.height - 2 * inset), style = Stroke(inner, cap = StrokeCap.Round))
            }
            Text(if (account.isUsageLow || account.isUsedUp) "!" else "$lesser", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, color = ringColor)
        }
        if (account.isUsageLow || account.isUsedUp) {
            val reset = (if (shortLeft <= weekLeft) short else week)?.resetsAt ?: account.usedUpUntil
            if (reset != null) Text(stringResource(R.string.coding_status_back_at, shortMomentText(reset)), style = MaterialTheme.typography.labelSmall, color = ringColor)
        } else Text(account.accountName, maxLines = 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.labelSmall)
    }
}

@Composable
private fun CodingComputerSample(computer: TeamComputer) {
    val color = MaterialTheme.colorScheme.primary
    val track = MaterialTheme.colorScheme.outlineVariant
    val health = computer.computerHealth
    val memoryUsedBytes = health?.memoryUsedBytes
    val memoryTotalBytes = health?.memoryTotalBytes
    val memory = if (memoryUsedBytes != null && memoryTotalBytes != null && memoryTotalBytes > 0)
        (memoryUsedBytes.toFloat() / memoryTotalBytes).coerceIn(0f, 1f) else 0f
    Column(Modifier.width(108.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(computer.computerName, style = MaterialTheme.typography.labelLarge, maxLines = 1)
        Canvas(Modifier.width(108.dp).height(34.dp)) {
            val samples = computer.computerSamples
            if (samples.size < 2) return@Canvas
            val path = Path()
            samples.forEachIndexed { index, sample ->
                val x = size.width * index / (samples.size - 1)
                val y = size.height * (1f - sample.cpuUsedPercent.toFloat().coerceIn(0f, 100f) / 100f)
                if (index == 0) path.moveTo(x, y) else path.lineTo(x, y)
            }
            drawPath(path, color, style = Stroke(2.dp.toPx()))
        }
        Canvas(Modifier.width(108.dp).height(4.dp)) {
            drawRect(track)
            drawRect(color.copy(alpha = 0.7f), size = androidx.compose.ui.geometry.Size(size.width * memory, size.height))
        }
        Text(if (!computer.isAnswering) stringResource(R.string.coding_status_offline) else
            listOfNotNull(health?.cpuUsedPercent?.roundToInt()?.let { "$it%" }, health?.temperatureCelsius?.roundToInt()?.let { "$it°" }).joinToString(" · "),
            style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
