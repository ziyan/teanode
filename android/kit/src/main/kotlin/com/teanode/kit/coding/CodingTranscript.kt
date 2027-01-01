package com.teanode.kit.coding

/** A null result means the new page is out of reach. Keep the reader's page until they open the new one. */
fun joinCodingTurns(previous: List<HerdrTurn>, latest: List<HerdrTurn>, isReadingEarlier: Boolean): List<HerdrTurn>? {
    if (previous.isEmpty()) return latest
    val boundary = if (isReadingEarlier) {
        val firstId = latest.firstOrNull()?.turnId?.ifEmpty { null } ?: return null
        previous.indexOfFirst { it.turnId == firstId }.takeIf { it >= 0 } ?: return null
    } else 0
    val detailed = previous.filter { it.turnId.isNotEmpty() && it.isToolDetailLoaded }.associateBy { it.turnId }
    return previous.take(boundary) + latest.map { turn ->
        val loaded = detailed[turn.turnId]
        if (loaded == null || turn.isToolDetailLoaded) turn
        else turn.copy(toolInputText = loaded.toolInputText, toolResultText = loaded.toolResultText)
    }
}

fun shouldFollowCodingEnd(
    lastIndex: Int,
    itemCount: Int,
    lastBottomPx: Int,
    viewportEndPx: Int,
    slackPx: Int,
    isScrolling: Boolean,
    isNewQuestion: Boolean,
): Boolean = !isScrolling && (isNewQuestion || (itemCount > 0 && lastIndex == itemCount - 1 && lastBottomPx <= viewportEndPx + slackPx))
