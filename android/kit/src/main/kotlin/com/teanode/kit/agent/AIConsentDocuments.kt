package com.teanode.kit.agent

/** The GraphQL document of the AI services the server uses. Copied from the iPhone app's Documents (ios/TeaNodeKit), text unchanged. */
object AIConsentDocuments {
    val READ_AI_CONSENT = """
query { ReadAIConsent { isConsentNeeded providers { providerName isSelfHosted usedFor privacyUrl providerKeys } } }
""".trimEnd()
}
