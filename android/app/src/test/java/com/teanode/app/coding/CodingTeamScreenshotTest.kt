package com.teanode.app.coding

import androidx.compose.runtime.Composable
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.click
import androidx.compose.ui.test.performScrollToKey
import androidx.compose.ui.test.swipe
import androidx.compose.ui.test.swipeUp
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import com.teanode.app.demo.DemoHost
import com.teanode.app.screenshots.Look
import com.teanode.app.screenshots.PHONE_QUALIFIERS
import com.teanode.app.screenshots.WithFontScale
import com.teanode.app.screenshots.photograph
import com.teanode.app.screenshots.photographScreen
import com.teanode.kit.coding.CodingProjectActivity
import java.time.ZonedDateTime
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** Photographs of the screens of the team of coding sessions, in demo mode. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [34], qualifiers = PHONE_QUALIFIERS)
class CodingTeamScreenshotTest {
    @get:Rule
    val composeRule = createComposeRule()

    private fun draw(look: Look, fontScale: Float = 1f, content: @Composable () -> Unit) {
        composeRule.setContent { WithFontScale(fontScale) { DemoHost(appearance = look.appearance) { content() } } }
        composeRule.waitForIdle()
        composeRule.waitForIdle()
    }

    private fun scrollTo(text: String) {
        composeRule.onNode(hasScrollToNodeAction()).performScrollToNode(hasText(text))
        composeRule.waitForIdle()
    }

    private fun team(look: Look, name: String) {
        draw(look) { CodingSection() }
        composeRule.onNodeWithText("a@x.test").assertExists()
        composeRule.onNodeWithText("b@x.test").assertExists()
        composeRule.photograph("coding-team-top-$name")
        scrollTo("May the old seed import be removed?")
        composeRule.photograph("coding-team-questions-$name")
        scrollTo("Accounts")
        composeRule.photograph("coding-team-accounts-$name")
        scrollTo("Computers")
        composeRule.photograph("coding-team-computers-$name")
        scrollTo("Seedling")
        composeRule.onNodeWithText("Merged the planting calendar. #12", substring = true).assertExists()
        composeRule.photograph("coding-team-project-card-$name")
        scrollTo("Everything else")
        composeRule.photograph("coding-team-others-$name")
    }

    @Test fun `team light`() = team(Look.Light, "light")

    @Test fun `team dark`() = team(Look.Dark, "dark")

    @Test fun `question filter stays available when chosen project has no extra questions`() {
        draw(Look.Light) { CodingSection() }
        scrollTo("Waiting on you")
        composeRule.onNodeWithTag("coding-question-filter-garden").performClick()
        composeRule.onNodeWithTag("coding-question-filter-all").assertExists()
        composeRule.onNodeWithTag("coding-question-filter-all").performClick()
        scrollTo("May the old seed import be removed?")
        composeRule.onNodeWithText("May the old seed import be removed?").assertExists()
    }

    @Test
    @Config(sdk = [34], qualifiers = "w1000dp-h800dp-xxhdpi")
    fun `team wide light`() { draw(Look.Light) { CodingSection() }; composeRule.photograph("coding-team-wide-light") }

    @Test
    @Config(sdk = [34], qualifiers = "w1000dp-h800dp-xxhdpi")
    fun `seedling project card wide light`() {
        draw(Look.Light) { CodingSection() }
        scrollTo("Seedling")
        composeRule.photograph("coding-team-project-card-wide-light")
    }

    @Test
    @Config(sdk = [34], qualifiers = "w1000dp-h800dp-xxhdpi")
    fun `tablet projects each fill a row`() {
        draw(Look.Light) { CodingSection() }
        val gardenLeft = composeRule.onNodeWithText("Garden").getUnclippedBoundsInRoot().left.value
        scrollTo("Kitchen")
        val kitchenLeft = composeRule.onNodeWithText("Kitchen").getUnclippedBoundsInRoot().left.value
        assertEquals(gardenLeft, kitchenLeft, 0.5f)
        composeRule.photograph("coding-team-tablet-kitchen-light")
    }

    @Test fun `garden overview light`() { draw(Look.Light) { CodingProjectScreen("garden", {}) }; composeRule.photograph("coding-project-garden-light") }

    @Test fun `ask lead opens the project composer`() {
        draw(Look.Light) { CodingProjectScreen("garden", {}, shouldFocusLead = true) }
        composeRule.onNodeWithTag("coding-project-lead-composer").assertIsFocused()
        composeRule.photograph("coding-project-lead-composer-light")
    }

    @Test fun `garden overview dark`() { draw(Look.Dark) { CodingProjectScreen("garden", {}) }; composeRule.photograph("coding-project-garden-dark") }

