package com.teanode.kit.agent

import com.teanode.kit.Account
import com.teanode.kit.Connection
import com.teanode.kit.FakeServer
import com.teanode.kit.ServerAddress
import com.teanode.kit.TeaNodeError
import com.teanode.kit.TeaNodeJson
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import java.io.IOException

class AIConsentTest {
    private fun connectionAnswering(body: String): Pair<Connection, FakeServer> {
        val fake = FakeServer { 200 to body }
        return Connection(Account(ServerAddress.parse("https://example.com"), "a-client", "tnt_a", "", System.currentTimeMillis() + 3_600_000, "robin"), fake) to fake
    }

    private fun queryOf(fake: FakeServer): String = ((TeaNodeJson.parseToJsonElement(fake.sent.last().body!!.decodeToString()) as JsonObject)["query"] as JsonPrimitive).content

    @Test
    fun readsWhichServicesAndThatThePersonHasNotAgreed() = runBlocking {
        val (connection, fake) = connectionAnswering("""{"data":{"ReadAIConsent":{"isConsentGiven":false,"isConsentNeeded":true,"consentedAt":null,"providers":[{"providerName":"OpenAI","isSelfHosted":false,"usedFor":["conversation","background"],"privacyUrl":"https://openai.com/policies/privacy-policy","isNew":true},{"providerName":"OpenAI","isSelfHosted":true,"usedFor":["embeddings"],"privacyUrl":"","isNew":true}]}}}""")
        val consent = connection.aiConsent()
        assertFalse(consent.isConsentGiven)
        assertTrue(consent.isConsentNeeded)
        assertEquals(listOf("conversation", "background"), consent.providers[0].usedFor)
        assertEquals("https://openai.com/policies/privacy-policy", consent.providers[0].privacyUrl)
        assertNull(consent.consentedInstant)
        assertEquals(listOf(false, true), consent.providers.map { provider -> provider.isSelfHosted })
        assertTrue(queryOf(fake).contains("ReadAIConsent"))
        assertFalse(queryOf(fake).contains("mutation"))
    }

    @Test
    fun givingSendsTheMutationAndReadsWhenTheyAgreed() = runBlocking {
        val (connection, fake) = connectionAnswering("""{"data":{"GiveAIConsent":{"isConsentGiven":true,"isConsentNeeded":false,"consentedAt":"2030-01-02T03:04:05.123456789Z","providers":[]}}}""")
        val consent = connection.giveAIConsent()
        assertTrue(consent.isConsentGiven)
        assertFalse(consent.isConsentNeeded)
        assertNotNull(consent.consentedInstant)
        assertTrue(queryOf(fake).trimStart().startsWith("mutation"))
        assertTrue(queryOf(fake).contains("GiveAIConsent"))
    }

    @Test
    fun withdrawingSendsItsOwnMutation() = runBlocking {
        val (connection, fake) = connectionAnswering("""{"data":{"WithdrawAIConsent":{"isConsentGiven":false,"isConsentNeeded":false,"consentedAt":null,"providers":[]}}}""")
        assertFalse(connection.withdrawAIConsent().isConsentGiven)
        assertTrue(queryOf(fake).contains("WithdrawAIConsent"))
    }

    @Test
    fun onlyTheMissingAgreementIsToldApartFromOtherRefusals() {
        assertTrue(TeaNodeError.Refused("ai_consent_required: allow the assistant to send your data to its AI provider first, in Settings").isAIConsentRefusal)
        assertFalse(TeaNodeError.Refused("agent: unavailable").isAIConsentRefusal)
        assertFalse(TeaNodeError.SignedOut.isAIConsentRefusal)
        assertFalse(IOException("no connection").isAIConsentRefusal)
    }
}
