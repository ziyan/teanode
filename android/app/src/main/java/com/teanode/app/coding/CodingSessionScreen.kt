package com.teanode.app.coding

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import android.text.format.DateUtils
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Send
import androidx.compose.material.icons.outlined.AttachFile
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Mic
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.NotificationsActive
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Cancel
import androidx.compose.material.icons.outlined.StopCircle
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.ChatBubbleOutline
import androidx.compose.material.icons.outlined.AccountTree
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material.icons.outlined.ExpandLess
import androidx.compose.material.icons.outlined.ExpandMore
import androidx.compose.material.icons.outlined.FolderOpen
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.SuggestionChip
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.semantics.Role
import androidx.lifecycle.compose.LifecycleResumeEffect
import android.Manifest
import com.teanode.app.chats.Dictation
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import com.teanode.app.chats.PictureLightbox
import com.teanode.app.chats.ArtifactCard
import com.teanode.app.chats.ServerFileViewer
import com.teanode.app.chats.byteCountText
import com.teanode.app.chats.openServerFileInAnotherApp
import com.teanode.app.feed.FeedMediaImage
import com.teanode.app.feed.ServerFileRow
import com.teanode.app.feed.feedEpochMS
import com.teanode.kit.coding.codingAgentNameOf
import com.teanode.kit.coding.codingAgentKinds
import com.teanode.kit.feed.fileTypeTextOf
import com.teanode.kit.chats.AgentFile
import com.teanode.kit.coding.HerdrRead
import com.teanode.kit.coding.HerdrTurnFile
import com.teanode.kit.chats.voiceAvailability
import com.teanode.kit.coding.CodingDictation
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import kotlinx.coroutines.flow.drop
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import com.teanode.app.R
import com.teanode.app.session.LocalAppSession
import com.teanode.app.session.LocalConnection
import com.teanode.app.shell.LocalAppNavigator
import com.teanode.app.ui.components.ConfirmationDialog
import com.teanode.app.ui.components.EmptyState
import com.teanode.app.ui.components.LoadingState
import com.teanode.app.ui.components.LocalSnackbar
import com.teanode.app.ui.components.TeaNodeScreen
import com.teanode.kit.coding.CodingQuestion
import com.teanode.kit.coding.HerdrSession
import com.teanode.kit.coding.HerdrSubagents
import com.teanode.kit.coding.HerdrTurn
import com.teanode.kit.coding.joinCodingTurns
import com.teanode.kit.coding.shouldFollowCodingEnd
import com.teanode.kit.coding.answerCodingQuestion
import com.teanode.kit.coding.closeHerdrSession
import com.teanode.kit.coding.focusHerdrSession
import com.teanode.kit.coding.openHerdrSession
import com.teanode.kit.coding.readHerdrScreen
import com.teanode.kit.coding.pressHerdrKeys
import com.teanode.kit.coding.readHerdrSession
import com.teanode.kit.coding.readHerdrSubagents
import com.teanode.kit.coding.sendHerdrSession
import com.teanode.kit.coding.interruptHerdrSession
import com.teanode.kit.chats.terminalRuns
import com.teanode.kit.coding.watchHerdrSession
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Share
import androidx.compose.material.icons.outlined.TextFields
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.PlainTooltip
import androidx.compose.material3.TooltipBox
import androidx.compose.material3.TooltipDefaults
import androidx.compose.material3.rememberTooltipState
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import com.teanode.app.chats.ActionRow
import com.teanode.app.chats.SelectTextSheet
import com.teanode.app.chats.shareText

/** What a session shows: its turns, files, agents or terminal. */
internal enum class CodingPart { Turns, Files, Agents, Screen }

private const val CODING_PAGE_TURN_COUNT = 50
private const val SHOW_CODING_TOOL_CALLS_KEY = "showToolCalls"

/** The most the files of one message come to, which the server takes. */
private const val MOST_FILE_BYTES = 25 * 1024 * 1024

/** A file chosen to be sent with the next message. */
internal class PendingFile(val id: Int, val name: String, val contentType: String, val data: ByteArray)

/** Recorded turns are oldest first. Earlier pages are retained when the newest page refreshes. */
internal class CodingHistory {
    var turns by mutableStateOf<List<HerdrTurn>>(emptyList())
        private set
    var canReadEarlier by mutableStateOf(false)
        private set
    var isReadingEarlier by mutableStateOf(false)
    var nextOffset = 0
        private set
    var isReadingBack: () -> Boolean = { false }
    var unseenPage by mutableStateOf<HerdrRead?>(null)
        private set
    var hasReadEarlier = false
        private set
    var codingSessionId = ""
        private set

    val oldestTurnId: String? get() = turns.firstOrNull()?.turnId?.ifEmpty { null }

    fun reset() {
        unseenPage = null
        turns = emptyList()
        canReadEarlier = false
        isReadingEarlier = false
        nextOffset = 0
        hasReadEarlier = false
        codingSessionId = ""
    }

    fun showLatest(latest: HerdrRead, shouldJump: Boolean = false) {
        val isSameSession = !shouldJump && latest.herdrSession.codingSessionId == codingSessionId
        val shouldFollowLatest = !isSameSession || !isReadingBack()
        val joined = joinCodingTurns(
            if (isSameSession) turns else emptyList(), latest.turns,
            isReadingEarlier = isSameSession && (hasReadEarlier || unseenPage != null || !shouldFollowLatest),
        )
        if (joined == null && !shouldFollowLatest) {
            unseenPage = latest
            return
        }
        unseenPage = null
        codingSessionId = latest.herdrSession.codingSessionId
        // A reader back at the end can cross a gap just like a fresh open.
        turns = joined ?: latest.turns
        hasReadEarlier = turns.size > latest.turns.size
        if (!hasReadEarlier || !latest.isTruncated) {
            canReadEarlier = latest.isTruncated
            nextOffset = latest.nextOffset
        }
    }

    fun prepend(earlier: HerdrRead): Int {
        val knownTurnIds = turns.mapNotNull { turn -> turn.turnId.ifEmpty { null } }.toHashSet()
        val earlierTurns = earlier.turns.filter { turn -> turn.turnId.isEmpty() || turn.turnId !in knownTurnIds }
        turns = earlierTurns + turns
        hasReadEarlier = true
        canReadEarlier = earlier.isTruncated
        nextOffset = earlier.nextOffset
        return earlierTurns.size
    }

    fun showToolDetail(detailed: HerdrTurn) {
        turns = turns.map { turn -> if (turn.turnId == detailed.turnId) detailed else turn }
    }
}

/**
 * One coding session: what was said in it, the agents it started or its screen, the question it asks, and a field to type
 * into it. It reads again while it is on screen.
 */
@Composable
fun CodingSessionScreen(initialId: String, onBack: () -> Unit) = CodingSessionScreen(initialId, onBack, CodingPart.Turns)

