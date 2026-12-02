package com.teanode.kit.agent

import com.teanode.kit.Connection
import com.teanode.kit.TeaNodeError
import com.teanode.kit.photos.ServerTime
import kotlinx.serialization.Serializable
import java.time.Instant

/** One AI service the server's assistant sends to. */
@Serializable
data class AIConsentProvider(
    /** The service's own name, such as OpenAI. */
    val providerName: String,
    /** Whether the service is a model at an address of the operator's own, which the screen words as such rather than by a company's name. */
    val isSelfHosted: Boolean = false,
    /** What this server uses it for, as codes: conversation, background, decisions, embeddings, transcription, voice. */
    val usedFor: List<String> = emptyList(),
    /** The privacy policy the operator configured on the service; empty for none. */
    val privacyUrl: String = "",
    /** Whether the person has not agreed to it: it was added after they did, or they have not agreed at all. */
    val isNew: Boolean = false,
)

/**
 * Whether the person agreed that their assistant may send what it works with to the AI services this server uses. The
 * server keeps it on the account, so the dashboard and the apps ask once between them, and the server refuses every turn
 * until it is given.
 */
@Serializable
data class AIConsent(
    val isConsentGiven: Boolean,
    /** Whether the person has to be asked: the server uses an AI service they have not agreed to. False while it uses none, and then nobody is asked. */
    val isConsentNeeded: Boolean = !isConsentGiven,
    /** When they agreed, as the server writes it; null until they do. */
    val consentedAt: String? = null,
    /** The services, each named once; empty when the operator set none up. */
    val providers: List<AIConsentProvider> = emptyList(),
) {
    /** When they agreed; null when they have not. */
    val consentedInstant: Instant? get() = ServerTime.instant(consentedAt)
}

/** What a refused turn's message begins with: the server says it before any model is asked, because the person has not agreed. */
const val AI_CONSENT_REQUIRED_TOKEN = "ai_consent_required"

/**
 * Whether the server refused because the person has not agreed to the AI service yet, which is answered by asking them
 * rather than by an error on the screen.
 */
val Throwable.isAIConsentRefusal: Boolean get() = (this as? TeaNodeError.Refused)?.reason?.contains(AI_CONSENT_REQUIRED_TOKEN) == true

@Serializable private class ReadAIConsentAnswer(val ReadAIConsent: AIConsent)

@Serializable private class GiveAIConsentAnswer(val GiveAIConsent: AIConsent)

@Serializable private class WithdrawAIConsentAnswer(val WithdrawAIConsent: AIConsent)

/** Whether the person agreed, when, and which AI services the server uses. */
suspend fun Connection.aiConsent(): AIConsent = execute<ReadAIConsentAnswer>(AIConsentDocuments.READ_AI_CONSENT).ReadAIConsent

/** Records that the person agrees. Their own word: the server refuses it to anything but a tap on a screen. */
suspend fun Connection.giveAIConsent(): AIConsent = execute<GiveAIConsentAnswer>(AIConsentDocuments.GIVE_AI_CONSENT).GiveAIConsent

/** Takes the agreement back, which turns their agent off. */
suspend fun Connection.withdrawAIConsent(): AIConsent = execute<WithdrawAIConsentAnswer>(AIConsentDocuments.WITHDRAW_AI_CONSENT).WithdrawAIConsent
