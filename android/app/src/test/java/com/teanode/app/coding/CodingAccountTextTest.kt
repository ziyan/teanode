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

    @Test fun recoveryUsesTheLimitingWindow() {
        val shortReset = "2030-01-01T12:00:00Z"
        val weekReset = "2030-01-03T12:00:00Z"
        val until = "2030-01-04T09:00:00Z"
        fun account(shortUsed: Double, weekUsed: Double) = TeamAccount(usageWindows = listOf(
            CodingUsageWindow(300, shortUsed, shortReset),
            CodingUsageWindow(10080, weekUsed, weekReset),
        ), isUsageLow = true)
        assertEquals(weekReset, codingAccountRecoveryAt(account(25.0, 91.0).copy(usedUpUntil = until)))
        assertEquals(shortReset, codingAccountRecoveryAt(account(94.0, 40.0)))
        assertEquals(weekReset, codingAccountRecoveryAt(account(90.1, 90.2)))
        val exhausted = account(100.0, 100.0).copy(isUsedUp = true)
        assertEquals(weekReset, codingAccountRecoveryAt(exhausted))
        assertEquals(until, codingAccountRecoveryAt(exhausted.copy(usedUpUntil = until)))
    }
}