@Composable
internal fun CodingSessionScreen(initialId: String, onBack: () -> Unit, initialPart: CodingPart) {
    val connection = LocalConnection.current
    val appSession = LocalAppSession.current
    val snackbar = LocalSnackbar.current
    val context = LocalContext.current
    val model = remember(connection) { CodingModel.of(connection) }
    val scope = rememberCoroutineScope()
    val lifecycleOwner = LocalLifecycleOwner.current
    val preferences = remember(context) { context.applicationContext.getSharedPreferences("teanode-coding", Context.MODE_PRIVATE) }
    val history = remember(initialId, connection) { CodingHistory() }

    var selectedId by remember(initialId) { mutableStateOf(initialId) }
    var part by remember { mutableStateOf(initialPart) }
    var isShowingToolCalls by remember(preferences) { mutableStateOf(preferences.getBoolean(SHOW_CODING_TOOL_CALLS_KEY, true)) }
    var readGeneration by remember(initialId, connection) { mutableIntStateOf(0) }
    var screenText by remember { mutableStateOf("") }
    var agentsRead by remember { mutableStateOf<HerdrSubagents?>(null) }
    var isRead by remember(initialId, connection) { mutableStateOf(false) }
    val drafts = remember { mutableStateMapOf<String, String>() }
    val pendingFilesBySession = remember { mutableStateMapOf<String, List<PendingFile>>() }
    var isSending by remember { mutableStateOf(false) }
    var isInterrupting by remember { mutableStateOf(false) }
    val keyPressLock = remember { Mutex() }
    var isOpeningTab by remember { mutableStateOf(false) }
    var isConfirmingClose by remember { mutableStateOf(false) }
    var isToolDetailWanted by remember { mutableStateOf(false) }
    var isClosed by remember { mutableStateOf(false) }
    var failureText by remember { mutableStateOf<String?>(null) }

    val session = model.session(selectedId)
    // The computer of the session on screen, from its id, which stands whether or not the list has it. A pane's id has no
    // slash; a computer's name might.
    val selectedComputer = selectedId.substringBeforeLast('/')

    fun resetRead() {
        readGeneration++
        history.reset()
        screenText = ""
        agentsRead = null
        isRead = false
        failureText = null
    }

    fun turnFilter(): String? = when {
        part == CodingPart.Files -> "files"
        !isShowingToolCalls -> "conversation"
        else -> null
    }

    suspend fun refresh() {
        // Opened before the list was read (from a link or a notification): read it first.
        if (model.session(selectedId) == null) model.load()
        val current = model.session(selectedId) ?: return
        val reading = current.id
        val readingPart = part
        val readingGeneration = readGeneration
        // A read for another tab or the other part, finishing late, says nothing about what is on screen now.
        val isCurrent = { reading == selectedId && readingPart == part && readingGeneration == readGeneration }
        try {
            when {
                // A session that has not said anything yet has no history to read: its transcript is empty, which is not a failure.
                (readingPart == CodingPart.Turns || readingPart == CodingPart.Files) && current.transcriptPath.isEmpty() -> {
                    history.reset()
                }
                readingPart == CodingPart.Turns || readingPart == CodingPart.Files -> {
                    val herdrTurnFilter = turnFilter()
                    val shouldIncludeToolDetail = readingPart == CodingPart.Turns && isShowingToolCalls && isToolDetailWanted
                    val read = connection.readHerdrSession(
                        current.computer, current.paneId, CODING_PAGE_TURN_COUNT, shouldIncludeToolDetail, herdrTurnFilter,
                    )
                    if (!isCurrent()) return
                    // If many new turns arrived while earlier pages were open, fill the gap before joining the newest page to them.
                    var latest = read
                    if (readingPart == CodingPart.Files && history.hasReadEarlier && read.herdrSession.codingSessionId == history.codingSessionId) {
                        val shownTurnIds = history.turns.mapNotNull { turn -> turn.turnId.ifEmpty { null } }.toHashSet()
                        while (shownTurnIds.isNotEmpty() && latest.isTruncated && latest.turns.none { turn -> turn.turnId in shownTurnIds }) {
                            val beforeTurnId = latest.turns.firstOrNull()?.turnId?.ifEmpty { null } ?: break
                            val page = connection.readHerdrSession(
                                current.computer, current.paneId, CODING_PAGE_TURN_COUNT, shouldIncludeToolDetail, herdrTurnFilter, beforeTurnId,
                            )
                            if (!isCurrent()) return
                            if (page.turns.isEmpty() || page.turns.first().turnId == beforeTurnId || page.herdrSession.codingSessionId != read.herdrSession.codingSessionId) break
                            latest = latest.copy(turns = page.turns + latest.turns, isTruncated = page.isTruncated)
                        }
                    }
                    history.showLatest(latest)
                    model.upsert(read.herdrSession)
                }
                readingPart == CodingPart.Agents -> {
                    val read = connection.readHerdrSubagents(current.computer, current.paneId)
                    if (!isCurrent()) return
                    agentsRead = read
                    model.upsert(read.herdrSession)
                }
                else -> {
                    val read = connection.readHerdrScreen(current.computer, current.paneId)
                    if (!isCurrent()) return
                    screenText = read.screenText
                    model.upsert(read.herdrSession)
                }
            }
            isRead = true
            failureText = null
            // The list, for this session's state and the list a step back.
            model.load()
        } catch (cancelled: kotlinx.coroutines.CancellationException) {
            throw cancelled
        } catch (error: Throwable) {
            if (!isCurrent()) return
            val described = appSession.describe(error)
            if (described != failureText) snackbar.showProblem(described)
            failureText = described
            isRead = true
        }
    }

    suspend fun readEarlier(current: HerdrSession): Int {
        if (!history.canReadEarlier || history.isReadingEarlier) return 0
        val beforeTurnId = history.oldestTurnId
        val offset = if (beforeTurnId == null) history.nextOffset else 0
        if (beforeTurnId == null && offset == 0) return 0
        val readingGeneration = readGeneration
        val readingPart = part
        val shouldIncludeToolDetail = readingPart == CodingPart.Turns && isShowingToolCalls && isToolDetailWanted
        history.isReadingEarlier = true
        return try {
            val earlier = connection.readHerdrSession(
                current.computer, current.paneId, CODING_PAGE_TURN_COUNT, shouldIncludeToolDetail, turnFilter(), beforeTurnId, offset,
            )
            if (readingGeneration == readGeneration && selectedId == current.id &&
                history.codingSessionId == earlier.herdrSession.codingSessionId
            ) history.prepend(earlier) else 0
        } catch (cancelled: kotlinx.coroutines.CancellationException) {
            throw cancelled
        } catch (error: Throwable) {
            if (readingGeneration == readGeneration && selectedId == current.id) snackbar.showError(error)
            0
        } finally {
            if (readingGeneration == readGeneration) history.isReadingEarlier = false
        }
    }

    fun wantToolDetail(current: HerdrSession, turn: HerdrTurn) {
        isToolDetailWanted = true
        val shownTurns = history.turns
        val turnIndex = shownTurns.indexOfFirst { shown -> shown.turnId == turn.turnId }
        if (turn.turnId.isEmpty() || turnIndex < 0 || shownTurns.size - turnIndex <= CODING_PAGE_TURN_COUNT) return
        val nextTurnId = shownTurns[turnIndex + 1].turnId.ifEmpty { return }
        val readingGeneration = readGeneration
        scope.launch {
            try {
                val page = connection.readHerdrSession(current.computer, current.paneId, 1, true, beforeTurnId = nextTurnId)
                if (readingGeneration != readGeneration || current.id != selectedId ||
                    history.codingSessionId != page.herdrSession.codingSessionId
                ) return@launch
                page.turns.firstOrNull { detailed -> detailed.turnId == turn.turnId }?.let(history::showToolDetail)
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (error: Throwable) {
                if (readingGeneration == readGeneration && current.id == selectedId) snackbar.showError(error)
            }
        }
    }

    // Read in the foreground, quickly while the session works or asks. A demo reads once.
    LaunchedEffect(selectedId, part, isShowingToolCalls, isToolDetailWanted) {
        lifecycleOwner.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (true) {
                refresh()
                if (appSession.isDemo) break
                // The Agents part changes while the session works, and is read every few seconds whatever the session says.
                val isBusy = model.session(selectedId)?.let { current -> current.isWorking || current.isAsking } == true || part == CodingPart.Agents
                delay(if (isBusy && part != CodingPart.Files) 3_000L else 15_000L)
            }
        }
    }

    suspend fun answer(question: CodingQuestion, options: List<CodingQuestion.Option>, freeText: String?) {
        try {
            CodingTeamModel.of(connection).draft(question).send { connection.answerCodingQuestion(question, options, freeText) }
            refresh()
        } catch (cancelled: kotlinx.coroutines.CancellationException) {
            throw cancelled
        } catch (error: Throwable) {
            snackbar.showError(error)
            refresh()
        }
    }

    fun send(current: HerdrSession) {
        val sessionId = current.id
        val text = (drafts[sessionId] ?: "").trim()
        val pendingFiles = pendingFilesBySession[sessionId] ?: emptyList()
        if ((text.isEmpty() && pendingFiles.isEmpty()) || isSending) return
        if (pendingFiles.sumOf { file -> file.data.size } > MOST_FILE_BYTES) {
            snackbar.showProblem(context.getString(R.string.coding_files_too_big))
            return
        }
        isSending = true
        scope.launch {
            try {
                val attachmentIds = pendingFiles.map { file -> connection.upload(file.name, file.contentType, file.data) }
                val sent = connection.sendHerdrSession(current.computer, current.paneId, text, attachmentIds)
                model.upsert(sent)
                drafts.remove(sessionId)
                // Files added while these were sent stay for the next message.
                val sentIds = pendingFiles.map { file -> file.id }.toSet()
                pendingFilesBySession[sessionId] = (pendingFilesBySession[sessionId] ?: emptyList()).filter { file -> !sentIds.contains(file.id) }
                refresh()
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (error: Throwable) {
                snackbar.showError(error)
            } finally {
                isSending = false
            }
        }
    }

    fun interrupt(current: HerdrSession) {
        if (isInterrupting) return
        isInterrupting = true
        scope.launch {
            try {
                model.upsert(connection.interruptHerdrSession(current.computer, current.paneId, current.currentTurnId))
                refresh()
            } catch (cancelled: kotlinx.coroutines.CancellationException) {
                throw cancelled
            } catch (error: Throwable) {
                snackbar.showError(error)
            } finally {
                isInterrupting = false
            }
        }
    }

    fun pressKey(current: HerdrSession, keyName: String) {
        scope.launch {
            keyPressLock.withLock {
                try {
                    val read = connection.pressHerdrKeys(current.computer, current.paneId, keyName)
                    if (selectedId == current.id) {
                        screenText = read.screenText
                        model.upsert(read.herdrSession)
                    }
                } catch (cancelled: kotlinx.coroutines.CancellationException) {
                    throw cancelled
                } catch (error: Throwable) {
                    snackbar.showError(error)
                }
            }
        }
    }

    fun show(current: HerdrSession) {
        scope.launch {
            try {
                model.upsert(connection.focusHerdrSession(current.computer, current.paneId))
                snackbar.show(context.getString(R.string.coding_shown_on, current.computer))
                model.load()
            } catch (error: Throwable) {
                snackbar.showError(error)
            }
        }
    }

    fun watch(current: HerdrSession) {
        scope.launch {
            try {
                model.upsert(connection.watchHerdrSession(current.computer, current.paneId))
                snackbar.show(context.getString(R.string.coding_will_tell_you, current.tabTitle))
            } catch (error: Throwable) {
                snackbar.showError(error)
            }
        }
    }

    fun close(current: HerdrSession) {
        scope.launch {
            try {
                connection.closeHerdrSession(current.computer, current.paneId)
                snackbar.show(context.getString(R.string.coding_closed, current.tabTitle))
                // Back to the list, which holds the workspace's other tabs. The screen draws nothing while it leaves.
                isClosed = true
                model.remove(current.id)
                onBack()
            } catch (error: Throwable) {
                snackbar.showError(error)
            }
        }
    }

    /** Opens a new tab in this session's workspace, in its directory, and shows it. */
    fun openTab(beside: HerdrSession, codingAgentKind: String) {
        isOpeningTab = true
        scope.launch {
            try {
                val opened = connection.openHerdrSession(beside.computer, paneId = beside.paneId, codingAgentKind = codingAgentKind)
                model.upsert(opened)
                selectedId = opened.id
                resetRead()
                model.load()
            } catch (error: Throwable) {
                snackbar.showError(error)
            } finally {
                isOpeningTab = false
            }
        }
    }

    TeaNodeScreen(
        title = session?.let { current -> "${current.workspaceTitle} · ${current.computer}" } ?: "",
        onBack = onBack,
        actions = {
            if (session != null) {
                CodingPartMenu(part, onChoose = { chosen ->
                    // The other part has not been read yet: a spinner until it is.
                    if (chosen != part) {
                        part = chosen
                        resetRead()
                    }
                })
                CodingActionsMenu(
                    session, isOpeningTab, isShowingToolCalls,
                    onToggleToolCalls = {
                        isShowingToolCalls = !isShowingToolCalls
                        preferences.edit().putBoolean(SHOW_CODING_TOOL_CALLS_KEY, isShowingToolCalls).apply()
                        if (part == CodingPart.Turns) resetRead()
                    },
                    onOpenTab = { kind -> openTab(session, kind) }, onShow = { show(session) }, onWatch = { watch(session) },
                    onClose = { isConfirmingClose = true },
                )
            }
        },
    ) { contentPadding ->
        Column(Modifier.fillMaxSize().padding(contentPadding)) {
            when {
                isClosed -> Box(Modifier.fillMaxSize())
                session != null -> Column(Modifier.weight(1f)) {
                    key(initialId, readGeneration, history.codingSessionId.ifEmpty { session.codingSessionId }) {
                        when (part) {
                            CodingPart.Turns -> CodingTranscript(
                                session, history, isRead, onShowEarlier = { readEarlier(session) },
                                onWantToolDetail = { turn -> wantToolDetail(session, turn) },
                                onAnswer = { question, options, freeText -> scope.launch { answer(question, options, freeText) } },
                            )
                            CodingPart.Files -> CodingFiles(history, isRead, onShowEarlier = { scope.launch { readEarlier(session) } })
                            CodingPart.Agents -> CodingAgentsList(session, agentsRead, isRead)
                            CodingPart.Screen -> CodingScreenText(session, screenText, isRead,
                                onAnswer = { question, options, freeText -> scope.launch { answer(question, options, freeText) } },
                                onKey = { keyName -> pressKey(session, keyName) })
                        }
                    }
                }
                model.list != null && !model.list!!.failedComputerNames.contains(selectedComputer) -> Box(Modifier.weight(1f)) {
                    // The list was read and the session is not in it: closed on the computer, or its agent ended.
                    EmptyState(Icons.Outlined.Cancel, stringResource(R.string.coding_session_closed))
                }
                else -> Box(Modifier.weight(1f)) { LoadingState() }
            }
            // Nothing can be sent while the session asks, and its question takes a typed answer of its own, so the box gives its room to it.
            if (session != null && !isClosed && !session.isAsking) {
                val sessionId = session.id
                CodingComposer(
                    draft = drafts[sessionId] ?: "",
                    onDraftChange = { drafts[sessionId] = it },
                    pendingFiles = pendingFilesBySession[sessionId] ?: emptyList(),
                    onFilesAdded = { added -> pendingFilesBySession[sessionId] = (pendingFilesBySession[sessionId] ?: emptyList()) + added },
                    onFileRemoved = { id -> pendingFilesBySession[sessionId] = (pendingFilesBySession[sessionId] ?: emptyList()).filter { file -> file.id != id } },
                    isSending = isSending, isDisabled = session.isAsking, onSend = { send(session) }, suggestedText = session.suggestedText,
                    isWorking = session.isWorking, isInterrupting = isInterrupting, onInterrupt = { interrupt(session) },
                )
            }
        }
    }

    if (isConfirmingClose && session != null) {
        ConfirmationDialog(
            title = stringResource(R.string.coding_close_title),
            text = stringResource(R.string.coding_close_message, session.codingAgentName, session.tabTitle, session.computer),
            confirmLabel = stringResource(R.string.coding_close_tab), isDestructive = true,
            onConfirm = { isConfirmingClose = false; close(session) }, onDismiss = { isConfirmingClose = false },
        )
    }
}

@Composable
private fun CodingPartMenu(part: CodingPart, onChoose: (CodingPart) -> Unit) {
    var isOpen by remember { mutableStateOf(false) }
    IconButton(onClick = { isOpen = true }) {
        Icon(part.icon, contentDescription = stringResource(R.string.coding_choose_what_to_show))
    }
    DropdownMenu(expanded = isOpen, onDismissRequest = { isOpen = false }) {
        CodingPart.entries.forEach { option ->
            DropdownMenuItem(
                text = { Text(option.title(), fontWeight = if (option == part) FontWeight.SemiBold else FontWeight.Normal) },
                leadingIcon = { Icon(option.icon, null) },
                onClick = { isOpen = false; onChoose(option) },
            )
        }
    }
}

private val CodingPart.icon get() = when (this) {
    CodingPart.Turns -> Icons.Outlined.ChatBubbleOutline
    CodingPart.Files -> Icons.Outlined.FolderOpen
    CodingPart.Agents -> Icons.Outlined.AccountTree
    CodingPart.Screen -> Icons.Outlined.Terminal
}

@Composable
private fun CodingPart.title(): String = when (this) {
    CodingPart.Turns -> stringResource(R.string.coding_part_turns)
    CodingPart.Files -> stringResource(R.string.coding_part_files)
    CodingPart.Agents -> stringResource(R.string.coding_part_agents)
    CodingPart.Screen -> stringResource(R.string.coding_part_screen)
}

@Composable
private fun CodingActionsMenu(
    session: HerdrSession,
    isOpeningTab: Boolean,
    isShowingToolCalls: Boolean,
    onToggleToolCalls: () -> Unit,
    onOpenTab: (String) -> Unit,
    onShow: () -> Unit,
    onWatch: () -> Unit,
    onClose: () -> Unit,
) {
    var isOpen by remember { mutableStateOf(false) }
    var isChoosingAgent by remember { mutableStateOf(false) }
    IconButton(onClick = { isOpen = true }) { Icon(Icons.Outlined.MoreVert, contentDescription = stringResource(R.string.coding_session_actions)) }
    DropdownMenu(expanded = isOpen, onDismissRequest = { isOpen = false; isChoosingAgent = false }) {
        if (isChoosingAgent) {
            codingAgentKinds.forEach { kind ->
                DropdownMenuItem(text = { Text(codingAgentNameOf(kind)) }, onClick = { isOpen = false; isChoosingAgent = false; onOpenTab(kind) })
            }
        } else {
            DropdownMenuItem(
                text = { Text(stringResource(R.string.coding_show_tool_calls)) },
                leadingIcon = { Icon(if (isShowingToolCalls) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility, null) },
                trailingIcon = { Switch(checked = isShowingToolCalls, onCheckedChange = null) },
                onClick = { isOpen = false; onToggleToolCalls() },
            )
            // A computer program too old to say where the pane is cannot open beside it.
            DropdownMenuItem(
                text = { Text(stringResource(R.string.coding_new_tab)) }, leadingIcon = { Icon(Icons.Outlined.Add, null) },
                enabled = !isOpeningTab && session.workspaceId.isNotEmpty(), onClick = { isChoosingAgent = true },
            )
            DropdownMenuItem(text = { Text(stringResource(R.string.coding_show_on_computer)) }, leadingIcon = { Icon(Icons.Outlined.Computer, null) }, onClick = { isOpen = false; onShow() })
            if (session.isWatched) {
                DropdownMenuItem(text = { Text(stringResource(R.string.coding_telling_you)) }, leadingIcon = { Icon(Icons.Outlined.NotificationsActive, null) }, enabled = false, onClick = {})
            } else {
                DropdownMenuItem(text = { Text(stringResource(R.string.coding_tell_me)) }, leadingIcon = { Icon(Icons.Outlined.Notifications, null) }, onClick = { isOpen = false; onWatch() })
            }
            DropdownMenuItem(
                text = { Text(stringResource(R.string.coding_close_tab), color = MaterialTheme.colorScheme.error) },
                leadingIcon = { Icon(Icons.Outlined.Cancel, null, tint = MaterialTheme.colorScheme.error) },
                enabled = !session.isWorking, onClick = { isOpen = false; onClose() },
            )
        }
    }
}

// The transcript

@Composable
internal fun CodingTranscript(
    session: HerdrSession,
    history: CodingHistory,
    isRead: Boolean,
    onShowEarlier: suspend () -> Int,
    onWantToolDetail: (HerdrTurn) -> Unit,
    onAnswer: (CodingQuestion, List<CodingQuestion.Option>, String?) -> Unit,
) {
    val scope = rememberCoroutineScope()
    val turns = history.turns
    val itemCount = turns.size + 2 + if (history.canReadEarlier) 1 else 0
    // The question is already usable while the turns above it are still on the way.
    val hasQuestion = session.isAsking && session.question != null
    val listState = rememberLazyListState(initialFirstVisibleItemIndex = if (hasQuestion) itemCount - 1 else 0)
    var isFollowing by remember { mutableStateOf(true) }
    var lastQuestionFingerprint by remember { mutableStateOf<String?>(null) }
    // The turn whose words were held, and the words opened to select part of them: the sheets are the list's, not a
    // row's, so neither closes when its turn scrolls away.
    var holdingTurn by remember { mutableStateOf<HerdrTurn?>(null) }
    var selectingText by remember { mutableStateOf<String?>(null) }
    val slackPx = with(LocalDensity.current) { 8.dp.roundToPx() }
    fun shouldFollow(isNewQuestion: Boolean): Boolean {
        val layout = listState.layoutInfo
        val last = layout.visibleItemsInfo.lastOrNull()
        return shouldFollowCodingEnd(
            last?.index ?: -1, layout.totalItemsCount, last?.let { it.offset + it.size } ?: 0,
            layout.viewportEndOffset, slackPx, listState.isScrollInProgress, isNewQuestion,
        )
    }
    DisposableEffect(history, listState) {
        history.isReadingBack = { !isFollowing || listState.isScrollInProgress }
        onDispose { history.isReadingBack = { false } }
    }
    // Only a completed scroll changes the reader's choice. Resizing for the keyboard does not.
    LaunchedEffect(listState, slackPx) {
        snapshotFlow { listState.isScrollInProgress }.drop(1).collect { isScrolling ->
            if (!isScrolling) isFollowing = shouldFollow(false)
        }
    }
    val questionFingerprint = session.question?.questionFingerprint
    LaunchedEffect(isRead, turns, itemCount, session.isWorking, questionFingerprint) {
        if (!isRead) return@LaunchedEffect
        val isNewQuestion = questionFingerprint != null && lastQuestionFingerprint != questionFingerprint
        lastQuestionFingerprint = questionFingerprint
        if (isNewQuestion && shouldFollow(true)) isFollowing = true
        snapshotFlow {
            val layout = listState.layoutInfo
            // The last turn, progress and question each have their own row.
            val tailHeightPx = layout.visibleItemsInfo.sumOf { if (it.index >= itemCount - 3) it.size else 0 }
            layout.viewportSize.height to tailHeightPx
        }.collect {
            if (isFollowing && !listState.isScrollInProgress) listState.scrollToItem(itemCount - 1)
        }
    }
    Box(Modifier.fillMaxSize()) {
        LazyColumn(
            Modifier.fillMaxSize().testTag("coding-transcript"), state = listState,
            contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp, if (hasQuestion) Alignment.Bottom else Alignment.Top),
        ) {
            if (history.canReadEarlier) {
                item(key = "earlier-turns") {
                    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                        OutlinedButton(
                            enabled = !history.isReadingEarlier,
                            onClick = {
                                scope.launch {
                                    // Keep the first visible turn in place. The button itself has no turn to keep anchored.
                                    isFollowing = false
                                    val isAtEarlierButton = listState.firstVisibleItemIndex == 0
                                    val addedTurnCount = onShowEarlier()
                                    if (isAtEarlierButton && addedTurnCount > 0 && listState.firstVisibleItemIndex == 0) {
                                        val firstPreviousTurnIndex = addedTurnCount + if (history.canReadEarlier) 1 else 0
                                        listState.requestScrollToItem(firstPreviousTurnIndex)
                                    }
                                }
                            },
                        ) { Text(stringResource(R.string.coding_show_earlier_turns)) }
                    }
                }
            }
            items(turns.size, key = { index -> turns[index].turnId.ifEmpty { "turn-$index" } }) { index ->
                val turn = turns[index]
                CodingTurnView(turn, onWantToolDetail = { onWantToolDetail(turn) }, onHold = { held -> holdingTurn = held })
            }
            item {
                history.unseenPage?.let { page ->
                    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                        OutlinedButton(onClick = {
                            isFollowing = true
                            history.showLatest(page, shouldJump = true)
                        }) { Text(stringResource(R.string.coding_show_latest)) }
                    }
                }
                if (!isRead && hasQuestion) LoadingState()
                if (session.isWorking && isRead) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                        Text(stringResource(R.string.coding_state_working), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                if (turns.isEmpty() && isRead) {
                    Text(
                        stringResource(R.string.coding_nothing_said_yet), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp), textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                    )
                }
            }
            item(key = "question") { CodingQuestionCard(session, onAnswer) }
        }
        if (!isRead && !hasQuestion) LoadingState()
    }
    holdingTurn?.let { turn -> CodingTurnActionsSheet(turn, onSelect = { text -> selectingText = text }, onDismiss = { holdingTurn = null }) }
    selectingText?.let { text -> SelectTextSheet(text, onDismiss = { selectingText = null }) }
}

