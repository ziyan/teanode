package com.teanode.kit.agent

import com.teanode.kit.Connection
import com.teanode.kit.TeaNodeJson
import kotlinx.serialization.Serializable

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
    /** The identities of this service that the person agrees to, so that a service added later, or the same one at a new address, is asked about again. */
    val providerKeys: List<String> = emptyList(),
) {
    /** Whether every identity of the service is among the ones agreed to. */
    fun isAgreed(agreedKeys: Set<String>): Boolean = agreedKeys.containsAll(providerKeys)
}

/**
 * Which AI services this server's assistant sends the person's data to. Whether the person agreed is not on the server:
 * each phone keeps that itself, in [AIConsentAgreement].
 */
@Serializable
data class AIConsent(
    /** Whether the person may have to be asked: the server uses at least one AI service, the person may use the assistant and theirs is on. It says nothing about whether they agreed. */
    val isConsentNeeded: Boolean,
    /** The services, each named once; empty when the operator set none up. */
    val providers: List<AIConsentProvider> = emptyList(),
) {
    /** Every identity of every service, which is what Continue agrees to. */
    val allProviderKeys: Set<String> get() = providers.flatMap { provider -> provider.providerKeys }.toSet()

    /** Whether some service is not covered by the agreement kept on this phone. */
    fun hasUnagreedProvider(agreedKeys: Set<String>): Boolean = providers.any { provider -> !provider.isAgreed(agreedKeys) }
}

/** What the person agreed to on this phone: the identities of the services and when they tapped Continue, in milliseconds since 1970. */
@Serializable
data class AIConsentAgreement(
    val providerKeys: Set<String>,
    val agreedAtMS: Long,
) {
    /** The agreement as the text the phone keeps. */
    fun encoded(): String = TeaNodeJson.encodeToString(serializer(), this)

    companion object {
        /** The agreement kept as [text]; null for nothing kept or text that is not one. */
        fun decoded(text: String?): AIConsentAgreement? =
            if (text == null) null else runCatching { TeaNodeJson.decodeFromString(serializer(), text) }.getOrNull()
    }
}

@Serializable private class ReadAIConsentAnswer(val ReadAIConsent: AIConsent)

/** Whether the person may have to be asked, and which AI services the server uses. */
suspend fun Connection.aiConsent(): AIConsent = execute<ReadAIConsentAnswer>(AIConsentDocuments.READ_AI_CONSENT).ReadAIConsent
