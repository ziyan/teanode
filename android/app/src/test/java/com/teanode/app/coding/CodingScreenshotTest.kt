package com.teanode.app.coding

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.unit.dp
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import com.teanode.app.chats.Dictation
import org.robolectric.RuntimeEnvironment
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToIndex
import com.teanode.app.demo.DemoHost
import com.teanode.app.demo.DemoServer
import com.teanode.app.screenshots.Look
import com.teanode.app.screenshots.PHONE_QUALIFIERS
import com.teanode.app.screenshots.WithFontScale
import com.teanode.app.screenshots.photograph
import com.teanode.app.screenshots.photographScreen
import com.teanode.app.session.LocalConnection
import com.teanode.kit.Connection
import com.teanode.kit.HTTPRequest
import com.teanode.kit.HTTPResponse
import com.teanode.kit.HTTPTransport
import com.teanode.kit.coding.HerdrRead
import com.teanode.kit.coding.HerdrTurn
import com.teanode.kit.coding.readHerdrSession
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** Photographs of every Coding screen and state, in demo mode, light and dark, and the dense ones at the largest text. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [34], qualifiers = PHONE_QUALIFIERS)
class CodingScreenshotTest {
    @get:Rule
    val composeRule = createComposeRule()

    private fun draw(look: Look, fontScale: Float = 1f, content: @Composable () -> Unit) {
        composeRule.setContent { WithFontScale(fontScale) { DemoHost(appearance = look.appearance) { content() } } }
        composeRule.waitForIdle()
        composeRule.waitForIdle()
    }

    @Test fun `list light`() { draw(Look.Light) { CodingSection(CodingView.Sessions, onBack = {}) }; composeRule.photograph("coding-list-light") }

    @Test fun `list dark`() { draw(Look.Dark) { CodingSection(CodingView.Sessions, onBack = {}) }; composeRule.photograph("coding-list-dark") }

    @Test fun `list at the largest text`() { draw(Look.Light, 2f) { CodingSection(CodingView.Sessions, onBack = {}) }; composeRule.photograph("coding-list-largest-text-light") }

    @Test fun `list menu`() {
        draw(Look.Light) { CodingSection(CodingView.Sessions, onBack = {}) }
        composeRule.onNodeWithContentDescription("Coding actions").performClick()
        composeRule.waitForIdle()
        composeRule.photographScreen("coding-list-menu-light")
    }

    @Test fun `the question stays in place while the turns load`() {
        val demo = DemoServer.transport()
        val historyRequested = CompletableDeferred<Unit>()
        val releaseHistory = CompletableDeferred<Unit>()
        val connection = Connection(DemoServer.account, object : HTTPTransport {
            override suspend fun send(request: HTTPRequest): HTTPResponse {
                if ("ReadAgentHerdrSession" in request.body?.decodeToString().orEmpty()) {
                    historyRequested.complete(Unit)
                    releaseHistory.await()
                }
                return demo.send(request)
            }
        })
        draw(Look.Light) {
            CompositionLocalProvider(LocalConnection provides connection) { CodingSessionScreen("laptop/p2", {}) }
        }
        composeRule.waitUntil { historyRequested.isCompleted }
        val option = composeRule.onNodeWithText("Plain text link")
        composeRule.photograph("coding-session-asking-loading-light")
        val answer = composeRule.onNode(hasSetTextAction())
        answer.performTextInput("Use the simpler link")
        val before = option.assertIsDisplayed().fetchSemanticsNode().boundsInRoot
        releaseHistory.complete(Unit)
        composeRule.onNodeWithText("Add it to the header too.").assertIsDisplayed()
        assertEquals(before, option.assertIsDisplayed().fetchSemanticsNode().boundsInRoot)
        answer.assertTextContains("Use the simpler link")
    }

    @Test fun `session asking light`() { draw(Look.Light) { CodingSessionScreen("laptop/p2", {}) }; composeRule.photograph("coding-session-asking-light") }

    @Test fun `session asking dark`() { draw(Look.Dark) { CodingSessionScreen("laptop/p2", {}) }; composeRule.photograph("coding-session-asking-dark") }

    @Test fun `session asking at the largest text`() { draw(Look.Light, 2f) { CodingSessionScreen("laptop/p2", {}) }; composeRule.photograph("coding-session-asking-largest-text-light") }