/** Files are newest first, including files from tool calls hidden in the transcript. */
@Composable
private fun CodingFiles(history: CodingHistory, isRead: Boolean, onShowEarlier: () -> Unit) {
    if (!isRead) {
        LoadingState()
        return
    }
    val turns = history.turns
    val files = remember(turns) {
        turns.asReversed().flatMap { turn -> turn.files }.distinctBy { file -> file.filePath.ifEmpty { file.herdrFileReference } }
    }
    if (files.isEmpty() && !history.canReadEarlier) {
        EmptyState(Icons.Outlined.FolderOpen, stringResource(R.string.coding_no_files))
        return
    }
    LazyColumn(
        Modifier.fillMaxSize(),
        contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        items(files.size, key = { index -> files[index].herdrFileReference }) { index ->
            val file = files[index]
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                CodingTurnFiles(listOf(file), isTrailing = false, shouldShowFileDates = true)
                if (file.isPicture) {
                    Text(
                        (listOf(file.fileName) + codingFileDates(file)).joinToString("\n"),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
        if (history.canReadEarlier) {
            item(key = "earlier-files") {
                Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                    OutlinedButton(enabled = !history.isReadingEarlier, onClick = onShowEarlier) {
                        Text(stringResource(R.string.coding_show_earlier_files))
                    }
                }
            }
        }
    }
}

/** What holding a turn's words offers, as a chat message does: copy them whole, open them to select part, or share them. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun CodingTurnActionsSheet(turn: HerdrTurn, onSelect: (String) -> Unit, onDismiss: () -> Unit) {
    val context = LocalContext.current
    val clipboard = LocalClipboardManager.current
    val snackbar = LocalSnackbar.current
    // A very large turn can overflow the Binder transaction limit when it goes to the clipboard or a share intent; that
    // throws from the click handler, so say so instead of crashing.
    val tooLargeWords = stringResource(R.string.coding_turn_too_large)
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            ActionRow(Icons.Outlined.ContentCopy, stringResource(R.string.chats_copy)) {
                try {
                    clipboard.setText(AnnotatedString(turn.turnText))
                } catch (failure: Exception) {
                    snackbar.showProblem(tooLargeWords)
                }
                onDismiss()
            }
            ActionRow(Icons.Outlined.TextFields, stringResource(R.string.chats_select)) {
                onDismiss()
                onSelect(turn.turnText)
            }
            ActionRow(Icons.Outlined.Share, stringResource(R.string.chats_share)) {
                try {
                    shareText(context, turn.turnText)
                } catch (failure: Exception) {
                    snackbar.showProblem(tooLargeWords)
                }
                onDismiss()
            }
        }
    }
}

@Composable
internal fun CodingQuestionCard(session: HerdrSession, onAnswer: (CodingQuestion, List<CodingQuestion.Option>, String?) -> Unit) {
    val question = session.codingQuestion
    if (session.isAsking && question != null) {
        Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerHigh)) {
            Column(Modifier.padding(16.dp)) {
                key(question.questionFingerprint) { CodingAnswerCard(question) { options, freeText -> onAnswer(question, options, freeText) } }
            }
        }
    }
}

/** What the history's reader writes for a picture the person sent (internal/computer/herdr_transcript.go); the picture is shown instead. */
private const val PICTURE_STAND_IN = "(a picture)"

/**
 * One thing said or done in a session: the person's words on the right in a bubble, the agent's on the left, a tool as
 * one quiet line, with the turn's pictures and files under it. A prompt the session has not taken yet is a paler bubble
 * marked queued.
 */
@Composable
private fun CodingTurnView(turn: HerdrTurn, onWantToolDetail: () -> Unit, onHold: (HerdrTurn) -> Unit) {
    val isPerson = turn.herdrTurnRole == "person"
    // A long press on the words opens their actions, as on a chat message.
    // The same hold is a custom action for TalkBack, which has no long press to make.
    val actionsLabel = stringResource(R.string.coding_turn_actions)
    val holdable = Modifier
        .pointerInput(turn) { detectTapGestures(onLongPress = { onHold(turn) }) }
        .semantics { onLongClick(label = actionsLabel) { onHold(turn); true } }
    Column(Modifier.fillMaxWidth(), horizontalAlignment = if (isPerson) Alignment.End else Alignment.Start, verticalArrangement = Arrangement.spacedBy(6.dp)) {
        when (turn.herdrTurnRole) {
            "person" -> if (turn.turnText.isNotEmpty() && !(turn.turnText == PICTURE_STAND_IN && turn.files.isNotEmpty())) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                    Box(Modifier.padding(start = 56.dp).alpha(if (turn.isQueued == true) 0.6f else 1f).clip(RoundedCornerShape(20.dp)).then(holdable).background(MaterialTheme.colorScheme.primaryContainer).padding(horizontal = 14.dp, vertical = 10.dp)) {
                        Text(turn.turnText, color = MaterialTheme.colorScheme.onPrimaryContainer)
                    }
                }
            }
            "tool" -> CodingToolTurnView(turn, onWantToolDetail)
            else -> Box(holdable) { CodingMarkdown(turn.turnText) }
        }
        if (turn.files.isNotEmpty()) CodingTurnFiles(turn.files, isTrailing = isPerson)
        if (turn.isQueued == true) Text(stringResource(R.string.coding_queued), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

/**
 * A turn's pictures as previews in a row, which open in the lightbox, and its files as the feed's file rows, which open
 * in the app's viewer (a PDF, text) or in another app (a video, a sound). A preview is read once its turn is drawn, and
 * a file only when it is opened. TeaNode artifacts use the conversation's artifact viewer.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun CodingTurnFiles(files: List<HerdrTurnFile>, isTrailing: Boolean, shouldShowFileDates: Boolean = false) {
    val connection = LocalConnection.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val snackbar = LocalSnackbar.current
    var openPicture by remember { mutableStateOf<HerdrTurnFile?>(null) }
    var openArtifact by remember { mutableStateOf<AgentFile?>(null) }
    val pictures = files.filter { file -> file.isPicture }
    Column(Modifier.fillMaxWidth().padding(start = if (isTrailing) 56.dp else 4.dp), horizontalAlignment = if (isTrailing) Alignment.End else Alignment.Start, verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (pictures.isNotEmpty()) {
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                for (file in pictures) {
                    FeedMediaImage(
                        file.thumbnailUrl, file.fileName,
                        Modifier.size(112.dp).clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.surfaceContainerHighest)
                            .clickable(role = Role.Button) { openPicture = file },
                    )
                }
            }
        }
        for (file in files.filter { file -> !file.isPicture }) {
            val typeText = fileTypeTextOf(file.fileContentType).ifEmpty { stringResource(R.string.feed_file_type_unknown) }
            val detailText = if (file.fileByteCount > 0) stringResource(R.string.feed_file_type_and_size, typeText, byteCountText(file.fileByteCount.toInt())) else typeText
            val details = if (shouldShowFileDates) (listOf(detailText) + codingFileDates(file)).joinToString("\n") else detailText
            ServerFileRow(file.fileName, details) {
                val artifact = file.artifactFile()
                if (artifact != null) {
                    openArtifact = artifact
                    return@ServerFileRow
                }
                if (ServerFileViewer.showIfViewable(file.fileUrl, file.fileName, file.fileContentType)) return@ServerFileRow
                scope.launch { runCatching { openServerFileInAnotherApp(context, connection, file.fileUrl, file.fileName, file.fileContentType) }.onFailure { failure -> snackbar.showError(failure) } }
            }
        }
    }
    openPicture?.let { file -> PictureLightbox(file.fileUrl, file.fileName, file.fileUrl, onClose = { openPicture = null }) }
    openArtifact?.let { file ->
        ModalBottomSheet(onDismissRequest = { openArtifact = null }) {
            ArtifactCard(file, Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
        }
    }
}

@Composable
private fun codingFileDates(file: HerdrTurnFile): List<String> {
    val context = LocalContext.current
    fun formattedTimestamp(timestamp: String?): String? = timestamp?.let(::feedEpochMS)?.let { epochMS ->
        DateUtils.formatDateTime(
            context, epochMS,
            DateUtils.FORMAT_SHOW_DATE or DateUtils.FORMAT_SHOW_TIME or DateUtils.FORMAT_SHOW_YEAR or DateUtils.FORMAT_ABBREV_MONTH,
        )
    }
    val createdAt = formattedTimestamp(file.fileCreatedAt)
    val modifiedAt = formattedTimestamp(file.fileModifiedAt)
    return listOfNotNull(
        if (createdAt != null) stringResource(R.string.coding_file_created_at, createdAt) else null,
        if (modifiedAt != null) stringResource(R.string.coding_file_modified_at, modifiedAt) else null,
    )
}

private fun HerdrTurnFile.artifactFile(): AgentFile? {
    val attachmentId = herdrFileReference.removePrefix("artifact:")
    if (attachmentId == herdrFileReference || attachmentId.isEmpty() || !attachmentId.all { character -> character.isLetterOrDigit() } ||
        fileUrl != "/api/v1/agent/attachments/$attachmentId"
    ) return null
    val artifactKind = when (fileContentType.substringBefore(';')) {
        "text/html" -> "html"
        "image/svg+xml" -> "svg"
        "text/markdown" -> "markdown"
        else -> return null
    }
    return AgentFile(attachmentId, fileName, fileContentType, fileByteCount.toInt(), "", artifactKind, photoId = null)
}

/** A tool call: one line, which opens, when the read gave them, to the tool's whole input and what it answered. */
@Composable
private fun CodingToolTurnView(turn: HerdrTurn, onWantDetail: () -> Unit) {
    var isOpen by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 4.dp)) {
        Row(
            Modifier.fillMaxWidth().then(if (turn.hasToolDetail) Modifier.clickable(role = Role.Button) { isOpen = !isOpen; if (isOpen && !turn.isToolDetailLoaded) onWantDetail() } else Modifier),
            verticalAlignment = Alignment.Top,
        ) {
            Text(
                turn.turnText, style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace), color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = if (isOpen) Int.MAX_VALUE else 2, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis, modifier = Modifier.weight(1f),
            )
            if (turn.hasToolDetail) Icon(if (isOpen) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore, null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (isOpen) {
            Column(Modifier.padding(top = 6.dp).fillMaxWidth().background(MaterialTheme.colorScheme.surfaceContainerHigh, RoundedCornerShape(10.dp)).padding(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                if (!turn.isToolDetailLoaded) Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) { CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) }
                turn.toolInputText?.takeIf { text -> text.isNotEmpty() }?.let { text -> ToolDetail(stringResource(R.string.coding_tool_input), text) }
                turn.toolResultText?.takeIf { text -> text.isNotEmpty() }?.let { text -> ToolDetail(stringResource(R.string.coding_tool_result), text) }
            }
        }
    }
}

@Composable
private fun ToolDetail(title: String, text: String) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(title, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        SelectionContainer { Text(text, style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace)) }
    }
}

