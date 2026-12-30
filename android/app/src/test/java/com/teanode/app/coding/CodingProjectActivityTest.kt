package com.teanode.app.coding

import com.teanode.kit.coding.CodingProjectActivity
import com.teanode.kit.coding.TeamWorkItem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneId
import java.time.ZoneOffset

class CodingProjectActivityTest {
    private val day = CodingProjectActivity(
        activityStartsAt = "2030-01-01T00:30:00Z",
        workingSessionCounts = listOf(1.0, null, 2.0, null, null, 3.0, 5.0, 6.0),
    )

    @Test fun newestReadingOnlyLooksBackOneStep() {
        assertEquals(6.0, day.latestReading)
        assertEquals(6.0, day.copy(workingSessionCounts = listOf(6.0, null)).latestReading)
        assertEquals(0.0, day.copy(workingSessionCounts = listOf(6.0, 0.0)).latestReading)
        assertNull(day.copy(workingSessionCounts = listOf(6.0, null, null)).latestReading)
    }

    @Test fun hourBoundaryBelongsToNewHourAndCoincidentMergesCount() {
        val boundary = "2030-01-01T04:00:00Z"
        val later = "2030-01-01T04:12:00Z"
        val hours = day.copy(
            mergedAts = List(99) { boundary } + later,
            mergedItems = listOf(TeamWorkItem(itemLabel = "#1", mergedAt = boundary), TeamWorkItem(itemLabel = "#2", mergedAt = later)),
        ).hours(ZoneOffset.UTC)
        assertEquals(listOf(0, 0, 0, 0, 100), hours.map { it.mergeCount })
        assertEquals(listOf(1.0, 2.0, null, 4.0, 6.0), hours.map { it.averageSessions })
        assertEquals(listOf("#2", "#1"), hours.last().mergedItems.map { it.itemLabel })
        assertEquals(0.875f, hours.last().leftFraction)
        assertEquals(1f, hours.last().rightFraction)
    }

    @Test fun malformedCardCannotGenerateAnUnboundedTimeline() {
        assertTrue(day.copy(activityStepMinutes = Int.MAX_VALUE).hours(ZoneOffset.UTC).isEmpty())
        assertTrue(day.copy(workingSessionCounts = List(51) { 1.0 }).hours(ZoneOffset.UTC).isEmpty())
    }

    @Test fun rollingDayIncludesBothPartialSteps() {
        val hours = day.copy(
            workingSessionCounts = List(49) { 2.0 },
            mergedAts = listOf("2030-01-01T00:55:00Z", "2030-01-02T00:42:00Z"),
        ).hours(ZoneOffset.UTC)
        assertEquals(25, hours.size)
        assertEquals(1, hours.first().mergeCount)
        assertEquals(1, hours.last().mergeCount)
        assertEquals(1f, hours.last().rightFraction)
    }

    @Test fun halfHourOffsetUsesLocalClockHoursWithoutMerges() {
        val hours = day.hours(ZoneId.of("Asia/Kolkata"))
        assertEquals(listOf(6, 7, 8, 9), hours.map { it.start.hour })
        assertTrue(hours.all { it.mergeCount == 0 && it.mergedItems.isEmpty() })
        assertNull(hours.firstOrNull { it.start.minute != 0 })
    }

    @Test fun repeatedClockHourHasTwoSeparateBucketsEvenWithoutItemDetails() {
        val hours = day.copy(
            activityStartsAt = "2030-11-03T04:00:00Z",
            mergedAts = listOf("2030-11-03T05:30:00Z", "2030-11-03T06:30:00Z"),
        ).hours(ZoneId.of("America/New_York"))
        assertEquals(listOf(0, 1, 1, 2), hours.map { it.start.hour })
        assertEquals(listOf(0, 1, 1, 0), hours.map { it.mergeCount })
        assertTrue(hours.all { it.mergedItems.isEmpty() })
    }
}
