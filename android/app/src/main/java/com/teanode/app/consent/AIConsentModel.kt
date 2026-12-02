package com.teanode.app.consent

import com.teanode.kit.Connection
import com.teanode.kit.agent.AIConsent
import com.teanode.kit.agent.AIConsentAgreement
import com.teanode.kit.agent.AIConsentProvider
import com.teanode.kit.agent.aiConsent
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlin.coroutines.cancellation.CancellationException

/**
 * AIConsentModel is whether the person agreed that their assistant may send what it works with to the AI services this
 * server uses, and the asking. The server only says which services it uses; the agreement is kept on this phone for each
 * signed-in account, so the person is asked once for each sign-in, and again when a service is added. It is the Android
 * side of the iPhone app's `AIConsentModel`.
 */
class AIConsentModel(private val store: AIConsentAgreementStore) {
    private val read = MutableStateFlow<AIConsent?>(null)

    /** What the server said last; null until it has been read. */
    val consent: StateFlow<AIConsent?> = read.asStateFlow()

    private val kept = MutableStateFlow<AIConsentAgreement?>(null)

    /** What the person agreed to on this phone, for the account in use; null until they tap Continue. */
    val agreement: StateFlow<AIConsentAgreement?> = kept.asStateFlow()

    private val asking = MutableStateFlow(false)

    /** Whether the sheet that asks is up. */
    val isAsking: StateFlow<Boolean> = asking.asStateFlow()

    /** The identities of the services agreed to, none when nothing was. */
    val agreedKeys: Set<String> get() = kept.value?.providerKeys.orEmpty()

    /** Reads which services the server uses, and what this phone remembers. */
    suspend fun refresh(connection: Connection) {
        kept.value = store.read(connection.account.accountKey)
        try {
            read.value = connection.aiConsent()
        } catch (failure: CancellationException) {
            throw failure
        } catch (_: Exception) {
            // Nothing to say about a question that failed: the next one may not.
        }
    }

    /** The app opened on the account: asks, unless the server uses nothing they have to agree to, or they agreed to every service already. */
    suspend fun askIfNeeded(connection: Connection) {
        refresh(connection)
        val consent = read.value ?: return
        if (consent.isConsentNeeded && consent.hasUnagreedProvider(agreedKeys)) asking.value = true
    }

    /** Whether a service was added after the person agreed, so the sheet marks it as new. */
    fun isNew(provider: AIConsentProvider): Boolean = agreedKeys.isNotEmpty() && !provider.isAgreed(agreedKeys)

    /** Asks now, from the settings row that offers it. */
    fun ask() {
        asking.value = true
    }

    /** Remembers the agreement to every service the server uses, and closes the sheet. Nothing is sent to the server. */
    fun allow(connection: Connection) {
        val consent = read.value ?: return
        val stored = AIConsentAgreement(providerKeys = agreedKeys + consent.allProviderKeys, agreedAtMS = System.currentTimeMillis())
        store.write(connection.account.accountKey, stored)
        kept.value = stored
        asking.value = false
    }

    /** Forgets the agreement on this phone. The caller turns the agent off. */
    fun forgetAgreement(connection: Connection) {
        store.forget(connection.account.accountKey)
        kept.value = null
    }

    /** What the account in use said is not true of the next one. */
    fun reset() {
        read.value = null
        kept.value = null
        asking.value = false
    }
}
