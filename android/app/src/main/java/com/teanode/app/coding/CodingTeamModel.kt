package com.teanode.app.coding

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import com.teanode.app.session.LocalAppSession
import com.teanode.app.session.LocalConnection
import com.teanode.app.ui.components.LocalSnackbar
import com.teanode.kit.Connection
import com.teanode.kit.coding.CodingTeam
import com.teanode.kit.coding.CodingQuestion
import com.teanode.kit.coding.CodingProjectRead
import com.teanode.kit.coding.codingTeam
import com.teanode.kit.coding.codingProject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.lang.ref.WeakReference
import java.util.WeakHashMap

private const val PROJECT_READ_FRESH_MS = 60_000L
private const val PROJECT_VISIT_KEEP_MS = 10 * 60_000L

internal class CodingReplyDraft {
    var text by mutableStateOf("")
    var isReplying by mutableStateOf(false)
    var chosen by mutableStateOf(emptySet<Int>())
    var isShowingDetails by mutableStateOf(false)
    var isBusy by mutableStateOf(false)
        private set

    suspend fun send(isPostponing: Boolean = false, operation: suspend () -> String): String {
        isBusy = true
        try {
            val deliveryText = operation()
            if (!isPostponing) {
                text = ""
                chosen = emptySet()
                isShowingDetails = false
                isReplying = false
            }
            return deliveryText
        } finally {
            isBusy = false
        }
    }
}

/** The team of coding sessions, shared by the screens that show and change it. One lives for each connection. */
class CodingTeamModel(connection: Connection, private val clock: () -> Long = System::currentTimeMillis) {
    private val connectionReference = WeakReference(connection)
    var team: CodingTeam? by mutableStateOf(null)
        private set

    /** Why the last read failed; what was read before stays. */
    var loadFailure: Throwable? by mutableStateOf(null)
        private set

    /** Projects deleted from the phone, so the screen under the settings leaves too. */
    val deletedProjectIds = mutableSetOf<String>()

    private val projectDrafts = mutableMapOf<String, CodingReplyDraft>()
    private data class SessionQuestion(val computer: String, val paneId: String, val fingerprint: String)
    private val sessionDrafts = mutableMapOf<SessionQuestion, CodingReplyDraft>()

    internal fun draft(questionId: String, initial: () -> CodingReplyDraft = ::CodingReplyDraft) =
        projectDrafts.getOrPut(questionId, initial)

    internal fun draft(question: CodingQuestion) = sessionDrafts.getOrPut(
        SessionQuestion(question.computer, question.paneId, question.questionFingerprint),
    ) { CodingReplyDraft() }

    private val projectReads = mutableStateMapOf<String, CodingProjectRead>()
    private val projectReadAtMS = mutableMapOf<String, Long>()
    private data class ProjectVisit(var sinceAt: String?, var lastOpenAtMS: Long, var isLookedAt: Boolean)
    private val projectVisits = mutableMapOf<String, ProjectVisit>()

    fun projectRead(projectId: String): CodingProjectRead? = projectReads[projectId]
        ?.takeIf { clock() - (projectReadAtMS[projectId] ?: 0L) < PROJECT_VISIT_KEEP_MS }

    fun keepProjectRead(projectId: String, read: CodingProjectRead) {
        projectReads[projectId] = read
        projectReadAtMS[projectId] = clock()
    }

    fun beginProjectVisit(projectId: String): String? {
        val nowMS = clock()
        val existing = projectVisits[projectId]
        if (existing != null && nowMS - existing.lastOpenAtMS < PROJECT_VISIT_KEEP_MS) {
            existing.lastOpenAtMS = nowMS
            return existing.sinceAt
        }
        val sinceAt = projectRead(projectId)?.sinceAt?.ifEmpty { null }
        projectVisits[projectId] = ProjectVisit(sinceAt, nowMS, false)
        return sinceAt
    }

    fun projectSinceAt(projectId: String): String? = projectVisits[projectId]?.sinceAt

    /** Keeps the first moment for this visit and says whether opening still needs noting. */
    fun finishProjectRead(projectId: String, read: CodingProjectRead): Boolean {
        keepProjectRead(projectId, read)
        val visit = projectVisits[projectId] ?: return false
        if (visit.sinceAt == null) visit.sinceAt = read.sinceAt.ifEmpty { null }
        visit.lastOpenAtMS = clock()
        val shouldMarkLooked = !visit.isLookedAt
        visit.isLookedAt = true
        return shouldMarkLooked
    }

    suspend fun prefetchProjects(projectIds: List<String>) {
        val connection = connectionReference.get() ?: return
        for (projectId in projectIds) {
            if (projectId in deletedProjectIds) continue
            val nowMS = clock()
            if (nowMS - (projectReadAtMS[projectId] ?: 0L) < PROJECT_READ_FRESH_MS) continue
            projectReadAtMS[projectId] = nowMS
            val visit = projectVisits[projectId]?.takeIf { kept -> nowMS - kept.lastOpenAtMS < PROJECT_VISIT_KEEP_MS }
            if (visit == null) projectVisits.remove(projectId)
            try {
                keepProjectRead(projectId, connection.codingProject(projectId, visit?.sinceAt, isKeptWorkEnough = true))
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                // A project still opens on its own read if looking ahead could not reach it.
            }
        }
    }

    suspend fun load() {
        val connection = connectionReference.get() ?: return
        try {
            team = connection.codingTeam()
            loadFailure = null
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (failure: Throwable) {
            loadFailure = failure
        }
    }

    companion object {
        private val models = WeakHashMap<Connection, CodingTeamModel>()

        fun of(connection: Connection): CodingTeamModel = synchronized(models) { models.getOrPut(connection) { CodingTeamModel(connection) } }
    }
}

/** How often a screen of the team reads again while it is on screen, as the dashboard does. */
internal const val TEAM_POLL_MS = 5_000L

/** Runs [read] while the screen is on screen and the app is in front; a demo reads once. */
@Composable
internal fun PollWhileVisible(key: Any?, read: suspend () -> Unit) {
    val lifecycleOwner = LocalLifecycleOwner.current
    val session = LocalAppSession.current
    LaunchedEffect(key) {
        lifecycleOwner.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (true) {
                read()
                if (session.isDemo) break
                delay(TEAM_POLL_MS)
            }
        }
    }
}

/** The team's model, read once when it has not been, for a screen that does not poll. */
@Composable
internal fun rememberCodingTeamModel(): CodingTeamModel {
    val connection = LocalConnection.current
    val model = remember(connection) { CodingTeamModel.of(connection) }
    LaunchedEffect(model) { model.load() }
    return model
}

/** What a screen of the team does: says that it worked, or what could not be done and why, and reads again. */
internal class TeamActions(private val run: (failureText: String, done: () -> Unit, action: suspend () -> String) -> Unit) {
    /** [action] answers with the words that say it worked. */
    fun run(failureText: String, done: () -> Unit = {}, action: suspend () -> String) = run.invoke(failureText, done, action)
}

@Composable
internal fun rememberTeamActions(reload: suspend () -> Unit): TeamActions {
    val scope = rememberCoroutineScope()
    val snackbar = LocalSnackbar.current
    val session = LocalAppSession.current
    return TeamActions { failureText, done, action ->
        scope.launch {
            try {
                snackbar.show(action())
                done()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Throwable) {
                snackbar.showProblem("$failureText ${session.describe(error)}")
            }
            reload()
        }
    }
}
