package com.teanode.app.coding

import android.text.format.DateUtils
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Spacer
import androidx.compose.ui.draw.alpha
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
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
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.teanode.app.R
import com.teanode.app.shell.LocalAppNavigator
import com.teanode.app.feed.feedEpochMS
import com.teanode.app.ui.theme.warningColor
import com.teanode.app.ui.theme.warningTextColor
import com.teanode.kit.coding.codingAgentNameOf
import com.teanode.kit.coding.TeamAccount
import com.teanode.kit.coding.TeamComputer
import kotlin.math.roundToInt

/** What every account has left; its last row opens their page. */
@Composable
internal fun CodingAccountsOverview(accounts: List<TeamAccount>, onOpen: () -> Unit) {
    CodingOverviewCard(
        stringResource(R.string.coding_team_accounts), stringResource(R.string.coding_status_ring_hint),
        stringResource(R.string.coding_status_all_accounts), accounts, onOpen,
    ) { account, modifier -> CodingAccountRing(account, codingAccountText(account, accounts), modifier) }
}

/** How busy every computer is; its last row opens their page. */
@Composable
internal fun CodingComputersOverview(computers: List<TeamComputer>, onOpen: () -> Unit) {
    CodingOverviewCard(
        stringResource(R.string.coding_team_computers), stringResource(R.string.coding_status_computer_hint),
        stringResource(R.string.coding_status_all_computers), computers, onOpen,
    ) { computer, modifier -> CodingComputerSample(computer, modifier) }
}

