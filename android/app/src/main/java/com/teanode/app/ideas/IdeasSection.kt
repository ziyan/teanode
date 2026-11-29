package com.teanode.app.ideas

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.clickable
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.goals.ChatHandoff
import com.teanode.app.session.LocalConnection
import com.teanode.app.shell.LocalAppNavigator
import com.teanode.app.ui.components.LocalSnackbar
import com.teanode.app.ui.components.TeaNodeRow
import com.teanode.app.ui.components.TeaNodeSectionHeader
import com.teanode.app.ui.components.rememberLoad
import com.teanode.kit.Connection
import com.teanode.app.ui.components.LoadState
import com.teanode.kit.ideas.IdeaEntry
import com.teanode.kit.ideas.IdeaList
import com.teanode.kit.ideas.allIdeas
import com.teanode.kit.ideas.setIdeaStatus
import com.teanode.kit.ideas.startIdea
import kotlinx.coroutines.launch

/**
 * GoalIdeas is what the Ideas section of the Goals screen holds and does (ios IdeasView.swift, IdeasSection): the
 * ideas read from the server, and trying, dismissing, finishing or restoring one. Trying one starts a conversation of
 * its own and sends the request it opens with; nothing starts before that.
 */
class GoalIdeas(
    val ideas: LoadState<IdeaList>,
    val isBusy: Boolean,
    val isShowingHistory: Boolean,
    val start: (IdeaEntry) -> Unit,
    val setStatus: (IdeaEntry, String) -> Unit,
    val openConversation: (String) -> Unit,
    val toggleHistory: () -> Unit,
) {
    /** Whether there is an idea to show, on offer or in the history; with none the section draws nothing. */
    val isShown: Boolean get() = ideas.value?.ideas?.isNotEmpty() == true
}

@Composable
fun rememberGoalIdeas(): GoalIdeas {
    val connection = LocalConnection.current
    val navigator = LocalAppNavigator.current
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    val language = Connection.shownLanguage()
    val ideas = rememberLoad { connection.allIdeas(language) }
    var isBusy by remember { mutableStateOf(false) }
    var isShowingHistory by remember { mutableStateOf(false) }
    val saidDismissed = stringResource(R.string.ideas_said_dismissed)
    val saidDone = stringResource(R.string.ideas_said_done)
    val saidRestored = stringResource(R.string.ideas_said_restored)

    /** Says what became of an idea: done, dismissed, or open again. */
    fun setStatus(idea: IdeaEntry, ideaStatus: String) {
        val said = when (ideaStatus) {
            "dismissed" -> saidDismissed
            "done" -> saidDone
            else -> saidRestored
        }
        scope.launch {
            try {
                connection.setIdeaStatus(idea.id, ideaStatus)
                snackbar.show(said)
                ideas.refresh()
            } catch (failure: Exception) {
                snackbar.showError(failure)
            }
        }
    }

    /** Starts the idea in a conversation of its own and opens it, which sends the request the idea opens with. */
    fun start(idea: IdeaEntry) {
        isBusy = true
        scope.launch {
            try {
                val started = connection.startIdea(idea.id, null, language)
                val conversationId = started.conversationId
                if (conversationId != null) ChatHandoff.open(navigator, conversationId, started.openingRequest)
            } catch (failure: Exception) {
                snackbar.showError(failure)
            }
            isBusy = false
        }
    }

    return GoalIdeas(
        ideas = ideas,
        isBusy = isBusy,
        isShowingHistory = isShowingHistory,
        start = ::start,
        setStatus = ::setStatus,
        openConversation = { conversationId -> ChatHandoff.open(navigator, conversationId) },
        toggleHistory = { isShowingHistory = !isShowingHistory },
    )
}

/**
 * The Ideas section of the Goals list: ideas found for the person in their own mail and memory first, then the
 * catalog's, and a row at the end that shows what became of the rest.
 */
