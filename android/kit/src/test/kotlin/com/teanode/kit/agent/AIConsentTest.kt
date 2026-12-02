package com.teanode.kit.agent

import com.teanode.kit.Account
import com.teanode.kit.Connection
import com.teanode.kit.FakeServer
import com.teanode.kit.ServerAddress
import com.teanode.kit.TeaNodeJson
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class AIConsentTest {
    private fun connectionAnswering(body: String): Pair<Connection, FakeServer> {
        val fake = FakeServer { 200 to body }
        return Connection(Account(ServerAddress.parse("https://example.com"), "a-client", "tnt_a", "", System.currentTimeMillis() + 3_600_000, "robin"), fake) to fake
    }

    private fun queryOf(fake: FakeServer): String = ((TeaNodeJson.parseToJsonElement(fake.sent.last().body!!.decodeToString()) as JsonObject)["query"] as JsonPrimitive).content

    @Test
    fun readsWhichServicesTheServerUses() = runBlocking {
        val (connection, fake) = connectionAnswering("""{"data":{"ReadAIConsent":{"isConsentNeeded":true,"providers":[{"providerName":"OpenAI","isSelfHosted":false,"usedFor":["conversation","background"],"privacyUrl":"https://openai.com/policies/privacy-policy","providerKeys":["a1","a2"]},{"providerName":"OpenAI","isSelfHosted":true,"usedFor":["embeddings"],"privacyUrl":"","providerKeys":["b1"]}]}}}""")
        val consent = connection.aiConsent()
        assertTrue(consent.isConsentNeeded)
        assertEquals(listOf("conversation", "background"), consent.providers[0].usedFor)
        assertEquals("https://openai.com/policies/privacy-policy", consent.providers[0].privacyUrl)
        assertEquals(listOf(false, true), consent.providers.map { provider -> provider.isSelfHosted })
        assertEquals(setOf("a1", "a2", "b1"), consent.allProviderKeys)
        assertTrue(queryOf(fake).contains("ReadAIConsent"))
        assertTrue(queryOf(fake).contains("providerKeys"))
        assertFalse(queryOf(fake).contains("mutation"))
    }

    @Test
    fun aServiceAddedLaterIsNotCoveredByTheAgreement() {
        val consent = AIConsent(isConsentNeeded = true, providers = listOf(AIConsentProvider("First", providerKeys = listOf("a1")), AIConsentProvider("Second", providerKeys = listOf("b1", "b2"))))
        assertTrue(consent.hasUnagreedProvider(emptySet()))
        assertTrue(consent.hasUnagreedProvider(setOf("a1", "b1")), "every identity of a service has to be agreed to")
        assertFalse(consent.hasUnagreedProvider(setOf("a1", "b1", "b2", "c1")))
    }

    @Test
    fun theAgreementIsKeptAsTextAndReadBack() {
        val agreement = AIConsentAgreement(providerKeys = setOf("a1", "b1"), agreedAtMS = 1_900_000_000_000L)
        assertEquals(agreement, AIConsentAgreement.decoded(agreement.encoded()))
        assertNull(AIConsentAgreement.decoded(null))
        assertNull(AIConsentAgreement.decoded("not an agreement"))
    }
}