/** A card as wide as the screen whose items share its width, on more lines when they do not fit beside each other. */
@Composable
private fun <Item> CodingOverviewCard(title: String, hint: String, openText: String, items: List<Item>, onOpen: () -> Unit, drawItem: @Composable (Item, Modifier) -> Unit) {
    val itemWidth = if (LocalDensity.current.fontScale > 1.3f) 130.dp else 60.dp
    TeamCard {
        Column(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), itemVerticalAlignment = Alignment.CenterVertically) {
                Text(title, style = MaterialTheme.typography.titleSmall)
                Text(hint, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            BoxWithConstraints(Modifier.fillMaxWidth()) {
                val columnCount = ((maxWidth + 6.dp) / (itemWidth + 6.dp)).toInt().coerceIn(1, items.size.coerceAtLeast(1))
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    items.chunked(columnCount).forEach { line ->
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            line.forEach { item -> drawItem(item, Modifier.weight(1f)) }
                            repeat(columnCount - line.size) { Spacer(Modifier.weight(1f)) }
                        }
                    }
                }
            }
        }
        HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = MaterialTheme.colorScheme.outlineVariant)
        Row(Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onOpen).padding(horizontal = 16.dp, vertical = 14.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(openText, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
            Icon(Icons.AutoMirrored.Outlined.KeyboardArrowRight, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}
@Composable
private fun CodingAccountRing(account: TeamAccount, accountText: String, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val ringNumberStyle = MaterialTheme.typography.labelLarge
    val ringNumberSize = (ringNumberStyle.fontSize.value / LocalDensity.current.fontScale.coerceAtLeast(1f)).sp
    val short = account.shortWindow
    val week = account.longWindow
    val shortLeft = if (short?.hasReset == true) 100 else short?.leftPercent ?: 0
    val weekLeft = if (week?.hasReset == true) 100 else week?.leftPercent ?: 0
    val lesser = minOf(shortLeft, weekLeft)
    val normalColor = MaterialTheme.colorScheme.primary
    val navigator = LocalAppNavigator.current
    val first = account.usageWindows.firstOrNull { window -> window.forecast?.isFirst == true }
    val forecast = first?.forecast
    val isWarned = account.isUsageLow || account.isUsedUp || forecast?.isWarning == true
    val outerColor = if (isWarned && weekLeft <= shortLeft) warningColor else normalColor
    val innerColor = if (isWarned && shortLeft <= weekLeft) warningColor else normalColor
    val trackColor = MaterialTheme.colorScheme.outlineVariant
    val ring = if (forecast == null) modifier else modifier.clickable(role = Role.Button) {
        navigator.navigate(codingForecastRoute(account.accountKey))
    }
    Column(ring, horizontalAlignment = Alignment.CenterHorizontally) {
        Box(Modifier.size(50.dp), contentAlignment = Alignment.Center) {
            Canvas(Modifier.size(50.dp)) {
                val outer = 4.dp.toPx()
                val inner = 4.dp.toPx()
                drawArc(trackColor, -90f, 360f, false, style = Stroke(outer))
                drawArc(outerColor.copy(alpha = 0.72f), -90f, 3.6f * weekLeft.coerceIn(0, 100), false, style = Stroke(outer, cap = StrokeCap.Round))
                val inset = 8.dp.toPx()
                drawArc(trackColor, -90f, 360f, false, topLeft = androidx.compose.ui.geometry.Offset(inset, inset),
                    size = androidx.compose.ui.geometry.Size(size.width - 2 * inset, size.height - 2 * inset), style = Stroke(inner))
                drawArc(innerColor, -90f, 3.6f * shortLeft.coerceIn(0, 100), false, topLeft = androidx.compose.ui.geometry.Offset(inset, inset),
                    size = androidx.compose.ui.geometry.Size(size.width - 2 * inset, size.height - 2 * inset), style = Stroke(inner, cap = StrokeCap.Round))
            }
            if (isWarned) Icon(Icons.Outlined.WarningAmber, null, Modifier.size(16.dp), tint = warningColor)
            else Text("$lesser", style = ringNumberStyle.copy(fontSize = ringNumberSize), fontWeight = FontWeight.Bold, color = normalColor)
        }
        val toolName = when (account.codingAgentKind) { "claude" -> "Claude"; else -> codingAgentNameOf(account.codingAgentKind) }
        Text(toolName, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.Bold)
        Text(accountText, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.labelSmall)
        if (forecast != null) {
            val reset = first.resetsAt
            val summary = when {
                forecast.isStale -> stringResource(R.string.coding_forecast_old, agoText(forecast.observedAt))
                reset != null && feedEpochMS(forecast.projectedAt) != feedEpochMS(reset) ->
                    stringResource(R.string.coding_forecast_out, shortMomentText(forecast.projectedAt)) + "\n" +
                        stringResource(R.string.coding_status_back_at, shortMomentText(reset))
                else -> stringResource(R.string.coding_forecast_total, forecast.projectedPercent.roundToInt())
            } + if (!forecast.isStale && forecast.isAverage) "\n" + stringResource(R.string.coding_forecast_average) else ""
            Text(summary, textAlign = TextAlign.Center, style = MaterialTheme.typography.labelSmall,
                color = if (forecast.isWarning) MaterialTheme.colorScheme.warningTextColor else mutedColor())
        } else if (isWarned) {
            val reset = codingAccountRecoveryAt(account)
            val timeText = reset?.let { moment -> feedEpochMS(moment) }?.let { milliseconds ->
                val day = when {
                    DateUtils.isToday(milliseconds) -> 0
                    kotlin.math.abs(milliseconds - System.currentTimeMillis()) < 6 * DateUtils.DAY_IN_MILLIS -> DateUtils.FORMAT_SHOW_WEEKDAY
                    else -> DateUtils.FORMAT_SHOW_DATE or DateUtils.FORMAT_NO_YEAR
                }
                DateUtils.formatDateTime(context, milliseconds, day or DateUtils.FORMAT_SHOW_TIME or DateUtils.FORMAT_ABBREV_ALL)
            }
            if (timeText != null) {
                val spokenTime = stringResource(R.string.coding_status_back_at, timeText)
                Text(stringResource(R.string.coding_status_back), Modifier.fillMaxWidth(), textAlign = TextAlign.Center,
                    style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.warningTextColor)
                Text(timeText, Modifier.fillMaxWidth().semantics { contentDescription = spokenTime }, maxLines = 3,
                    overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center,
                    style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.warningTextColor)
            }
        }
    }
}

internal fun codingAccountText(account: TeamAccount, accounts: List<TeamAccount>): String {
    val sameToolAccounts = accounts.filter { other -> other !== account && other.codingAgentKind == account.codingAgentKind }
    if (account.planName.isNotEmpty() && sameToolAccounts.none { other -> other.planName == account.planName }) return account.planName
    if (account.organizationName.isNotEmpty() && sameToolAccounts.none { other -> other.organizationName == account.organizationName }) return account.organizationName
    return account.accountEmail.ifEmpty { account.organizationName.ifEmpty { account.planName } }
}

internal fun codingAccountRecoveryAt(account: TeamAccount): String? {
    if (account.isUsedUp && account.usedUpUntil != null) return account.usedUpUntil
    val short = account.shortWindow
    val week = account.longWindow
    val shortUsed = short?.takeUnless { it.hasReset }?.usedPercent ?: 0.0
    val weekUsed = week?.takeUnless { it.hasReset }?.usedPercent ?: 0.0
    if (shortUsed >= 100 && weekUsed >= 100) {
        return listOfNotNull(week?.resetsAt, short?.resetsAt).maxByOrNull { feedEpochMS(it) ?: Long.MIN_VALUE }
    }
    if (weekUsed >= 80 && weekUsed > shortUsed) return week?.resetsAt
    if (shortUsed >= 80) return short?.resetsAt
    return account.usedUpUntil ?: short?.resetsAt ?: week?.resetsAt
}

@Composable
private fun CodingComputerSample(computer: TeamComputer, modifier: Modifier = Modifier) {
    val color = MaterialTheme.colorScheme.primary
    val track = MaterialTheme.colorScheme.outlineVariant
    val health = computer.computerHealth
    val memoryUsedBytes = health?.memoryUsedBytes
    val memoryTotalBytes = health?.memoryTotalBytes
    val memory = if (memoryUsedBytes != null && memoryTotalBytes != null && memoryTotalBytes > 0)
        (memoryUsedBytes.toFloat() / memoryTotalBytes).coerceIn(0f, 1f) else 0f
    Column(modifier.then(if (computer.isAnswering) Modifier else Modifier.alpha(0.5f)), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(computer.computerName, style = MaterialTheme.typography.labelLarge, maxLines = 1)
        Canvas(Modifier.fillMaxWidth().height(34.dp)) {
            val samples = computer.computerSamples
            if (samples.size < 2) return@Canvas
            val path = Path()
            val fill = Path()
            samples.forEachIndexed { index, sample ->
                val x = size.width * index / (samples.size - 1)
                val y = size.height * (1f - sample.cpuUsedPercent.toFloat().coerceIn(0f, 100f) / 100f)
                if (index == 0) path.moveTo(x, y) else path.lineTo(x, y)
                if (index == 0) { fill.moveTo(x, size.height); fill.lineTo(x, y) } else fill.lineTo(x, y)
            }
            fill.lineTo(size.width, size.height)
            fill.close()
            drawPath(fill, color.copy(alpha = 0.2f))
            drawPath(path, color, style = Stroke(2.dp.toPx()))
        }
        if (computer.computerSamples.size < 2) Text(stringResource(R.string.coding_status_no_readings), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Canvas(Modifier.fillMaxWidth().height(4.dp)) {
            drawRect(track)
            drawRect(color.copy(alpha = 0.7f), size = androidx.compose.ui.geometry.Size(size.width * memory, size.height))
        }
        Text(if (!computer.isAnswering) stringResource(R.string.coding_status_offline) else
            listOfNotNull(health?.cpuUsedPercent?.roundToInt()?.let { "$it%" }, health?.temperatureCelsius?.roundToInt()?.let { "$it°" }).joinToString(" · "),
            style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
