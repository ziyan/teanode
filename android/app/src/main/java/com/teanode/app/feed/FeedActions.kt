package com.teanode.app.feed

import com.teanode.app.chats.ChatsHooks
import com.teanode.app.coding.codingProjectRoute
import com.teanode.app.coding.codingSessionRoute
import com.teanode.app.shell.AppLinkOpener
import com.teanode.app.shell.AppNavigator
import com.teanode.app.shell.Routes
import com.teanode.kit.AppSection
import com.teanode.kit.chats.AgentReference
import com.teanode.kit.feed.AgentFeedChoice
import com.teanode.kit.feed.AgentFeedChoiceRole
import com.teanode.kit.feed.AgentFeedItemView
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

/**
 * FeedActions is what a person does with a card, wired to where it goes (ios FeedList): an action or dismiss choice is
 * sent to the server by the [model]; Discuss and a discuss choice open the main conversation with the card on a chip in
 * its box, so what the person says next is about the card and the agent reads it; an open choice opens the coding
 * session the card is about, or the Coding part.
 */
class FeedActions(
    val model: FeedModel,
    private val scope: CoroutineScope,
    private val navigator: AppNavigator,
    private val linkOpener: AppLinkOpener,
) {
    fun isBusy(item: AgentFeedItemView): Boolean = model.busyFeedItemIds.containsKey(item.feedItemId)

    fun choose(item: AgentFeedItemView, choice: AgentFeedChoice) {
        when (choice.role) {
            AgentFeedChoiceRole.Discuss -> discuss(item)
            AgentFeedChoiceRole.Open -> open(item)
            AgentFeedChoiceRole.Action, AgentFeedChoiceRole.Dismiss -> model.choose(item, choice)
        }
    }

    fun discuss(item: AgentFeedItemView) {
        scope.launch { if (model.discuss(item)) ChatsHooks.askAbout(navigator, AgentReference.feedItem(item.feedItemId, item.title)) }
    }

    /** The main conversation, where an action choice is carried out; it needs no server call. */
    fun openMainChat() {
        navigator.navigate(Routes.child(AppSection.Agent, "main"))
    }

    fun open(item: AgentFeedItemView) {
        val projectId = item.codingProjectId
        if (projectId != null) return navigator.openInSection(AppSection.Coding, codingProjectRoute(projectId))
        val place = item.codingSessionPlace
        if (place != null) navigator.openInSection(AppSection.Coding, codingSessionRoute(place.first, place.second)) else navigator.openSection(AppSection.Coding)
    }

    fun openProject(projectId: String) = navigator.openInSection(AppSection.Coding, codingProjectRoute(projectId))

    fun askProjectLead(projectId: String) = navigator.openInSection(AppSection.Coding, codingProjectRoute(projectId, shouldFocusLead = true))

    fun openGoals() = navigator.openSection(AppSection.Goals)

    fun followLink(address: String) = linkOpener.followLink(address)
}
