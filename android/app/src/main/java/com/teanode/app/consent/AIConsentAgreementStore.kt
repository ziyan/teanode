package com.teanode.app.consent

import android.content.SharedPreferences
import com.teanode.kit.agent.AIConsentAgreement

/**
 * AIConsentAgreementStore keeps on this phone what the person agreed to, for each signed-in account, so they are asked
 * once for each sign-in and again when a service is added. Each entry is named after the account's key
 * (`aiConsent.<server>|<user name>`), which is what `AccountEraser` looks for in every preference file, so signing out of
 * the account or removing it forgets the agreement.
 */
class AIConsentAgreementStore(private val preferences: SharedPreferences) {
    fun read(accountKey: String): AIConsentAgreement? = AIConsentAgreement.decoded(preferences.getString(entryName(accountKey), null))

    fun write(accountKey: String, agreement: AIConsentAgreement) {
        preferences.edit().putString(entryName(accountKey), agreement.encoded()).apply()
    }

    /** For withdrawing. */
    fun forget(accountKey: String) {
        preferences.edit().remove(entryName(accountKey)).apply()
    }

    companion object {
        /** The preference file's name. */
        const val PREFERENCES_NAME = "teanode-ai-consent"

        private fun entryName(accountKey: String): String = "aiConsent.$accountKey"
    }
}