    @Test fun `ask lead from project card`() {
        draw(Look.Light) { CodingSection() }
        composeRule.onAllNodesWithText("Ask the lead").onFirst().performClick()
        composeRule.photographScreen("coding-project-card-ask-lead-light")
    }

    @Test fun `project menu open`() {
        draw(Look.Light) { CodingProjectScreen("garden", {}) }
        composeRule.onNodeWithContentDescription("Coding actions").performClick()
        composeRule.onNodeWithText("See what was allowed").assertExists()
        composeRule.photographScreen("coding-project-menu-light")
    }

    @Test fun `team at the largest text`() {
        draw(Look.Light, 2f) { CodingSection() }
        composeRule.photograph("coding-team-top-largest-text-light")
        scrollTo("Accounts")
        val numberBounds = composeRule.onNodeWithText("74", useUnmergedTree = true).getUnclippedBoundsInRoot()
        assertTrue(numberBounds.right.value - numberBounds.left.value < 28f)
        composeRule.photograph("coding-team-accounts-largest-text-light")
        scrollTo("Computers")
        composeRule.photograph("coding-team-computers-largest-text-light")
        scrollTo("All computers")
        composeRule.photograph("coding-team-computers-link-largest-text-light")
    }

    private fun inbox(look: Look, name: String) {
        draw(look) { CodingInboxScreen("garden") {} }
        composeRule.onNodeWithText("Raised beds").assertExists()
        composeRule.onNodeWithText("Waiting").assertExists()
        composeRule.onAllNodesWithText("Told").assertCountEquals(2)
        composeRule.photograph("coding-inbox-$name")
    }

    private fun forecast(look: Look, name: String) {
        draw(look) { CodingForecastScreen("claude-garden") {} }
        composeRule.onNodeWithText("Used up around", substring = true).assertExists()
        composeRule.onNodeWithText("Dashed line shows the forecast").assertExists()
        composeRule.photograph("coding-forecast-$name")
    }

    private fun inboxRow(look: Look, name: String) {
        draw(look) { CodingProjectScreen("garden", {}) }
        scrollTo("Messages to the lead")
        composeRule.onNodeWithText("1 waiting").assertExists()
        composeRule.photograph("coding-inbox-row-$name")
    }

    @Test fun inboxLight() = inbox(Look.Light, "light")

    @Test fun inboxDark() = inbox(Look.Dark, "dark")

    @Test fun inboxRowLight() = inboxRow(Look.Light, "light")

    @Test fun inboxRowDark() = inboxRow(Look.Dark, "dark")

    @Test fun forecastLight() = forecast(Look.Light, "light")

    @Test fun forecastDark() = forecast(Look.Dark, "dark")

    private fun accountsPage(look: Look, name: String, fontScale: Float = 1f) {
        draw(look, fontScale) { CodingAccountsScreen({}) }
        composeRule.onNodeWithText("Codex Pro").assertExists()
        composeRule.onNodeWithText("a@x.test").assertExists()
        composeRule.onNodeWithText("b@x.test").assertExists()
        assertEquals(1, composeRule.onAllNodesWithText("Accounts").fetchSemanticsNodes().size)
        composeRule.photograph("coding-accounts-page-$name")
    }

    private fun computersPage(look: Look, name: String, fontScale: Float = 1f) {
        draw(look, fontScale) { CodingComputersScreen({}) }
        composeRule.onNodeWithText("laptop").assertExists()
        assertEquals(1, composeRule.onAllNodesWithText("Computers").fetchSemanticsNodes().size)
        composeRule.photograph("coding-computers-page-$name")
    }

    @Test fun `accounts page light`() = accountsPage(Look.Light, "light")

    @Test fun `accounts page dark`() = accountsPage(Look.Dark, "dark")

    @Test fun `accounts page at the largest text`() = accountsPage(Look.Light, "largest-text-light", 2f)

    @Test fun `computers page light`() = computersPage(Look.Light, "light")

    @Test fun `computers page dark`() = computersPage(Look.Dark, "dark")

    @Test fun `computers page at the largest text`() = computersPage(Look.Light, "largest-text-light", 2f)

    @Test fun `session progress at the largest text`() {
        draw(Look.Light, 2f) { CodingProjectScreen("seedling", {}) }
        scrollTo("Sessions")
        composeRule.onNodeWithContentDescription("Progress: 60%, Writing the tests").performScrollTo()
        composeRule.photograph("coding-project-progress-largest-text-light")
    }

