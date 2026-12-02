package com.teanode.app.consent

import com.teanode.kit.Connection
import com.teanode.kit.agent.AIConsent
import com.teanode.kit.agent.aiConsent
import com.teanode.kit.agent.giveAIConsent
import com.teanode.kit.agent.withdrawAIConsent
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlin.coroutines.cancellation.CancellationException

/**
 * AIConsentModel is whether the person agreed that their assistant may send what it works with to the AI service this
 * server uses, and the asking. The server keeps the answer on the account, so the dashboard and the apps ask once
 * between them, and the server refuses every turn until it is given. It is the Android side of the iPhone app's
 * `AIConsentModel`.
 */
class AIConsentModel {
    private val read = MutableStateFlow<AIConsent?>(null)

    /** What the server said last; null until it has been read. */
    val consent: StateFlow<AIConsent?> = read.asStateFlow()

    private val asking = MutableStateFlow(false)

    /** Whether the sheet that asks is up. */
    val isAsking: StateFlow<Boolean> = asking.asStateFlow()

    private val saving = MutableStateFlow(false)

    /** Whether a change is being sent. */
    val isSaving: StateFlow<Boolean> = saving.asStateFlow()

    /** Reads the agreement. */
    suspend fun refresh(connection: Connection) {
        try {
            read.value = connection.aiConsent()
        } catch (failure: CancellationException) {
            throw failure
        } catch (_: Exception) {
            // Nothing to say about a question that failed: the next one may not.
        }
    }

    /** The app opened on the account: asks, unless they agreed already or have no assistant that is on. */
    suspend fun askIfNeeded(connection: Connection) {
        if (read.value == null) refresh(connection)
        val consent = read.value ?: return
        if (consent.isConsentNeeded) asking.value = true
    }

    /** A turn was refused for want of the agreement: asks, whatever was said before, because the person has just tried to use the assistant. */
    fun askAfterRefusal() {
        if (read.value?.isConsentNeeded != false) asking.value = true
    }

    /** Asks now, from the settings row that offers it. */
    fun ask() {
        asking.value = true
    }

    /** Records the agreement and closes the sheet. Throws what the server refused with, for the screen that asked to say. */
    suspend fun allow(connection: Connection) {
        saving.value = true
        try {
            read.value = connection.giveAIConsent()
            asking.value = false
        } finally {
            saving.value = false
        }
    }

    /** Takes the agreement back, which turns the agent off. Throws what the server refused with. */
    suspend fun withdraw(connection: Connection) {
        saving.value = true
        try {
            read.value = connection.withdrawAIConsent()
        } finally {
            saving.value = false
        }
    }

    /** What the account in use said is not true of the next one. */
    fun reset() {
        read.value = null
        asking.value = false
    }
}