fun LazyListScope.ideasSection(goalIdeas: GoalIdeas) {
    val list = goalIdeas.ideas.value ?: return
    if (!goalIdeas.isShown) return
    item(key = "ideas-header") { TeaNodeSectionHeader(stringResource(R.string.ideas_title)) }
    item(key = "ideas-hint") {
        Text(
            stringResource(R.string.ideas_hint),
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
    val offered = list.forYou + list.byCategory.flatMap { group -> group.ideas }
    items(offered, key = { idea -> "idea-${idea.id}" }) { idea ->
        OpenIdeaRow(idea, goalIdeas.isBusy, onTry = { goalIdeas.start(idea) }, onDismiss = { goalIdeas.setStatus(idea, "dismissed") })
    }
    if (list.history.isEmpty()) return
    item(key = "ideas-past") {
        TeaNodeRow(
            headline = if (goalIdeas.isShowingHistory) stringResource(R.string.ideas_past_hide) else stringResource(R.string.ideas_past, list.history.size),
            onClick = goalIdeas.toggleHistory,
        )
    }
    if (goalIdeas.isShowingHistory) {
        items(list.history, key = { idea -> "history-${idea.id}" }) { idea ->
            HistoryIdeaRow(idea, goalIdeas.openConversation, onDone = { done -> goalIdeas.setStatus(done, "done") }, onRestore = { restored -> goalIdeas.setStatus(restored, "open") })
        }
    }
}

/** An open idea: its emoji, headline, body and what prompted it, with "Try it" on the tap and Dismiss in the menu. */
@Composable
private fun OpenIdeaRow(idea: IdeaEntry, isBusy: Boolean, onTry: () -> Unit, onDismiss: () -> Unit) {
    var isMenuOpen by remember { mutableStateOf(false) }
    val tryLabel = stringResource(R.string.ideas_try_it)
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, enabled = !isBusy, onClickLabel = tryLabel, onClick = onTry).padding(horizontal = 16.dp, vertical = 10.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Text(idea.emoji ?: "💡", style = MaterialTheme.typography.headlineSmall)
        androidx.compose.foundation.layout.Column(Modifier.weight(1f)) {
            Text(idea.headline, style = MaterialTheme.typography.bodyLarge)
            idea.body?.takeIf { text -> text.isNotEmpty() }?.let { text ->
                Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 3, overflow = TextOverflow.Ellipsis)
            }
            idea.suggestionReason?.takeIf { text -> text.isNotEmpty() }?.let { text ->
                Text(text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.outline, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
        }
        Icon(Icons.Outlined.ArrowUpward, contentDescription = tryLabel, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 4.dp).size(20.dp))
        androidx.compose.foundation.layout.Box {
            IconButton(onClick = { isMenuOpen = true }) { Icon(Icons.Outlined.MoreVert, contentDescription = stringResource(R.string.ideas_more_actions)) }
            DropdownMenu(expanded = isMenuOpen, onDismissRequest = { isMenuOpen = false }) {
                DropdownMenuItem(text = { Text(stringResource(R.string.ideas_dismiss)) }, onClick = {
                    isMenuOpen = false
                    onDismiss()
                })
            }
        }
    }
}

/**
 * What became of an idea; a tap opens the conversation that carried it out while it is still there, as the
 * dashboard's history does. The server forgets the conversation when it is deleted.
 */
@Composable
private fun HistoryIdeaRow(idea: IdeaEntry, onOpenConversation: (String) -> Unit, onDone: (IdeaEntry) -> Unit, onRestore: (IdeaEntry) -> Unit) {
    var isMenuOpen by remember { mutableStateOf(false) }
    val conversationId = idea.startedConversationId?.takeIf { id -> id.isNotEmpty() }
    TeaNodeRow(
        headline = idea.headline,
        supporting = IdeaWords.status(idea.ideaStatus),
        leading = { Text(idea.emoji ?: "💡", style = MaterialTheme.typography.titleLarge) },
        onClick = conversationId?.let { id -> { onOpenConversation(id) } },
        trailing = if (idea.ideaStatus == "started" || idea.canRestore) {
            {
                androidx.compose.foundation.layout.Box {
                    IconButton(onClick = { isMenuOpen = true }) { Icon(Icons.Outlined.MoreVert, contentDescription = stringResource(R.string.ideas_more_actions)) }
                    DropdownMenu(expanded = isMenuOpen, onDismissRequest = { isMenuOpen = false }) {
                        if (idea.ideaStatus == "started") {
                            DropdownMenuItem(text = { Text(stringResource(R.string.ideas_done)) }, onClick = {
                                isMenuOpen = false
                                onDone(idea)
                            })
                        }
                        if (idea.canRestore) {
                            DropdownMenuItem(text = { Text(stringResource(R.string.ideas_restore)) }, onClick = {
                                isMenuOpen = false
                                onRestore(idea)
                            })
                        }
                    }
                }
            }
        } else {
            null
        },
    )
}

/** IdeaWords are an idea's category and status, as the dashboard says them. */
object IdeaWords {
    @Composable
    fun category(ideaCategory: String): String = when (ideaCategory) {
        "assistant" -> stringResource(R.string.ideas_category_assistant)
        "family" -> stringResource(R.string.ideas_category_family)
        "fun" -> stringResource(R.string.ideas_category_fun)
        "health" -> stringResource(R.string.ideas_category_health)
        "home" -> stringResource(R.string.ideas_category_home)
        "mail" -> stringResource(R.string.ideas_category_mail)
        "money" -> stringResource(R.string.ideas_category_money)
        "paperwork" -> stringResource(R.string.ideas_category_paperwork)
        "shopping" -> stringResource(R.string.ideas_category_shopping)
        "travel" -> stringResource(R.string.ideas_category_travel)
        "work" -> stringResource(R.string.ideas_category_work)
        else -> ideaCategory
    }

    @Composable
    fun status(ideaStatus: String): String = when (ideaStatus) {
        "done" -> stringResource(R.string.ideas_status_done)
        "dismissed" -> stringResource(R.string.ideas_status_dismissed)
        "started" -> stringResource(R.string.ideas_status_started)
        "expired" -> stringResource(R.string.ideas_status_expired)
        else -> ideaStatus
    }
}
