package com.teanode.app.coding

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.assertExists
import androidx.compose.ui.test.assertDoesNotExist
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import com.teanode.app.demo.DemoHost
import com.teanode.app.session.LocalConnection
import com.teanode.kit.Account
import com.teanode.kit.Connection
import com.teanode.kit.HTTPRequest
import com.teanode.kit.HTTPResponse
import com.teanode.kit.HTTPTransport
import com.teanode.kit.ServerAddress
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class CodingProjectLoadingTest {
    @get:Rule val composeRule = createComposeRule()

    private class ProjectServer : HTTPTransport {
        val waitingRead = CompletableDeferred<Unit>()
        var shouldWait = false
        var projectReadCount = 0
        var markLookedCount = 0
        var wasKeptWorkRequested = false

        override suspend fun send(request: HTTPRequest): HTTPResponse {
            val document = request.body?.decodeToString().orEmpty()
            val answer = when {
                "GetCodingTeam" in document -> """{"data":{"GetCodingTeam":{"projects":[{"project":{"id":"garden","projectName":"Garden"}}]}}}"""
                "GetCodingProject" in document -> {
                    projectReadCount++
                    wasKeptWorkRequested = wasKeptWorkRequested || "\"isKeptWorkEnough\":true" in document
                    if (shouldWait) waitingRead.await()
                    """{"data":{"GetCodingProject":{"teamProject":{"project":{"id":"garden","projectName":"Garden"},"progressFraction":0.6},"sinceAt":"2030-05-01T10:00:00Z"}}}"""
                }
                "MarkCodingProjectLooked" in document -> { markLookedCount++; """{"data":{"MarkCodingProjectLooked":true}}""" }
                else -> """{"data":{}}"""
            }
            return HTTPResponse(200, answer.toByteArray())
        }
    }

    private fun connection(server: ProjectServer): Connection = Connection(
        Account(ServerAddress.parse("example.org"), "demo", "token", "", System.currentTimeMillis() + 3_600_000, "tester"), server,
    )

    @Test fun firstOpenShowsOnlyPlaceholderUntilProjectRead() {
        val server = ProjectServer().apply { shouldWait = true }
        val connection = connection(server)
        runBlocking { CodingTeamModel.of(connection).load() }
        composeRule.setContent { DemoHost { CompositionLocalProvider(LocalConnection provides connection) { CodingProjectScreen("garden", {}) } } }
        composeRule.onNodeWithText("Garden").assertExists()
        composeRule.onNodeWithTag("coding-project-placeholder").assertExists()
        composeRule.onNodeWithText("60%").assertDoesNotExist()
        server.waitingRead.complete(Unit)
    }

    @Test fun keptReadShowsWholePageBeforeNewAnswer() {
        val server = ProjectServer()
        val connection = connection(server)
        val model = CodingTeamModel.of(connection)
        runBlocking { model.load(); model.prefetchProjects(listOf("garden")); model.prefetchProjects(listOf("garden")) }
        assertEquals(1, server.projectReadCount)
        assertEquals(0, server.markLookedCount)
        assertTrue(server.wasKeptWorkRequested)
        server.shouldWait = true
        composeRule.setContent { DemoHost { CompositionLocalProvider(LocalConnection provides connection) { CodingProjectScreen("garden", {}) } } }
        composeRule.onNodeWithText("60%").assertExists()
        composeRule.onNodeWithTag("coding-project-placeholder").assertDoesNotExist()
        server.waitingRead.complete(Unit)
    }
}
