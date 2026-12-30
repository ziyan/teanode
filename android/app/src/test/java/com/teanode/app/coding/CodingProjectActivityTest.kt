package com.teanode.app.coding

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class CodingProjectActivityTest {
    @Test fun mergeMarkersFollowKnownSamples() {
        val samples = listOf(0.0, 2.0, null, 1.0)
        assertEquals(1.0, activityLevelAt(samples, 0.5))
        assertEquals(2.0, activityLevelAt(samples, 1.0))
        assertNull(activityLevelAt(samples, 1.5))
        assertNull(activityLevelAt(samples, 2.0))
        assertNull(activityLevelAt(samples, 3.1))
    }
}