// The screen

private val terminalBackground = Color(0xFF1E1E1E)
private val terminalText = Color(0xFFD4D4D4)

/** The screen as the program in the pane colored it, on a terminal's dark ground whatever the app's appearance. */
@Composable
private fun CodingScreenText(session: HerdrSession, screenText: String, isRead: Boolean, onAnswer: (CodingQuestion, List<CodingQuestion.Option>, String?) -> Unit, onKey: (String) -> Unit) {
    val colored = remember(screenText) { coloredScreen(screenText) }
    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Box(Modifier.horizontalScroll(rememberScrollState()).background(terminalBackground, RoundedCornerShape(8.dp)).padding(10.dp)) {
                SelectionContainer { Text(colored, style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace), softWrap = false) }
            }
            CodingScreenKeys(session.id, session.herdrSessionState == "idle", onKey)
            CodingQuestionCard(session, onAnswer)
        }
        if (!isRead) LoadingState()
    }
}

internal fun coloredScreen(text: String): AnnotatedString = buildAnnotatedString {
    for (run in terminalRuns(text)) {
        var foreground = run.foreground?.let { color -> Color(color.red, color.green, color.blue) } ?: terminalText
        var background = run.background?.let { color -> Color(color.red, color.green, color.blue) }
        if (run.isInverse) {
            val swapped = background ?: terminalBackground
            background = foreground
            foreground = swapped
        }
        val style = SpanStyle(
            color = if (run.isDim) foreground.copy(alpha = 0.6f) else foreground,
            background = background ?: Color.Unspecified,
            fontWeight = if (run.isBold) FontWeight.Bold else null,
            fontStyle = if (run.isItalic) FontStyle.Italic else null,
            textDecoration = if (run.isUnderlined) TextDecoration.Underline else null,
        )
        withStyle(style) { append(run.text) }
    }
}

