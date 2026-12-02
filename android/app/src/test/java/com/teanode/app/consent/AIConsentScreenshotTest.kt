package com.teanode.app.consent

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.height
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.unit.dp
import com.teanode.app.demo.DemoHost
import com.teanode.app.screenshots.Look
import com.teanode.app.screenshots.PHONE_QUALIFIERS
import com.teanode.app.screenshots.WithFontScale
import com.teanode.app.screenshots.photograph
import com.teanode.kit.agent.AIConsent
import com.teanode.kit.agent.AIConsentProvider
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * Photographs of the sheet that asks, once, whether the assistant may send the person's data to its AI service, and of
 * the settings rows that show the answer: light, dark and at the largest text.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [34], qualifiers = PHONE_QUALIFIERS)
class AIConsentScreenshotTest {
    @get:Rule
    val composeRule = createComposeRule()

    private val asked = AIConsent(
        isConsentGiven = false,
        providers = listOf(
            AIConsentProvider("OpenAI", usedFor = listOf("conversation", "background"), privacyUrl = "https://openai.com/policies/privacy-policy", isNew = true),
            AIConsentProvider("OpenAI", isSelfHosted = true, usedFor = listOf("embeddings"), isNew = true),
        ),
    )
    /** A server that uses more services than the sheet has room for, so that only their box scrolls. Invented. */
    private val many = AIConsent(
        isConsentGiven = false,
        providers = listOf("conversation", "background", "decisions", "embeddings", "transcription", "voice").mapIndexed { index, code ->
            AIConsentProvider("Service ${index + 1}", usedFor = listOf(code), privacyUrl = "https://service${index + 1}.example.com/privacy", isNew = true)
        },
    )
    private val agreed = AIConsent(isConsentGiven = true, consentedAt = "2026-10-10T09:00:00Z", providers = listOf(AIConsentProvider("OpenAI", usedFor = listOf("conversation")), AIConsentProvider("Anthropic", usedFor = listOf("conversation"))))

    private fun photograph(name: String, look: Look, fontScale: Float = 1f, content: @androidx.compose.runtime.Composable () -> Unit) {
        composeRule.setContent {
            DemoHost(appearance = look.appearance) {
                WithFontScale(fontScale) { Surface(color = MaterialTheme.colorScheme.background) { content() } }
            }
        }
        composeRule.waitForIdle()
        composeRule.photograph("consent-$name")
    }

    @Test fun `the sheet that asks light`() = photograph("sheet-light", Look.Light) { AIConsentSheetContent(asked, isSaving = false, onAllow = {}, onNotNow = {}) }

    @Test fun `the sheet that asks dark`() = photograph("sheet-dark", Look.Dark) { AIConsentSheetContent(asked, isSaving = false, onAllow = {}, onNotNow = {}) }

    @Test fun `the sheet that asks at the largest text`() = photograph("sheet-largest-text", Look.Light, fontScale = 2f) { AIConsentSheetContent(asked, isSaving = false, onAllow = {}, onNotNow = {}) }

    @Test fun `the sheet that asks about many services`() = photograph("sheet-many-light", Look.Light) {
        // As tall as a phone, so the services' box has to scroll.
        Box(Modifier.height(800.dp)) { AIConsentSheetContent(many, isSaving = false, onAllow = {}, onNotNow = {}) }
    }

    @Test fun `the settings rows after agreeing`() = photograph("settings-allowed-light", Look.Light) {
        Column { AIConsentSettingsRows(agreed, isSaving = false, onAllow = {}, onWithdraw = {}) }
    }

    @Test fun `the settings rows before agreeing dark`() = photograph("settings-not-allowed-dark", Look.Dark) {
        Column { AIConsentSettingsRows(asked, isSaving = false, onAllow = {}, onWithdraw = {}) }
    }
}
