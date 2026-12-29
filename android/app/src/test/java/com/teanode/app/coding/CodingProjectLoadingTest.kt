package com.teanode.app.coding

import androidx.compose.runtime.CompositionLocalProvider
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
import com.teanode.kit.TeaNodeJson
import com.teanode.kit.coding.codingProject
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertNull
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
        val sinceValues = mutableListOf<String?>()

        override suspend fun send(request: HTTPRequest): HTTPResponse {
            val document = request.body?.decodeToString().orEmpty()
            val variables = (TeaNodeJson.parseToJsonElement(document) as JsonObject)["variables"] as? JsonObject
            val answer = when {
                "GetCodingTeam" in document -> """{"data":{"GetCodingTeam":{"projects":[{"project":{"id":"garden","projectName":"Garden"}}]}}}"""
                "GetCodingProject" in document -> {
                    projectReadCount++
                    wasKeptWorkRequested = wasKeptWorkRequested || "\"isKeptWorkEnough\":true" in document
                    val sinceAt = (variables?.get("since") as? JsonPrimitive)?.content
                    sinceValues.add(sinceAt)
                    if (shouldWait) waitingRead.await()
                    val merged = if (sinceAt == null || sinceAt == "2030-05-01T10:00:00Z") """[{"teamWorkState":"merged","itemLabel":"#4"}]""" else "[]"
                    """{"data":{"GetCodingProject":{"teamProject":{"project":{"id":"garden","projectName":"Garden"},"progressFraction":0.6},"sinceAt":"2030-05-01T10:00:00Z","workItems":$merged}}}"""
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

    @Test fun returningAndReadingAheadKeepMergedItemsUntilVisitExpires() {
        val server = ProjectServer()
        val connection = connection(server)
        var nowMS = 1_900_000_000_000L
        val model = CodingTeamModel(connection) { nowMS }
        runBlocking { model.prefetchProjects(listOf("garden")) }
        assertNull(server.sinceValues.last())
        assertEquals(listOf("#4"), model.projectRead("garden")?.mergedItems?.map { item -> item.itemLabel })
        assertEquals("2030-05-01T10:00:00Z", model.beginProjectVisit("garden"))
        runBlocking {
            val read = connection.codingProject("garden", model.projectSinceAt("garden"), isKeptWorkEnough = true)
            assertTrue(model.finishProjectRead("garden", read))
        }
        assertEquals("2030-05-01T10:00:00Z", server.sinceValues.last())
        nowMS += 61_000L
        runBlocking { model.prefetchProjects(listOf("garden")) }
        assertEquals("2030-05-01T10:00:00Z", server.sinceValues.last())
        assertEquals(listOf("#4"), model.projectRead("garden")?.mergedItems?.map { item -> item.itemLabel })
        nowMS += 10 * 60_000L + 1
        assertNull(model.projectRead("garden"))
        runBlocking { model.prefetchProjects(listOf("garden")) }
        assertNull(server.sinceValues.last())
    }

    @Test fun expiredReadStartsFreshVisit() {
        val server = ProjectServer()
        val connection = connection(server)
        var nowMS = 1_900_000_000_000L
        val model = CodingTeamModel(connection) { nowMS }
        runBlocking { model.prefetchProjects(listOf("garden")) }
        nowMS += 10 * 60_000L + 1
        assertNull(model.projectRead("garden"))
        assertNull(model.beginProjectVisit("garden"))
    }
}
