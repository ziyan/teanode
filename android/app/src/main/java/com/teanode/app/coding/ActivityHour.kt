package com.teanode.app.coding

import com.teanode.kit.coding.CodingProjectActivity
import com.teanode.kit.coding.TeamWorkItem
import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.temporal.ChronoUnit

internal data class ActivityHour(
    val start: ZonedDateTime,
    val leftFraction: Float,
    val rightFraction: Float,
    val isTimeLabel: Boolean,
    val averageSessions: Double?,
    val mergeCount: Int,
    val mergedItems: List<TeamWorkItem>,
)

/** A new half hour starts before its first reading arrives. */
internal val CodingProjectActivity.latestReading: Double?
    get() = workingSessionCounts.takeLast(2).lastOrNull { it != null }

/** Keep repeated local hours distinct and clip both end bars to the sampled day. */
internal fun CodingProjectActivity.hours(zone: ZoneId): List<ActivityHour> {
    // Feed cards carry their own sample count and step. Bound the work to one day plus its partial hours.
    if (workingSessionCounts.isEmpty() || activityStepMinutes <= 0 || workingSessionCounts.size > 25 * 60 / activityStepMinutes) return emptyList()
    val start = runCatching { Instant.parse(activityStartsAt) }.getOrNull() ?: return emptyList()
    val stepMs = activityStepMinutes * 60_000L
    val durationMs = stepMs * workingSessionCounts.size
    val end = start.plusMillis(durationMs)
    fun fraction(moment: Instant) = ((moment.toEpochMilli() - start.toEpochMilli()).toFloat() / durationMs).coerceIn(0f, 1f)
    fun hour(moment: Instant) = moment.atZone(zone).truncatedTo(ChronoUnit.HOURS)
    fun inWindow(timestamp: String): Instant? = runCatching { Instant.parse(timestamp) }.getOrNull()?.takeIf { it >= start && it < end }

    val samples = workingSessionCounts.indices.groupBy { index -> hour(start.plusMillis(stepMs * index + stepMs / 2)) }
    val merges = mergedAts.mapNotNull(::inWindow).groupingBy(::hour).eachCount()
    val items = mergedItems.mapNotNull { item -> item.mergedAt?.let(::inWindow)?.let { moment -> moment to item } }
        .sortedByDescending { it.first }.groupBy({ hour(it.first) }, { it.second })
    return generateSequence(hour(start)) { it.plusHours(1) }
        .takeWhile { it.toInstant() < end }
        .map { clockHour ->
            val observed = samples[clockHour].orEmpty().mapNotNull { index -> workingSessionCounts[index] }
            ActivityHour(
                clockHour, fraction(clockHour.toInstant()), fraction(clockHour.plusHours(1).toInstant()),
                clockHour.hour % 6 == 0 && clockHour.toInstant() >= start,
                observed.takeIf { it.isNotEmpty() }?.average(), merges[clockHour] ?: 0, items[clockHour].orEmpty(),
            )
        }.toList()
}
