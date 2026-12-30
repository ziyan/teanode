package com.teanode.app.feed

import androidx.compose.ui.test.click
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import com.teanode.app.demo.DemoHost
import com.teanode.app.screenshots.Look
import com.teanode.app.screenshots.PHONE_QUALIFIERS
import com.teanode.app.screenshots.WithFontScale
import com.teanode.app.screenshots.photograph
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** Photographs of the cards that carry a resolution, a chart, a camera still or a folded answer, light, dark and at the largest text. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [34], qualifiers = PHONE_QUALIFIERS)
class FeedCardsScreenshotTest {
    @get:Rule
    val composeRule = createComposeRule()

    private fun drawCard(feedItemId: String, look: Look, fontScale: Float = 1f) {
        composeRule.setContent { DemoHost(appearance = look.appearance) { WithFontScale(fontScale) { FeedCardHost(feedItemId) } } }
        composeRule.waitForIdle()
    }

    private fun projectActivity(look: Look, name: String, fontScale: Float = 1f) {
        drawCard(FeedDemoIDs.PROJECT_STATUS, look, fontScale)
        val plot = composeRule.onNodeWithTag("project-activity")
        composeRule.onNodeWithText("Keep the old gate, or order a new one?").performScrollTo()
        composeRule.onNodeWithText("24 hours until ", substring = true).assertExists()
        composeRule.onNodeWithText("6 at the end").assertExists()
        composeRule.photograph("feed-project-activity-$name")
        plot.performTouchInput { click(percentOffset(17.5f / 24, 0.5f)) }
        composeRule.onNodeWithText("5 in this hour").assertExists()
        composeRule.onNodeWithText("Keep the pond filter running at night").assertDoesNotExist()
        composeRule.photograph("feed-project-activity-selected-$name")
    }

    @Test fun `a long swipe on the graph dismisses the project card`() {
        drawCard(FeedDemoIDs.PROJECT_STATUS, Look.Light)
        val plot = composeRule.onNodeWithTag("project-activity")
        plot.performScrollTo().performTouchInput { swipeLeft() }
        plot.assertDoesNotExist()
        composeRule.onNodeWithText("Keep the old gate, or order a new one?").assertDoesNotExist()
    }

    @Test fun `project activity light`() = projectActivity(Look.Light, "light")
    @Test fun `project activity dark`() = projectActivity(Look.Dark, "dark")
    @Test fun `project activity at the largest text`() = projectActivity(Look.Light, "largest-text", 2f)

    @Test fun `project status light`() {
        drawCard(FeedDemoIDs.PROJECT_STATUS, Look.Light)
        composeRule.onNodeWithText("the gate", substring = true).assertExists()
        composeRule.onNodeWithText("[the gate](", substring = true).assertDoesNotExist()
        composeRule.photograph("feed-project-status-light")
    }

    @Test fun `project status dark`() { drawCard(FeedDemoIDs.PROJECT_STATUS, Look.Dark); composeRule.photograph("feed-project-status-dark") }

    @Test
    @Config(sdk = [34], qualifiers = "w1000dp-h800dp-xxhdpi")
    fun `project status wide light`() { drawCard(FeedDemoIDs.PROJECT_STATUS, Look.Light); composeRule.photograph("feed-project-status-wide-light") }

    @Test fun `project status at the largest text`() { drawCard(FeedDemoIDs.PROJECT_STATUS, Look.Light, 2f); composeRule.photograph("feed-project-status-largest-text-light") }

    @Test fun `resolved card light`() { drawCard(FeedDemoIDs.RESOLVED, Look.Light); composeRule.photograph("feed-cards-resolved-light") }

    @Test fun `resolved card dark`() { drawCard(FeedDemoIDs.RESOLVED, Look.Dark); composeRule.photograph("feed-cards-resolved-dark") }

    @Test fun `resolved card at the largest text`() { drawCard(FeedDemoIDs.RESOLVED, Look.Light, 2f); composeRule.photograph("feed-cards-resolved-largest-text-light") }

    @Test fun `series chart light`() { drawCard(FeedDemoIDs.CHART_SERIES, Look.Light); composeRule.photograph("feed-cards-chart-series-light") }

    @Test fun `series chart dark`() { drawCard(FeedDemoIDs.CHART_SERIES, Look.Dark); composeRule.photograph("feed-cards-chart-series-dark") }

    @Test fun `series chart at the largest text`() { drawCard(FeedDemoIDs.CHART_SERIES, Look.Light, 2f); composeRule.photograph("feed-cards-chart-series-largest-text-light") }

    @Test fun `bars chart light`() { drawCard(FeedDemoIDs.CHART_BARS, Look.Light); composeRule.photograph("feed-cards-chart-bars-light") }

    @Test fun `bars chart dark`() { drawCard(FeedDemoIDs.CHART_BARS, Look.Dark); composeRule.photograph("feed-cards-chart-bars-dark") }

    @Test fun `bars chart at the largest text`() { drawCard(FeedDemoIDs.CHART_BARS, Look.Light, 2f); composeRule.photograph("feed-cards-chart-bars-largest-text-light") }

    @Test fun `camera still light`() { drawCard(FeedDemoIDs.CAMERA_STILL, Look.Light); composeRule.photograph("feed-cards-camera-still-light") }

    @Test fun `camera still dark`() { drawCard(FeedDemoIDs.CAMERA_STILL, Look.Dark); composeRule.photograph("feed-cards-camera-still-dark") }

    @Test fun `camera still at the largest text`() { drawCard(FeedDemoIDs.CAMERA_STILL, Look.Light, 2f); composeRule.photograph("feed-cards-camera-still-largest-text-light") }

    @Test fun `file card light`() { drawCard(FeedDemoIDs.FILE_PDF, Look.Light); composeRule.photograph("feed-cards-file-light") }

    @Test fun `file card dark`() { drawCard(FeedDemoIDs.FILE_PDF, Look.Dark); composeRule.photograph("feed-cards-file-dark") }

    @Test fun `folded answered card light`() { drawCard(FeedDemoIDs.ANSWERED_FOLDED, Look.Light); composeRule.photograph("feed-cards-answered-folded-light") }

    @Test fun `folded answered card dark`() { drawCard(FeedDemoIDs.ANSWERED_FOLDED, Look.Dark); composeRule.photograph("feed-cards-answered-folded-dark") }

    @Test fun `folded answered card at the largest text`() { drawCard(FeedDemoIDs.ANSWERED_FOLDED, Look.Light, 2f); composeRule.photograph("feed-cards-answered-folded-largest-text-light") }

    @Test fun `folded answered card opens`() {
        drawCard(FeedDemoIDs.ANSWERED_FOLDED, Look.Light)
        composeRule.onNodeWithContentDescription("Show the card").performClick()
        composeRule.waitForIdle()
        composeRule.photograph("feed-cards-answered-opened-light")
    }
}
