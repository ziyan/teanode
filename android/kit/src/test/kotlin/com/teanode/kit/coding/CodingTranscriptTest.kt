package com.teanode.kit.coding

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class CodingTranscriptTest {
    private fun turn(id: String) = HerdrTurn("agent", id, turnId = id)

    @Test fun `a moving page keeps the first turn and refreshes the overlapping reply`() {
        val previous = (1..50).map { turn(it.toString()) }
        val latest = previous.drop(1).dropLast(1) + turn("50").copy(turnText = "Finished") + turn("51")
        assertEquals(previous.take(1) + latest, joinCodingTurns(previous, latest, isReadingEarlier = true))
        assertEquals(latest, joinCodingTurns(previous, latest, isReadingEarlier = false))
    }

    @Test fun `a gap waits for the reader to open the latest page`() {
        val latest = listOf(turn("new"))
        assertNull(joinCodingTurns(listOf(turn("old")), latest, isReadingEarlier = true))
        assertEquals(latest, joinCodingTurns(emptyList(), latest, isReadingEarlier = true))
    }

    @Test fun `a refresh keeps loaded tool detail without losing new words`() {
        val previous = turn("tool").copy(toolInputText = "details")
        val latest = turn("tool").copy(turnText = "Finished")
        assertEquals(listOf(latest.copy(toolInputText = "details")), joinCodingTurns(listOf(previous), listOf(latest), true))
    }

    @Test fun `the last row must end in view within the slack`() {
        assertFalse(shouldFollowCodingEnd(4, 5, 1500, 400, 8, false, false))
        assertFalse(shouldFollowCodingEnd(3, 5, 400, 400, 8, false, false))
        assertTrue(shouldFollowCodingEnd(4, 5, 408, 400, 8, false, false))
        assertFalse(shouldFollowCodingEnd(4, 5, 409, 400, 8, false, false))
    }

    @Test fun `scrolling wins even over a new question`() {
        assertFalse(shouldFollowCodingEnd(4, 5, 400, 400, 8, true, false))
        assertFalse(shouldFollowCodingEnd(1, 5, 400, 400, 8, true, true))
        assertTrue(shouldFollowCodingEnd(1, 5, 400, 400, 8, false, true))
    }
}
