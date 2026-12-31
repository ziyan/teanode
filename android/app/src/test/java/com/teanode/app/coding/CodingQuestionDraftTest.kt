package com.teanode.app.coding

import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.junit4.StateRestorationTester
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import com.teanode.app.demo.DemoHost
import com.teanode.app.feed.FeedCardHost
import com.teanode.app.feed.FeedDemoIDs
import com.teanode.kit.coding.CodingProjectQuestion
import com.teanode.kit.coding.CodingQuestion
import com.teanode.kit.coding.TeamQuestion
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class CodingQuestionDraftTest {
    @get:Rule val compose = createComposeRule()

    @Test fun projectDraftReturnsWithItsQuestion() {
        val current = mutableStateOf("gate")
        compose.setContent {
            DemoHost {
                val question = TeamQuestion(question = CodingProjectQuestion(id = current.value, questionText = current.value))
                key(question.id) { TeamQuestionCard(question, false, TeamActions { _, _, _ -> }) }
            }
        }
        compose.onNodeWithText("Reply").performClick()
        compose.onNode(hasSetTextAction()).performTextInput("Repair it")
        compose.runOnIdle { current.value = "fence" }
        compose.onNodeWithText("Repair it").assertDoesNotExist()
        compose.onNodeWithText("Reply").performClick()
        compose.onNode(hasSetTextAction()).performTextInput("Paint it")
        compose.runOnIdle { current.value = "gate" }
        compose.onNodeWithText("Repair it").assertExists()
    }

    @Test fun restoredReplyChecksTheQuestionId() {
        val restoration = StateRestorationTester(compose)
        var questionId = "gate"
        restoration.setContent {
            DemoHost {
                val question = TeamQuestion(question = CodingProjectQuestion(id = questionId, questionText = questionId))
                TeamQuestionCard(question, false, TeamActions { _, _, _ -> })
            }
        }
        compose.onNodeWithText("Reply").performClick()
        compose.onNode(hasSetTextAction()).performTextInput("Repair it")
        restoration.emulateSavedInstanceStateRestore()
        compose.onNodeWithText("Repair it").assertExists()
        questionId = "fence"
        restoration.emulateSavedInstanceStateRestore()
        compose.onNodeWithText("fence").assertExists()
        compose.onNodeWithText("Repair it").assertDoesNotExist()
    }

    @Test fun feedDraftFollowsTheQuestionIntoCoding() {
        val inFeed = mutableStateOf(true)
        compose.setContent {
            DemoHost {
                if (inFeed.value) {
                    FeedCardHost(FeedDemoIDs.PROJECT_STATUS)
                } else {
                    val question = TeamQuestion(question = CodingProjectQuestion(id = "garden-question", questionText = "Gate"))
                    TeamQuestionCard(question, false, TeamActions { _, _, _ -> })
                }
            }
        }
        compose.onNodeWithText("Another answer").performScrollTo().performClick()
        compose.onNode(hasSetTextAction()).performTextInput("Repair it")
        compose.runOnIdle { inFeed.value = false }
        compose.onNodeWithText("Repair it").assertExists()
    }

    @Test fun failedAndPostponedRepliesAreKept() = runTest {
        val draft = CodingReplyDraft()
        draft.text = "Repair it"
        draft.chosen = setOf(1)
        val failure = runCatching {
            draft.send {
                assertTrue(draft.isBusy)
                error("Offline")
            }
        }
        assertTrue(failure.exceptionOrNull() is IllegalStateException)
        assertFalse(draft.isBusy)
        assertEquals("Repair it", draft.text)
        assertEquals(setOf(1), draft.chosen)
        draft.send(isPostponing = true) { "" }
        assertEquals("Repair it", draft.text)
        draft.send { "" }
        assertEquals("", draft.text)
        assertTrue(draft.chosen.isEmpty())
    }

    @Test fun sessionDraftAndDetailsBelongToTheFingerprint() {
        val current = mutableStateOf("gate")
        compose.setContent {
            DemoHost {
                val question = CodingQuestion("desktop", "pane", current.value, "codex", "Garden", current.value, false,
                    listOf(CodingQuestion.Option(1, "Write", "", "freeText")))
                key(question.questionFingerprint) { CodingAnswerCard(question) { _, _ -> } }
            }
        }
        compose.onNodeWithText("Details").performClick()
        compose.onNode(hasSetTextAction()).performTextInput("Repair it")
        compose.runOnIdle { current.value = "fence" }
        compose.onNodeWithText("Repair it").assertDoesNotExist()
        compose.onNodeWithText("Details").assertExists()
        compose.runOnIdle { current.value = "gate" }
        compose.onNodeWithText("Repair it").assertExists()
        compose.onNodeWithText("Hide details").assertExists()
    }
}