    @Test fun `composer dictating light`() {
        val dictation = Dictation(RuntimeEnvironment.getApplication()).apply { showHearingForPreview("open the file parser dot go and rename the function read config") }
        draw(Look.Light) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) {
                CodingComposer("Fix the failing test in", {}, emptyList(), {}, {}, isSending = false, isDisabled = false, onSend = {}, dictation = dictation)
            }
        }
        composeRule.photograph("coding-composer-dictating-light")
    }

    @Test fun `composer dictating dark`() {
        val dictation = Dictation(RuntimeEnvironment.getApplication()).apply { showHearingForPreview("open the file parser dot go and rename the function read config") }
        draw(Look.Dark) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) {
                CodingComposer("Fix the failing test in", {}, emptyList(), {}, {}, isSending = false, isDisabled = false, onSend = {}, dictation = dictation)
            }
        }
        composeRule.photograph("coding-composer-dictating-dark")
    }

    @Test fun `a working session shows send only for a draft or a file`() {
        val draft = androidx.compose.runtime.mutableStateOf(" ")
        val files = androidx.compose.runtime.mutableStateOf(emptyList<PendingFile>())
        draw(Look.Light) {
            CodingComposer(draft.value, {}, files.value, {}, {}, isSending = false, isDisabled = false, onSend = {}, isWorking = true)
        }
        val send = composeRule.onNodeWithContentDescription("Send")
        composeRule.onNodeWithContentDescription("Stop this turn").assertExists()
        send.assertDoesNotExist()
        composeRule.runOnIdle { draft.value = "Continue" }
        send.assertExists()
        composeRule.runOnIdle {
            draft.value = ""
            files.value = listOf(PendingFile(1, "draft.txt", "text/plain", byteArrayOf(1)))
        }
        send.assertExists()
        composeRule.runOnIdle { files.value = emptyList() }
        send.assertDoesNotExist()
    }

    @Test fun `session working light`() { draw(Look.Light) { CodingSessionScreen("laptop/p1", {}) }; composeRule.photograph("coding-session-working-light") }

    @Test fun `session working dark`() { draw(Look.Dark) { CodingSessionScreen("laptop/p1", {}) }; composeRule.photograph("coding-session-working-dark") }

    @Test fun `screen keys light`() { draw(Look.Light) { CodingSessionScreen("laptop/p1", {}, CodingPart.Screen) }; composeRule.photograph("coding-screen-keys-light") }

    @Test fun `screen keys dark`() { draw(Look.Dark) { CodingSessionScreen("laptop/p1", {}, CodingPart.Screen) }; composeRule.photograph("coding-screen-keys-dark") }

    @Test fun `screen keys at the largest text`() { draw(Look.Light, 2f) { CodingSessionScreen("laptop/p1", {}, CodingPart.Screen) }; composeRule.photograph("coding-screen-keys-largest-text-light") }

    @Test fun `session idle light`() { draw(Look.Light) { CodingSessionScreen("desk/p4", {}) }; composeRule.photograph("coding-session-idle-light") }

    @Test fun `what a session suggests goes into the box`() {
        draw(Look.Dark) { CodingSessionScreen("desk/p4", {}) }
        composeRule.onNodeWithText("Open a pull request for the new notes page").performClick()
        composeRule.waitForIdle()
        composeRule.onNode(hasSetTextAction()).assertTextContains("Open a pull request for the new notes page")
        composeRule.photograph("coding-session-suggestion-taken-dark")
    }

    @Test fun `session actions menu`() {
        draw(Look.Light) { CodingSessionScreen("laptop/p1", {}) }
        composeRule.onNodeWithContentDescription("Actions").performClick()
        composeRule.waitForIdle()
        composeRule.photographScreen("coding-session-actions-light")
    }

    @Test fun `session no longer open`() { draw(Look.Light) { CodingSessionScreen("laptop/gone", {}) }; composeRule.photograph("coding-session-gone-light") }

    @Test fun `files light`() {
        draw(Look.Light) { CodingSessionScreen("laptop/p1", {}) }
        composeRule.onNodeWithContentDescription("Choose what to show").performClick()
        composeRule.onNodeWithText("Files").performClick()
        composeRule.waitForIdle()
        composeRule.onNodeWithText("footer-review.pdf").assertExists()
        composeRule.onNodeWithText("Created", substring = true).assertExists()
        composeRule.onNodeWithText("Updated", substring = true).assertExists()
        composeRule.photograph("coding-files-light")
    }

    private val sampleSession by lazy {
        runBlocking {
            Connection(DemoServer.account, DemoServer.transport()).readHerdrSession("laptop", "p1", 50, false)
        }.herdrSession.copy(herdrSessionState = "idle")
    }

    private fun page(start: Int) = HerdrRead(
        herdrSession = sampleSession,
        turns = List(50) { index -> HerdrTurn("person", "Request ${start + index}", turnId = "turn-${start + index}") },
        isTruncated = true,
    )

    @Test fun `a shorter viewport still follows the next turn`() = checkFollow(isReadingBack = false, isWorking = false)
    @Test fun `a working row still follows the next turn`() = checkFollow(isReadingBack = false, isWorking = true)
    @Test fun `a shorter viewport leaves an earlier turn in place`() = checkFollow(isReadingBack = true, isWorking = false)
    @Test fun `a working row leaves an earlier turn in place`() = checkFollow(isReadingBack = true, isWorking = true)

    private fun checkFollow(isReadingBack: Boolean, isWorking: Boolean) {
        val history = CodingHistory()
        val initial = page(1)
        history.showLatest(initial)
        val session = mutableStateOf(initial.herdrSession)
        val height = mutableStateOf(480.dp)
        draw(Look.Light, fontScale = if (isWorking) 2f else 1f) {
            Box(Modifier.fillMaxSize()) {
                Box(Modifier.height(height.value)) {
                    CodingTranscript(session.value, history, true, { 0 }, {}, { _, _, _ -> })
                }
            }
        }
        val transcript = composeRule.onNodeWithTag("coding-transcript")
        if (isReadingBack) transcript.performScrollToIndex(1)
        val anchor = composeRule.onNodeWithText(if (isReadingBack) "Request 1" else "Request 50")
        val before = anchor.assertIsDisplayed().fetchSemanticsNode().boundsInRoot
        composeRule.runOnIdle {
            if (isWorking) session.value = session.value.copy(herdrSessionState = "working")
            else height.value = 200.dp
        }
        composeRule.waitForIdle()
        if (!isReadingBack) {
            if (isWorking) composeRule.onNodeWithText("Working").assertIsDisplayed()
            assertTrue(anchor.assertIsDisplayed().fetchSemanticsNode().boundsInRoot.bottom < before.bottom)
        }
        composeRule.runOnIdle { history.showLatest(page(2)) }
        if (isReadingBack) assertEquals(before, anchor.assertIsDisplayed().fetchSemanticsNode().boundsInRoot)
        else composeRule.onNodeWithText("Request 51").assertIsDisplayed()
    }

    @Test fun `returning to the end follows a page beyond the retained turns`() {
        val initial = page(1)
        val history = CodingHistory()
        history.showLatest(initial)
        draw(Look.Light) { CodingTranscript(initial.herdrSession, history, true, { 0 }, {}, { _, _, _ -> }) }
        val transcript = composeRule.onNodeWithTag("coding-transcript")
        transcript.performScrollToIndex(1)
        composeRule.runOnIdle { history.showLatest(page(2)) }
        composeRule.onNodeWithText("Request 1").assertIsDisplayed()
        transcript.performScrollToIndex(history.turns.size + 2)
        composeRule.onNodeWithText("Request 51").assertIsDisplayed()
        composeRule.runOnIdle { history.showLatest(page(101)) }
        composeRule.onNodeWithText("Request 150").assertIsDisplayed()
        composeRule.onNodeWithText("Show the latest").assertDoesNotExist()
    }

    @Test fun `a refresh holds the first visible turn until the reader opens a disconnected page`() {
        val sample = page(1)
        val history = CodingHistory()
        history.showLatest(sample)
        draw(Look.Light) {
            CodingTranscript(sample.herdrSession, history, true, { 0 }, {}, { _, _, _ -> })
        }
        val transcript = composeRule.onNodeWithTag("coding-transcript")
        transcript.performScrollToIndex(1)
        val first = composeRule.onNodeWithText("Request 1")
        val before = first.assertIsDisplayed().fetchSemanticsNode().boundsInRoot
        composeRule.runOnIdle { history.showLatest(page(2)) }
        assertEquals(before, first.assertIsDisplayed().fetchSemanticsNode().boundsInRoot)
        composeRule.runOnIdle { history.showLatest(page(101)) }
        assertEquals(before, first.assertIsDisplayed().fetchSemanticsNode().boundsInRoot)
        transcript.performScrollToIndex(history.turns.size + 1)
        composeRule.onNodeWithText("Show the latest").performClick()
        composeRule.onNodeWithText("Request 150").assertIsDisplayed()
    }

    @Test fun `earlier turns are reachable with tool calls hidden`() {
        draw(Look.Light) { CodingSessionScreen("laptop/p3", {}) }
        composeRule.onNodeWithContentDescription("Actions").performClick()
        composeRule.onNodeWithText("Show tool calls").performClick()
        composeRule.waitForIdle()
        composeRule.onNodeWithTag("coding-transcript").performScrollToIndex(0)
        composeRule.onNodeWithText("Show earlier turns").performClick()
        composeRule.waitForIdle()
        composeRule.onNodeWithTag("coding-transcript").performScrollToIndex(0)
        composeRule.onNodeWithText("Add a Contact link to the footer, after About.").assertExists()
        composeRule.onNodeWithText("Show earlier turns").assertDoesNotExist()
    }

    @Test fun `agents light`() {
        draw(Look.Light) { CodingSessionScreen("laptop/p1", {}) }
        composeRule.onNodeWithContentDescription("Choose what to show").performClick()
        composeRule.onNodeWithText("Agents").performClick()
        composeRule.waitForIdle()
        composeRule.waitForIdle()
        composeRule.photograph("coding-agents-light")
    }

    @Test fun `agents dark`() {
        draw(Look.Dark) { CodingSessionScreen("laptop/p1", {}) }
        composeRule.onNodeWithContentDescription("Choose what to show").performClick()
        composeRule.onNodeWithText("Agents").performClick()
        composeRule.waitForIdle()
        composeRule.waitForIdle()
        composeRule.photograph("coding-agents-dark")
    }

    @Test fun `screen light`() {
        draw(Look.Light) { CodingSessionScreen("laptop/p1", {}) }
        composeRule.onNodeWithContentDescription("Choose what to show").performClick()
        composeRule.onNodeWithText("Screen").performClick()
        composeRule.waitForIdle()
        composeRule.waitForIdle()
        composeRule.photograph("coding-screen-light")
    }

    @Test fun `hooks light`() { draw(Look.Light) { CodingHooksScreen({}) }; composeRule.photograph("coding-hooks-light") }

    @Test fun `hooks installed dark`() {
        draw(Look.Dark) { CodingHooksScreen({}) }
        composeRule.onAllNodesWithText("Install")[0].performClick()
        composeRule.waitForIdle()
        composeRule.waitForIdle()
        composeRule.photograph("coding-hooks-installed-dark")
    }

    @Test fun `preview light`() { draw(Look.Light) { CodingPreviewScreen({}) }; composeRule.photograph("coding-preview-light") }

    @Test fun `open light`() { draw(Look.Light) { CodingOpenScreen({}, { _, _ -> }) }; composeRule.photograph("coding-open-light") }

    @Test fun `open dark`() { draw(Look.Dark) { CodingOpenScreen({}, { _, _ -> }) }; composeRule.photograph("coding-open-dark") }
}

