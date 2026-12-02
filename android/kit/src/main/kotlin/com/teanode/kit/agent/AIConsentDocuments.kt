package com.teanode.kit.agent

/** The GraphQL documents of the person's agreement to the AI service. Copied from the iPhone app's Documents (ios/TeaNodeKit), text unchanged. */
object AIConsentDocuments {
    val AI_CONSENT_FIELDS = """
isConsentGiven isConsentNeeded consentedAt providers { providerName isSelfHosted usedFor privacyUrl isNew }
""".trimEnd()

    val READ_AI_CONSENT = """
query { ReadAIConsent { ${AI_CONSENT_FIELDS} } }
""".trimEnd()

    val GIVE_AI_CONSENT = """
mutation { GiveAIConsent { ${AI_CONSENT_FIELDS} } }
""".trimEnd()

    val WITHDRAW_AI_CONSENT = """
mutation { WithdrawAIConsent { ${AI_CONSENT_FIELDS} } }
""".trimEnd()
}
