package com.teanode.app.chats

import com.teanode.kit.chats.AgentInteraction
import com.teanode.kit.chats.AgentMessage
import com.teanode.kit.chats.Transcript
import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.LocalDate
import java.time.ZoneId

class ConversationItemTest {
    @Test fun `a question from before local midnight stays last without repeating the day divider`() {
        val lines = Transcript(
            messages = listOf(
                AgentMessage("first", "2030-01-02T04:58:00Z", "user", "Before", authorKind = "person"),
                AgentMessage("second", "2030-01-02T05:01:00Z", "user", "After", authorKind = "person"),
            ),
            interactions = listOf(
                AgentInteraction("run", "call", "question", interactionText = "Which one?", createdAt = "2030-01-02T04:59:00Z"),
            ),
            isChat = true,
        ).lines
        val zone = ZoneId.of("-05:00")
        val today = LocalDate.of(2030, 1, 2)
        val items = ConversationItem.itemsOf(lines, zone, today)
        val firstDay = today.minusDays(1).toEpochDay()
        val before = ConversationItem.itemsOf(lines.take(1), zone, today.minusDays(1))
        assertEquals(0L, (before.first() as ConversationItem.Day).daysAgo)
        assertEquals(listOf(1L, 0L), items.filterIsInstance<ConversationItem.Day>().map { day -> day.daysAgo })
        assertEquals(
            listOf("day-$firstDay", "first", "day-${firstDay + 1}", "second", lines.last().id),
            items.map { item -> item.key },
        )
    }
}
