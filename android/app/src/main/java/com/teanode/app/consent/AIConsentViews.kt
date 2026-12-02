package com.teanode.app.consent

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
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
 * What the person is asked to agree to, in plain words: which services and what each is used for, what is sent, and
 * that none of it is for advertising. With isProvidersScrolled the services are a box of their own, as tall as they are
 * while they fit and scrolling once they are more than the room left for them; the column holding it must be bounded.
 */
@Composable
fun ColumnScope.AIConsentWords(consent: AIConsent, isProvidersScrolled: Boolean = false) {
    Text(
        stringResource(if (consent.isConsentGiven) R.string.consent_added_service else R.string.consent_providers_intro),
        style = MaterialTheme.typography.bodyLarge,
    )
    val providerModifier = if (isProvidersScrolled) {
        Modifier.weight(1f, fill = false)
            .fillMaxWidth()
            .clip(MaterialTheme.shapes.medium)
            .background(MaterialTheme.colorScheme.surfaceContainerHighest)
            .verticalScroll(rememberScrollState())
            .padding(12.dp)
    } else {
        Modifier.fillMaxWidth()
    }
    AIConsentProviderList(consent, providerModifier)
    Text(stringResource(R.string.consent_what_is_sent), style = MaterialTheme.typography.bodyLarge)
    Text(stringResource(R.string.consent_no_ads), style = MaterialTheme.typography.bodyLarge)
}

/** The services, each with what it is used for and, where one is configured, a link to its privacy policy. */
@Composable
private fun AIConsentProviderList(consent: AIConsent, modifier: Modifier) {
    val uriHandler = androidx.compose.ui.platform.LocalUriHandler.current
    Column(modifier, verticalArrangement = Arrangement.spacedBy(12.dp)) {
        for (provider in consent.providers) {
            Column {
                Text(
                    aiConsentProviderName(provider) + if (provider.isNew && consent.isConsentGiven) " (" + stringResource(R.string.consent_new) + ")" else "",
                    style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.SemiBold,
                )
                Text(usedForText(provider), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (provider.privacyUrl.isNotEmpty()) {
                    // Shifted by the button's own padding so its words line up with the text above.
                    TextButton(onClick = { uriHandler.openUri(provider.privacyUrl) }, modifier = Modifier.offset(x = -ButtonDefaults.TextButtonContentPadding.calculateLeftPadding(LayoutDirection.Ltr))) { Text(stringResource(R.string.consent_privacy_policy)) }
                }
            }
        }
    }
}

/**
 * The words of the sheet that asks once whether the assistant may send the person's data to its AI service, and its two
 * answers, Allow first. Drawn apart from the sheet so that it can be photographed. Only the services scroll, so the
 * words and the answers stay in view; at the largest text sizes the words alone are taller than the screen, and the
 * whole sheet scrolls instead.
 */
@Composable
fun AIConsentSheetContent(consent: AIConsent?, isSaving: Boolean, onAllow: () -> Unit, onNotNow: () -> Unit, modifier: Modifier = Modifier) {
    val isLargeText = LocalDensity.current.fontScale >= LARGE_TEXT_SCALE
    val scrolling = if (isLargeText) Modifier.verticalScroll(rememberScrollState()) else Modifier
    Column(
        modifier.fillMaxWidth().then(scrolling).padding(horizontal = 24.dp).padding(bottom = 24.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Icon(Icons.Outlined.AutoAwesome, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(32.dp))
        Text(stringResource(R.string.consent_title), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
        if (consent != null) AIConsentWords(consent, isProvidersScrolled = !isLargeText) else CircularProgressIndicator()
        Button(onClick = onAllow, enabled = consent != null && !isSaving, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.consent_allow)) }
        OutlinedButton(onClick = onNotNow, enabled = !isSaving, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.consent_not_now)) }
    }
}

/** The text scale from which the whole sheet scrolls rather than only its services. */
private const val LARGE_TEXT_SCALE = 1.5f

/**
 * AIConsentHost is the sheet over the whole app, up while the person is being asked: before the assistant is first
 * used, and whenever a turn was refused for want of the agreement.
 */
@OptIn(ExperimentalMaterial3Api::class)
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
    ModalBottomSheet(onDismissRequest = { model.decline() }, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
        AIConsentSheetContent(
            consent = consent,
            isSaving = isSaving,
            onAllow = {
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
            onNotNow = { model.decline() },
        )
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