    private fun projectActivity(look: Look, name: String, fontScale: Float = 1f) {
        draw(look, fontScale) { CodingProjectScreen("seedling", {}) }
        composeRule.onNode(hasScrollToNodeAction()).performScrollToKey("activity")
        composeRule.onNodeWithText("45 in 24 hours").assertExists()
        composeRule.photograph("coding-activity-$name")
        val plot = composeRule.onNodeWithTag("project-activity")
        plot.performTouchInput { click(percentOffset(17.5f / 24, 0.5f)) }
        composeRule.onNodeWithText("5 in this hour").assertExists()
        composeRule.onNodeWithText("Keep the pond filter running at night").assertExists()
        composeRule.photograph("coding-activity-selected-$name")
        plot.performTouchInput { click(percentOffset(17.5f / 24, 0.5f)) }
        composeRule.onNodeWithText("45 in 24 hours").assertExists()
    }

    @Test fun `older card identifies yesterday and keeps the last available reading`() {
        val end = ZonedDateTime.now().minusDays(1).withHour(12).withMinute(0)
        val activity = CodingProjectActivity(activityStartsAt = end.minusHours(1).toInstant().toString(), workingSessionCounts = listOf(4.0, null))
        draw(Look.Light) { CodingProjectActivityGraph(activity, postedAt = end.toInstant().toString()) }
        composeRule.onNodeWithText("24 hours until Yesterday,", substring = true).assertExists()
        composeRule.onNodeWithText("4 at the end").assertExists()
        composeRule.onNodeWithTag("project-activity").performTouchInput { click(center) }
        composeRule.onNodeWithText("Yesterday,", substring = true).assertExists()
    }

    @Test fun `project activity lets the page scroll after a horizontal drag`() {
        draw(Look.Light) { CodingProjectScreen("seedling", {}) }
        composeRule.onNode(hasScrollToNodeAction()).performScrollToKey("activity")
        val plot = composeRule.onNodeWithTag("project-activity")
        composeRule.onAllNodesWithContentDescription("in this hour", substring = true).assertCountEquals(24)
        composeRule.onAllNodesWithContentDescription("Today,", substring = true).onFirst().assertExists()
        plot.performTouchInput { swipe(percentOffset(0.4f, 0.5f), percentOffset(17.5f / 24, 0.5f)) }
        composeRule.onNodeWithText("5 in this hour").assertExists()
        val top = plot.getUnclippedBoundsInRoot().top
        plot.performTouchInput { swipeUp(durationMillis = 800) }
        assertTrue(plot.getUnclippedBoundsInRoot().top < top)
        composeRule.onNodeWithText("5 in this hour").assertExists()
    }

    @Test fun `project activity light`() = projectActivity(Look.Light, "light")
    @Test fun `project activity dark`() = projectActivity(Look.Dark, "dark")
    @Test fun `project activity at the largest text`() = projectActivity(Look.Light, "largest-text", 2f)

    private fun suggestions(look: Look, name: String) {
        draw(look) { CodingProjectScreen("seedling", {}) }
        composeRule.onNodeWithText("Ready to merge", substring = true).assertDoesNotExist()
        scrollTo("Dismiss")
        composeRule.onNodeWithText("Move work").assertExists()
        val usage = composeRule.onNodeWithText("96% used", substring = true)
        usage.assertDoesNotExist()
        composeRule.photograph("coding-suggestions-$name")
        composeRule.onNodeWithText("Why").performClick()
        usage.assertExists()
        composeRule.photograph("coding-why-$name")
        composeRule.onNodeWithText("Why").performClick()
        usage.assertDoesNotExist()
        composeRule.onNodeWithContentDescription("Coding actions").performClick()
        composeRule.waitForIdle()
        composeRule.photographScreen("coding-menu-$name")
        composeRule.onNodeWithText("Start the lead afresh").performClick()
        composeRule.waitForIdle()
        composeRule.photograph("coding-fresh-start-$name")
        composeRule.onNodeWithText("Start afresh").assertIsNotEnabled()
        composeRule.onNodeWithText("Handoff note").performTextInput("Check the planting calendar.")
        composeRule.onNodeWithText("Start afresh").assertIsEnabled()
    }

    @Test fun suggestionsLight() = suggestions(Look.Light, "light")

    @Test fun suggestionsDark() = suggestions(Look.Dark, "dark")

    private fun project(look: Look, name: String) {
        draw(look) { CodingProjectScreen("seedling", {}) }
        composeRule.onNodeWithText("Merged the planting calendar. #12", substring = true).assertExists()
        composeRule.photograph("coding-project-top-$name")
        composeRule.onNode(hasScrollToNodeAction()).performScrollToKey("work")
        composeRule.onNodeWithText("What is left").assertExists()
        composeRule.onNodeWithText("Ready to merge", substring = true).assertExists()
        composeRule.onNodeWithText("The totals match for raised and level beds.").assertExists()
        composeRule.onNodeWithText("ab12ab12a").assertExists()
        composeRule.photograph("coding-project-work-$name")
        scrollTo("Ask the lead")
        composeRule.photograph("coding-project-lead-$name")
        scrollTo("Sessions")
        composeRule.photograph("coding-project-sessions-$name")
    }