private class DemoDevicePassword(override val passwordCreatedAt: String?, override val passwordLastUsedAt: String?) : com.teanode.kit.passwords.DevicePassword

/** The row the Settings part draws its sync and mail password lists with. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [34], qualifiers = PHONE_QUALIFIERS)
class DevicePasswordRowScreenshotTest {
    @get:Rule
    val composeRule = createComposeRule()

    @Test fun `device password rows`() {
        val now = java.time.Instant.parse("2030-06-01T12:00:00Z").toEpochMilli()
        composeRule.setContent {
            DemoHost(appearance = Look.Light.appearance) {
                androidx.compose.foundation.layout.Column {
                    com.teanode.app.passwords.DevicePasswordRow("Phone", DemoDevicePassword("2030-06-01T11:30:00Z", null), nowEpochMS = now)
                    com.teanode.app.passwords.DevicePasswordRow("Old laptop", DemoDevicePassword("2029-01-01T00:00:00Z", "2030-01-01T00:00:00Z"), scopes = "Calendar and contacts", nowEpochMS = now)
                    com.teanode.app.passwords.DevicePasswordRow("Tablet", DemoDevicePassword("2030-05-20T08:00:00Z", "2030-05-31T08:00:00Z"), nowEpochMS = now)
                }
            }
        }
        composeRule.waitForIdle()
        composeRule.photograph("coding-device-password-rows-light")
    }
}