// The question

/**
 * The question a session waits on, with its options as rows to choose: one press answers, or with several allowed the
 * chosen ones are sent together. An option that takes typed text has a field.
 */
@Composable
internal fun CodingAnswerCard(question: CodingQuestion, onAnswer: (List<CodingQuestion.Option>, String?) -> Unit) {
    val draft = CodingTeamModel.of(LocalConnection.current).draft(question)
    val chosen = draft.chosen
    val typed = draft.text
    val isAnswering = draft.isBusy
    val isShowingDetails = draft.isShowingDetails

    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(Icons.Outlined.Terminal, null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(18.dp))
            Text(
                listOf(question.codingAgentName, question.sessionName).filter { part -> part.isNotEmpty() }.joinToString(" · "),
                style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis, modifier = Modifier.padding(start = 6.dp).weight(1f),
            )
            TextButton(onClick = { draft.isShowingDetails = !isShowingDetails }) {
                Text(stringResource(if (isShowingDetails) R.string.coding_hide_details else R.string.coding_details))
            }
        }
        Text(question.headline, maxLines = if (isShowingDetails) 3 else Int.MAX_VALUE, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
        if (isShowingDetails) {
            Box(Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.surfaceContainerHighest, RoundedCornerShape(10.dp)).padding(10.dp)) {
                SelectionContainer { Text(question.shownText, style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace)) }
            }
        }
        Column {
            question.choices.forEachIndexed { index, option ->
                if (index > 0) HorizontalDivider()
                Row(
                    Modifier.fillMaxWidth().clickable(role = Role.Button, enabled = !isAnswering) {
                        if (question.isMultipleChoice) {
                            draft.chosen = if (chosen.contains(option.optionNumber)) chosen - option.optionNumber else chosen + option.optionNumber
                        } else {
                            onAnswer(listOf(option), null)
                        }
                    }.padding(vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (question.isMultipleChoice) Checkbox(checked = chosen.contains(option.optionNumber), onCheckedChange = null, modifier = Modifier.padding(end = 12.dp))
                    Column(Modifier.weight(1f)) {
                        Text(option.optionLabel, style = MaterialTheme.typography.bodyLarge)
                        if (option.optionDescription.isNotEmpty()) Text(option.optionDescription, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
        if (question.isMultipleChoice) {
            Button(
                onClick = { onAnswer(question.choices.filter { option -> chosen.contains(option.optionNumber) }, null) },
                enabled = chosen.isNotEmpty() && !isAnswering, modifier = Modifier.fillMaxWidth(),
            ) { Text(stringResource(R.string.coding_answer_with_these)) }
        }
        if (question.options.any { option -> option.herdrOptionKind == "freeText" }) {
            OutlinedTextField(typed, { draft.text = it }, Modifier.fillMaxWidth(), enabled = !isAnswering, placeholder = { Text(stringResource(R.string.coding_type_an_answer)) }, minLines = 1, maxLines = 4)
            OutlinedButton(onClick = { onAnswer(emptyList(), typed.trim()) }, enabled = typed.trim().isNotEmpty() && !isAnswering, modifier = Modifier.fillMaxWidth()) {
                Text(stringResource(R.string.coding_answer))
            }
        }
    }
}

// The composer

/**
 * Where the person types into a session: a field with the words, adding files and sending. It is off while the session
 * asks, since a typed line would answer the question by accident.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun CodingComposer(
    draft: String,
    onDraftChange: (String) -> Unit,
    pendingFiles: List<PendingFile>,
    onFilesAdded: (List<PendingFile>) -> Unit,
    onFileRemoved: (Int) -> Unit,
    isSending: Boolean,
    isDisabled: Boolean,
    onSend: () -> Unit,
    dictation: Dictation? = null,
    suggestedText: String = "",
    isWorking: Boolean = false,
    isInterrupting: Boolean = false,
    onInterrupt: () -> Unit = {},
) {
    val context = LocalContext.current
    val connection = LocalConnection.current
    val snackbar = LocalSnackbar.current
    val dictationInUse = dictation ?: remember { Dictation(context) }
    // The rate the server's voice takes; null while it is not known to offer voice, which hides the microphone.
    var dictationSampleRate by remember { mutableStateOf<Int?>(null) }
    LaunchedEffect(connection) {
        val voice = runCatching { connection.voiceAvailability() }.getOrNull()
        if (voice != null && voice.isVoiceAvailable) dictationSampleRate = voice.sampleRate ?: 24_000
    }
    val microphonePermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { isGranted ->
        if (!isGranted) snackbar.showProblem(context.getString(R.string.chats_microphone_not_allowed))
    }
    // Sending, a question arriving, leaving the app or the screen all end dictating; the words already in the field stay.
    LaunchedEffect(isSending, isDisabled) {
        if (CodingDictation.shouldStop(isSending, isDisabled, isInFront = true)) dictationInUse.stop()
    }
    LifecycleResumeEffect(dictationInUse) {
        onPauseOrDispose { dictationInUse.stop() }
    }
    DisposableEffect(dictationInUse) { onDispose { dictationInUse.stop() } }
    LaunchedEffect(dictationInUse.problemText) {
        dictationInUse.problemText?.let { text ->
            snackbar.showProblem(text)
            dictationInUse.problemText = null
        }
    }
    val latestDraft by rememberUpdatedState(draft)
    val hasMessage = draft.isNotBlank() || pendingFiles.isNotEmpty()
    val canSend = !isDisabled && !isSending && hasMessage
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { addresses ->
        onFilesAdded(addresses.mapNotNull { address -> readPendingFile(context, address, pendingFiles.size + addresses.indexOf(address)) })
    }
    // A picture from the camera is written to the app's cache first (the chat's file provider), then read as a file.
    var cameraTarget by remember { mutableStateOf<java.io.File?>(null) }
    val camera = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { isTaken ->
        val target = cameraTarget
        if (isTaken && target != null) {
            val address = androidx.core.content.FileProvider.getUriForFile(context, "${context.packageName}.chatfiles", target)
            readPendingFile(context, address, pendingFiles.size)?.let { file -> onFilesAdded(listOf(file)) }
        }
        target?.delete()
    }
    var isAttachMenuOpen by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().imePadding().padding(horizontal = 12.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (pendingFiles.isNotEmpty()) {
            Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                pendingFiles.forEach { file ->
                    AssistChip(
                        onClick = { onFileRemoved(file.id) }, label = { Text(file.name, maxLines = 1) },
                        trailingIcon = { Icon(Icons.Outlined.Close, stringResource(R.string.coding_remove_file), Modifier.size(16.dp)) },
                    )
                }
            }
        }
        // What the coding agent suggests to say next; tapped, it stands in the field, to be changed or sent.
        if (suggestedText.isNotEmpty() && draft.isEmpty() && !isDisabled && !isSending) {
            SuggestionChip(onClick = { onDraftChange(suggestedText) }, label = { Text(suggestedText, Modifier.padding(vertical = 8.dp)) })
        }
        // The words being heard, until they are final and join the field.
        if (dictationInUse.captionText.isNotEmpty()) {
            Text(dictationInUse.captionText, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, modifier = Modifier.padding(horizontal = 16.dp))
        }
        Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            Box {
                IconButton(onClick = { isAttachMenuOpen = true }, enabled = !isDisabled) {
                    Icon(Icons.Outlined.AttachFile, contentDescription = stringResource(R.string.coding_add_files))
                }
                DropdownMenu(isAttachMenuOpen, { isAttachMenuOpen = false }) {
                    DropdownMenuItem(text = { Text(stringResource(R.string.coding_photo_library)) }, onClick = { isAttachMenuOpen = false; picker.launch("image/*") })
                    DropdownMenuItem(text = { Text(stringResource(R.string.coding_camera)) }, onClick = {
                        isAttachMenuOpen = false
                        val directory = java.io.File(context.cacheDir, "chat-files").apply { mkdirs() }
                        val target = java.io.File(directory, "coding-picture-${System.currentTimeMillis()}.jpg")
                        cameraTarget = target
                        runCatching { camera.launch(androidx.core.content.FileProvider.getUriForFile(context, "${context.packageName}.chatfiles", target)) }
                    })
                    DropdownMenuItem(text = { Text(stringResource(R.string.coding_files)) }, onClick = { isAttachMenuOpen = false; picker.launch("*/*") })
                    // A picture copied elsewhere, a screenshot say, attached as the dashboard attaches a pasted one.
                    val clipboard = context.getSystemService(android.content.ClipboardManager::class.java)
                    val pastedAddress = clipboard?.primaryClip?.takeIf { clip -> clip.itemCount > 0 && clip.description.hasMimeType("image/*") }?.getItemAt(0)?.uri
                    if (pastedAddress != null) {
                        DropdownMenuItem(text = { Text(stringResource(R.string.coding_paste_picture)) }, onClick = {
                            isAttachMenuOpen = false
                            readPendingFile(context, pastedAddress, pendingFiles.size)?.let { file -> onFilesAdded(listOf(file)) }
                        })
                    }
                }
            }
            OutlinedTextField(
                value = draft, onValueChange = onDraftChange, modifier = Modifier.weight(1f), enabled = !isDisabled,
                placeholder = { Text(stringResource(if (isDisabled) R.string.coding_answer_first else R.string.coding_type_instruction)) },
                minLines = 1, maxLines = 8, shape = RoundedCornerShape(24.dp),
            )
            val sampleRate = dictationSampleRate
            if (CodingDictation.isMicrophoneShown(sampleRate, isDisabled) && sampleRate != null) {
                IconButton(onClick = {
                    if (!dictationInUse.hasPermission()) {
                        microphonePermission.launch(Manifest.permission.RECORD_AUDIO)
                    } else {
                        dictationInUse.toggle({ latestDraft }, onDraftChange, Dictation.Place.Coding, connection, sampleRate)
                    }
                }) {
                    Icon(
                        Icons.Outlined.Mic, contentDescription = stringResource(if (dictationInUse.isDictating) R.string.chats_stop_dictating else R.string.chats_dictate),
                        tint = if (dictationInUse.isDictating) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            if (isWorking) {
                val interruptLabel = stringResource(R.string.coding_interrupt)
                TooltipBox(
                    positionProvider = TooltipDefaults.rememberPlainTooltipPositionProvider(),
                    tooltip = { PlainTooltip { Text(interruptLabel) } },
                    state = rememberTooltipState(),
                ) {
                    FilledTonalIconButton(onClick = onInterrupt, enabled = !isInterrupting,
                        modifier = Modifier.semantics { contentDescription = interruptLabel }) {
                        if (isInterrupting) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                        else Icon(Icons.Outlined.StopCircle, contentDescription = null)
                    }
                }
            }
            if (!isWorking || hasMessage) {
                FilledTonalIconButton(onClick = onSend, enabled = canSend) {
                    if (isSending) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) else Icon(Icons.AutoMirrored.Outlined.Send, contentDescription = stringResource(R.string.coding_send))
                }
            }
        }
    }
}

internal fun readPendingFile(context: Context, address: Uri, id: Int): PendingFile? = runCatching {
    val resolver = context.contentResolver
    val name = resolver.query(address, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor -> if (cursor.moveToFirst()) cursor.getString(0) else null }
        ?: "file-$id"
    val data = resolver.openInputStream(address)?.use { stream -> stream.readBytes() } ?: return null
    PendingFile(id, name, resolver.getType(address) ?: "application/octet-stream", data)
}.getOrNull()
