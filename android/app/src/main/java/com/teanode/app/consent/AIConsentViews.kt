package com.teanode.app.consent

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Cloud
import androidx.compose.material.icons.filled.PanTool
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.teanode.app.R
import com.teanode.app.session.LocalAppSession
import com.teanode.app.session.LocalConnectionOrNull
import com.teanode.app.settings.FooterText
import com.teanode.app.ui.components.ConfirmationDialog
import com.teanode.app.ui.components.LocalSnackbar
import com.teanode.app.ui.components.TeaNodeRow
import com.teanode.app.ui.components.TeaNodeSectionHeader
import com.teanode.kit.agent.AIConsent
import com.teanode.kit.agent.AIConsentProvider
import java.text.DateFormat
import java.util.Date
import kotlin.coroutines.cancellation.CancellationException
import kotlinx.coroutines.launch

/** A service as the screen names it: the company's name, or that it is a model the operator runs. */
@Composable
fun aiConsentProviderName(provider: AIConsentProvider): String = if (provider.isSelfHosted) stringResource(R.string.consent_self_hosted) else provider.providerName

/** The services as a list in a sentence. */
@Composable
fun aiConsentProvidersText(consent: AIConsent): String {
    val names = consent.providers.map { provider -> aiConsentProviderName(provider) }
    return names.joinToString(", ")
}

@Composable
private fun usedForText(provider: AIConsentProvider): String = provider.usedFor.map { code ->
    stringResource(
        when (code) {
            "conversation" -> R.string.consent_use_conversation
            "background" -> R.string.consent_use_background
            "decisions" -> R.string.consent_use_decisions
            "embeddings" -> R.string.consent_use_embeddings
            "transcription" -> R.string.consent_use_transcription
            else -> R.string.consent_use_voice
        },
    )
}.joinToString(", ")

/**
 * The screen that asks once whether the assistant may send the person's data to the AI services, in the form of a
 * welcome screen: a title in two lines, one row for each service, what is sent in small print, and Continue. It has no
 * other way out: the assistant is most of the app, and a person who does not agree leaves it, or withdraws later in
 * Settings, which turns the assistant off. Only the services scroll, so the title, the small print and Continue stay in
 * view; at the largest text sizes all of it scrolls. Drawn apart from its dialog so that it can be photographed.
 */
@Composable
fun AIConsentSheetContent(consent: AIConsent?, isSaving: Boolean, onContinue: () -> Unit, modifier: Modifier = Modifier) {
    val isLargeText = LocalDensity.current.fontScale >= LARGE_TEXT_SCALE
    Column(modifier.fillMaxSize().padding(horizontal = 32.dp).padding(top = 48.dp, bottom = 24.dp)) {
        val scrolling = if (isLargeText) Modifier.verticalScroll(rememberScrollState()) else Modifier
        Column(Modifier.weight(1f).fillMaxWidth().then(scrolling), verticalArrangement = Arrangement.spacedBy(28.dp)) {
            AIConsentTitle(isAskedAgain = consent?.isConsentGiven == true)
            if (consent != null) {
                val providerModifier = if (isLargeText) Modifier.fillMaxWidth() else Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState())
                AIConsentProviderList(consent, providerModifier)
                AIConsentSmallPrint()
            } else {
                CircularProgressIndicator()
            }
        }
        Button(onClick = onContinue, enabled = consent != null && !isSaving, modifier = Modifier.fillMaxWidth().padding(top = 16.dp).heightIn(min = 52.dp)) {
            Text(stringResource(R.string.consent_continue), style = MaterialTheme.typography.titleMedium)
        }
    }
}

/** The screen's title in two lines, the first in the app's color. */
@Composable
private fun AIConsentTitle(isAskedAgain: Boolean) {
    val style = MaterialTheme.typography.headlineMedium.copy(fontWeight = FontWeight.Bold)
    Column(Modifier.semantics(mergeDescendants = true) { heading() }) {
        Text(stringResource(if (isAskedAgain) R.string.consent_title_again_lead else R.string.consent_title_lead), style = style, color = MaterialTheme.colorScheme.primary)
        Text(stringResource(if (isAskedAgain) R.string.consent_title_again_rest else R.string.consent_title_rest), style = style)
    }
}

/** One row for each service: its symbol, its name, what it is used for and, where one is configured, its privacy policy. */
@Composable
private fun AIConsentProviderList(consent: AIConsent, modifier: Modifier) {
    val uriHandler = androidx.compose.ui.platform.LocalUriHandler.current
    Column(modifier, verticalArrangement = Arrangement.spacedBy(24.dp)) {
        for (provider in consent.providers) {
            Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                Icon(
                    if (provider.isSelfHosted) Icons.Outlined.Dns else Icons.Filled.Cloud, contentDescription = null,
                    tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(36.dp),
                )
                Column {
                    Text(
                        aiConsentProviderName(provider) + if (provider.isNew && consent.isConsentGiven) " (" + stringResource(R.string.consent_new) + ")" else "",
                        style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold,
                    )
                    Text(usedForText(provider), style = MaterialTheme.typography.bodyLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (provider.privacyUrl.isNotEmpty()) {
                        // Shifted by the button's own padding so its words line up with the text above.
                        TextButton(onClick = { uriHandler.openUri(provider.privacyUrl) }, modifier = Modifier.offset(x = -ButtonDefaults.TextButtonContentPadding.calculateLeftPadding(LayoutDirection.Ltr))) { Text(stringResource(R.string.consent_privacy_policy)) }
                    }
                }
            }
        }
    }
}