    private fun next(look: Look, name: String, fontScale: Float = 1f) {
        draw(look, fontScale) { CodingProjectScreen("seedling", {}) }
        scrollTo("Sessions")
        composeRule.onNodeWithText("Next: Show when each bed can be harvested, week by week.").performScrollTo()
        composeRule.photograph("coding-project-next-$name")
        composeRule.onNodeWithTag("coding-session-actions-laptop/p3").performClick()
        composeRule.onNodeWithText("What is next").performClick()
        composeRule.onNodeWithText("Start with the beans, then the squash.").assertExists()
        composeRule.onNodeWithText("Take it back").assertExists()
        composeRule.photograph("coding-next-$name")
    }

    @Test fun `next work light`() = next(Look.Light, "light")

    @Test fun `next work dark`() = next(Look.Dark, "dark")

    @Test fun `next work largest text`() = next(Look.Light, "largest-text-light", 2f)

    @Test fun `project light`() = project(Look.Light, "light")

    @Test
    @Config(sdk = [34], qualifiers = "w1000dp-h800dp-xxhdpi")
    fun `project wide light`() { draw(Look.Light) { CodingProjectScreen("seedling", {}) }; composeRule.photograph("coding-project-top-wide-light") }

    @Test fun `project dark`() = project(Look.Dark, "dark")

    @Test fun `answering says where the answer went`() {
        draw(Look.Light) { CodingProjectScreen("seedling", {}) }
        scrollTo("May the old seed import be removed?")
        composeRule.onNodeWithText("Yes, remove it").performScrollTo().performClick()
        composeRule.waitForIdle()
        composeRule.onNodeWithText("Typed into Garden lead").assertExists()
        composeRule.photograph("coding-project-answered-light")
    }

    @Test fun `assign light`() { draw(Look.Light) { CodingAssignScreen(false, "", {}) }; composeRule.photograph("coding-assign-light") }

    @Test fun `hand off dark`() {
        draw(Look.Dark) { CodingAssignScreen(true, "claude-garden", {}) }
        composeRule.photograph("coding-assign-handoff-dark")
        composeRule.onAllNodesWithText("Choose a session").onFirst().performClick()
        composeRule.waitForIdle()
        composeRule.photograph("coding-assign-sessions-dark")
    }

    private fun settings(look: Look, name: String) {
        draw(look) { CodingProjectSettingsScreen("seedling", {}) }
        composeRule.photograph("coding-settings-top-$name")
        composeRule.onNodeWithText("The first message and urgent messages go through immediately.").performScrollTo()
        composeRule.photograph("coding-settings-messages-$name")
        composeRule.onNodeWithText("Who may ask you").performScrollTo()
        composeRule.photograph("coding-settings-asking-$name")
        composeRule.onNodeWithText("Delete").performScrollTo()
        composeRule.photograph("coding-settings-end-$name")
    }

    @Test fun `settings light`() = settings(Look.Light, "light")

    @Test fun `settings dark`() = settings(Look.Dark, "dark")

    @Test fun `open for a project light`() { draw(Look.Light) { CodingOpenScreen({}, { _, _ -> }, "seedling") }; composeRule.photograph("coding-project-open-light") }

    @Test fun `retiring asks first`() {
        draw(Look.Light) { CodingProjectScreen("seedling", {}) }
        scrollTo("Sessions")
        composeRule.onNodeWithTag("coding-session-actions-laptop/p2").performScrollTo().performClick()
        composeRule.onNodeWithText("Retire").performClick()
        composeRule.waitForIdle()
        composeRule.photographScreen("coding-project-retire-light")
    }

    @Test fun `new project`() { draw(Look.Light) { CodingProjectSettingsScreen("", {}) }; composeRule.photograph("coding-settings-new-light") }

    @Test fun `deleting asks first`() {
        draw(Look.Light) { CodingProjectSettingsScreen("seedling", {}) }
        composeRule.onNodeWithText("Delete").performScrollTo().performClick()
        composeRule.onNodeWithText("Delete Seedling?").assertExists()
    }

    @Test fun `order light`() { draw(Look.Light) { CodingProjectsScreen({}) }; composeRule.photograph("coding-projects-order-light") }

    @Test fun `one by one light`() { draw(Look.Light) { CodingOneByOneScreen({}) }; composeRule.photograph("coding-one-by-one-light") }

    @Test fun `prompts light`() { draw(Look.Light) { CodingPromptsScreen("seedling", {}) }; composeRule.photograph("coding-prompts-light") }
}
