package com.teanode.app.feed

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.teanode.app.R
import com.teanode.app.chats.MarkdownView
import com.teanode.app.coding.CodingProjectActivityGraph
import com.teanode.app.coding.CodingProjectProgress
import com.teanode.app.coding.CodingProjectSteps
import com.teanode.app.coding.inlineMarkdown
import com.teanode.app.coding.shortMomentText
import com.teanode.app.session.LocalConnection
import com.teanode.app.ui.components.LocalSnackbar
import com.teanode.kit.coding.answerProjectQuestion
import com.teanode.kit.coding.postponeProjectQuestion
import com.teanode.kit.feed.AgentFeedItemView
import com.teanode.kit.feed.FeedProject
import com.teanode.kit.feed.FeedProjectQuestion
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

/** A project's status in the feed, in the order its lead's update is read. */
@Composable
internal fun FeedProjectStatus(project: FeedProject, item: AgentFeedItemView, actions: FeedActions) {
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        project.progressFraction?.let { fraction ->
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("${(fraction * 100).roundToInt()}%", style = MaterialTheme.typography.displaySmall, fontWeight = FontWeight.Bold)
                val points = ((project.progressChange ?: 0f) * 100).roundToInt()
                if (points != 0) Text(
                    stringResource(R.string.feed_project_change, if (points > 0) "+$points" else "$points",
                        project.changeSinceAt?.let { shortMomentText(it) }.orEmpty()),
                    style = MaterialTheme.typography.titleSmall, color = if (points > 0) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            CodingProjectProgress(fraction, project.progressChange)
        }
        if (project.headlineText.isNotEmpty()) Text(inlineMarkdown(project.headlineText), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
        else if (item.body.isNotEmpty()) MarkdownView(item.body)
        if (project.projectSteps.isNotEmpty()) CodingProjectSteps(project.projectSteps)
        if (item.plainCardMedia.isNotEmpty()) FeedMediaBlock(item.plainCardMedia, actions)
        if (project.finishedCount > 0 || project.finishedItems.isNotEmpty()) {
            Text(stringResource(R.string.feed_project_finished_since, project.changeSinceAt?.let { shortMomentText(it) }.orEmpty()),
                style = MaterialTheme.typography.titleSmall)
            project.finishedItems.forEach { finished ->
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text("✓", color = MaterialTheme.colorScheme.primary)
                    Text(finished.itemTitle, modifier = Modifier.weight(1f))
                    if (finished.itemLabel.isNotEmpty()) TextButton(onClick = { actions.followLink(finished.itemUrl) }, enabled = finished.itemUrl.isNotEmpty()) {
                        Text(finished.itemLabel)
                    }
                }
            }
            val extra = project.finishedCount - project.finishedItems.size
            if (extra > 0) Text(stringResource(R.string.feed_project_more, extra), color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        project.activity?.let { activity -> CodingProjectActivityGraph(activity, postedAt = item.postedAt) }
        project.question?.let { question -> FeedProjectQuestionCard(question, actions) }
        if (project.nextText.isNotEmpty()) Text(stringResource(R.string.feed_project_next, project.nextText))
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(onClick = { actions.openProject(project.projectId) }) { Text(stringResource(R.string.feed_project_open)) }
            OutlinedButton(onClick = { actions.askProjectLead(project.projectId) }) { Text(stringResource(R.string.feed_project_ask_lead)) }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun FeedProjectQuestionCard(question: FeedProjectQuestion, actions: FeedActions) {
    val connection = LocalConnection.current
    val snackbar = LocalSnackbar.current
    val scope = rememberCoroutineScope()
    var replyText by remember(question.questionId) { mutableStateOf("") }
    var isReplying by remember(question.questionId) { mutableStateOf(false) }
    var isSending by remember(question.questionId) { mutableStateOf(false) }
    fun act(answer: String?) {
        if (isSending) return
        isSending = true
        scope.launch {
            try {
                if (answer == null) connection.postponeProjectQuestion(question.questionId)
                else connection.answerProjectQuestion(question.questionId, answer)
                actions.model.refresh()
            } catch (error: Throwable) {
                snackbar.showError(error)
            } finally {
                isSending = false
            }
        }
    }
    Column(Modifier.fillMaxWidth().padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(question.questionText, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
        if (question.questionDetail.isNotEmpty()) Text(question.questionDetail, style = MaterialTheme.typography.bodySmall)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            question.answerButtons.forEach { option ->
                if (option == question.suggestedAnswer) Button(onClick = { act(option) }, enabled = !isSending) { Text(option) }
                else OutlinedButton(onClick = { act(option) }, enabled = !isSending) { Text(option) }
            }
            OutlinedButton(onClick = { isReplying = !isReplying }) { Text(stringResource(R.string.feed_project_reply)) }
            OutlinedButton(onClick = { act(null) }, enabled = !isSending) { Text(stringResource(R.string.feed_project_later)) }
        }
        if (isReplying) {
            OutlinedTextField(replyText, onValueChange = { replyText = it }, modifier = Modifier.fillMaxWidth(),
                label = { Text(stringResource(R.string.feed_project_reply)) })
            Button(onClick = { act(replyText.trim()) }, enabled = replyText.isNotBlank() && !isSending) { Text(stringResource(R.string.feed_project_send)) }
        }
    }
}