/** What is sent and what Continue means, in small print under a symbol for privacy. */
@Composable
private fun AIConsentSmallPrint() {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Icon(Icons.Filled.PanTool, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(24.dp))
        val style = MaterialTheme.typography.bodySmall
        val color = MaterialTheme.colorScheme.onSurfaceVariant
        Text(stringResource(R.string.consent_what_is_sent), style = style, color = color)
        Text(stringResource(R.string.consent_no_ads) + " " + stringResource(R.string.consent_continue_allows), style = style, color = color)
    }
}

/** The text scale from which all of the screen scrolls rather than only its services. */
private const val LARGE_TEXT_SCALE = 1.5f

/**
 * AIConsentHost is the screen over the whole app, up while the person is being asked: as soon as the app opens on an
 * account that has not agreed and whose assistant is on, and whenever a turn was refused for want of the agreement.
 * Back does not close it.
 */
@Composable
fun AIConsentHost() {
    val session = LocalAppSession.current
    val connection = LocalConnectionOrNull.current ?: return
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val model = session.aiConsent
    val isAsking by model.isAsking.collectAsState()
    val consent by model.consent.collectAsState()
    val isSaving by model.isSaving.collectAsState()
    // Asked as soon as the app opens on the account, since nearly every screen uses the assistant.
    LaunchedEffect(connection) { model.askIfNeeded(connection) }
    LaunchedEffect(isAsking) { if (isAsking && consent == null) model.refresh(connection) }
    if (!isAsking) return
    Dialog(
        onDismissRequest = {},
        properties = DialogProperties(usePlatformDefaultWidth = false, dismissOnBackPress = false, dismissOnClickOutside = false, decorFitsSystemWindows = false),
    ) {
        Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            AIConsentSheetContent(
                consent = consent,
                isSaving = isSaving,
                onContinue = {
                    scope.launch {
                        try {
                            model.allow(connection)
                        } catch (failure: CancellationException) {
                            throw failure
                        } catch (failure: Throwable) {
                            snackbar.showError(failure)
                        }
                    }
                },
                modifier = Modifier.systemBarsPadding(),
            )
        }
    }
}

/**
 * The rows at the top of the agent's settings: what was agreed and when, and the one action that undoes it. Withdrawing
 * turns the assistant off, which the confirmation says before it does.
 */
@Composable
fun AIConsentSettingsRows(consent: AIConsent, isSaving: Boolean, onAllow: () -> Unit, onWithdraw: () -> Unit) {
    // A server that uses no AI service has nothing to agree to or withdraw.
    if (consent.providers.isEmpty()) return
    val providers = aiConsentProvidersText(consent)
    val consentedAt = consent.consentedInstant
    TeaNodeSectionHeader(stringResource(R.string.consent_row_title))
    if (consent.isConsentGiven && !consent.isConsentNeeded) {
        TeaNodeRow(
            headline = if (consentedAt != null) stringResource(R.string.consent_allowed_on, DateFormat.getDateInstance(DateFormat.MEDIUM).format(Date.from(consentedAt))) else stringResource(R.string.consent_allowed),
            leadingIcon = Icons.Outlined.AutoAwesome,
        )
        TeaNodeRow(headline = stringResource(R.string.consent_withdraw), onClick = if (isSaving) null else onWithdraw)
        FooterText(stringResource(R.string.consent_sends_to, providers))
    } else {
        TeaNodeRow(headline = stringResource(R.string.consent_not_allowed), leadingIcon = Icons.Outlined.AutoAwesome)
        TeaNodeRow(headline = stringResource(R.string.consent_allow), onClick = if (isSaving) null else onAllow)
        if (consent.isConsentGiven) {
            TeaNodeRow(headline = stringResource(R.string.consent_withdraw), onClick = if (isSaving) null else onWithdraw)
            FooterText(stringResource(R.string.consent_ask_again, providers))
        } else {
            FooterText(stringResource(R.string.consent_not_sent_to, providers))
        }
    }
}

/**
 * [AIConsentSettingsRows] of the person's agreement as the server has it, with the confirmation before it is withdrawn.
 *
 * @param onWithdrawn what to do after withdrawing, which turns the agent off: read the agent again.
 */
@Composable
fun AIConsentSettingsSection(onWithdrawn: () -> Unit) {
    val session = LocalAppSession.current
    val connection = LocalConnectionOrNull.current ?: return
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val model = session.aiConsent
    val consent by model.consent.collectAsState()
    val isSaving by model.isSaving.collectAsState()
    var isConfirmingWithdraw by remember { mutableStateOf(false) }
    val withdrawnText = stringResource(R.string.consent_withdrawn)
    LaunchedEffect(connection) { model.refresh(connection) }
    val read = consent ?: return
    AIConsentSettingsRows(read, isSaving, onAllow = { model.ask() }, onWithdraw = { isConfirmingWithdraw = true })
    if (isConfirmingWithdraw) {
        ConfirmationDialog(
            title = stringResource(R.string.consent_withdraw_title), confirmLabel = stringResource(R.string.consent_withdraw), isDestructive = true,
            text = stringResource(R.string.consent_withdraw_body),
            onConfirm = {
                isConfirmingWithdraw = false
                scope.launch {
                    try {
                        model.withdraw(connection)
                        snackbar.show(withdrawnText)
                        onWithdrawn()
                    } catch (failure: CancellationException) {
                        throw failure
                    } catch (failure: Throwable) {
                        snackbar.showError(failure)
                    }
                }
            },
            onDismiss = { isConfirmingWithdraw = false },
        )
    }
}
