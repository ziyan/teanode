package com.teanode.app.coding

import com.teanode.kit.coding.TeamAccount
import com.teanode.kit.coding.CodingUsageWindow
import org.junit.Assert.assertEquals
import org.junit.Test

class CodingAccountTextTest {
    @Test fun usesFirstDistinctAccountFieldForTheSameTool() {
        val first = TeamAccount(accountKey = "first", codingAgentKind = "claude", planName = "Max", organizationName = "A", accountEmail = "a@x.test")
        val second = TeamAccount(accountKey = "second", codingAgentKind = "claude", planName = "Pro", organizationName = "A", accountEmail = "b@x.test")
        assertEquals("Max", codingAccountText(first, listOf(first, second)))

        val matchingPlan = second.copy(planName = "Max", organizationName = "B")
        assertEquals("A", codingAccountText(first, listOf(first, matchingPlan)))

        val matchingOrganization = matchingPlan.copy(organizationName = "A")
        assertEquals("a@x.test", codingAccountText(first, listOf(first, matchingOrganization)))
    }

    @Test fun recoveryWaitsForEveryExhaustedWindow() {
        val account = TeamAccount(usageWindows = listOf(
            CodingUsageWindow(300, 100.0, "2030-01-01T12:00:00Z"),
            CodingUsageWindow(10080, 100.0, "2030-01-03T12:00:00Z"),
        ), isUsedUp = true, usedUpUntil = "2030-01-03T12:00:00Z")
        assertEquals("2030-01-03T12:00:00Z", codingAccountRecoveryAt(account))
        assertEquals("2030-01-03T12:00:00Z", codingAccountRecoveryAt(account.copy(usedUpUntil = null)))
        assertEquals("2030-01-03T12:00:00Z", codingAccountRecoveryAt(account.copy(isUsedUp = false,
            usageWindows = listOf(CodingUsageWindow(300, 10.0, "2030-01-01T12:00:00Z"), account.usageWindows.last()))))
    }
}
