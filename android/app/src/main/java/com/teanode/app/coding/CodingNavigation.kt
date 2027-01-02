package com.teanode.app.coding

import android.net.Uri
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import com.teanode.app.shell.AppNavigator
import com.teanode.app.shell.Area
import com.teanode.app.shell.Routes
import com.teanode.kit.AppSection

private const val SESSION_ROUTE = "coding/session/{computer}/{paneId}"

private const val AGENTS_ROUTE = "coding/agents/{computer}/{paneId}"
private const val PROJECT_ROUTE = "coding/project/{projectId}"
private const val PROJECT_ASK_ROUTE = "coding/project/{projectId}/ask-lead"
private const val ASSIGN_ROUTE = "coding/assign?handoff={handoff}&account={account}&target={target}&source={source}"
private const val SETTINGS_ROUTE = "coding/project-settings?project={project}&suggested={suggested}"
private const val OPEN_ROUTE = "coding/open?project={project}"
private const val PROMPTS_ROUTE = "coding/prompts/{projectId}"
internal const val CODING_PROJECTS_ROUTE = "coding/projects"
internal const val CODING_QUESTIONS_ROUTE = "coding/questions"
internal const val CODING_SESSIONS_ROUTE = "coding/sessions"
internal const val CODING_ACCOUNTS_ROUTE = "coding/accounts"
internal const val CODING_COMPUTERS_ROUTE = "coding/computers"

/** What opens a session on the agents it started. */
internal fun codingAgentsRoute(computer: String, paneId: String): String = "coding/agents/${Uri.encode(computer)}/${Uri.encode(paneId)}"

/** What opens one project. */
fun codingProjectRoute(projectId: String, shouldFocusLead: Boolean = false): String =
    "coding/project/${Uri.encode(projectId)}" + if (shouldFocusLead) "/ask-lead" else ""

internal fun codingAssignRoute(isHandoff: Boolean = false, accountKey: String = "", targetKey: String = "", sourceKey: String = ""): String =
    "coding/assign?handoff=$isHandoff&account=${Uri.encode(accountKey)}&target=${Uri.encode(targetKey)}&source=${Uri.encode(sourceKey)}"

/** The settings of a project, or of a new one when [projectId] is empty, made of the sessions of [suggestedRepository] if one is given. */
internal fun codingProjectSettingsRoute(projectId: String, suggestedRepository: String = ""): String =
    "coding/project-settings?project=${Uri.encode(projectId)}&suggested=${Uri.encode(suggestedRepository)}"

/** What opens a new session, of a project when [projectId] is given. */
internal fun codingOpenRoute(projectId: String = ""): String = "coding/open?project=${Uri.encode(projectId)}"

internal fun codingForecastRoute(accountKey: String) = "coding/forecast/" + Uri.encode(accountKey)

internal fun codingInboxRoute(projectId: String) = "coding/inbox/" + Uri.encode(projectId)

internal fun codingPromptsRoute(projectId: String): String = "coding/prompts/${Uri.encode(projectId)}"

/** The routes of Coding: the team and its projects, the sessions, opening one, the reporting hooks and what a session sees. */
fun NavGraphBuilder.codingRoutes(navigator: AppNavigator) {
    composable(Routes.home(AppSection.Coding), deepLinks = Routes.deepLinks(Routes.home(AppSection.Coding))) {
        CodingSection()
    }
    composable(CODING_SESSIONS_ROUTE, deepLinks = Routes.deepLinks(CODING_SESSIONS_ROUTE)) {
        CodingSection(CodingView.Sessions, onBack = { navigator.back() })
    }
    composable("coding/forecast/{accountKey}") { entry ->
        CodingForecastScreen(entry.arguments?.getString("accountKey").orEmpty()) { navigator.back() }
    }
    composable("coding/inbox/{projectId}") { entry ->
        CodingInboxScreen(entry.arguments?.getString("projectId").orEmpty()) { navigator.back() }
    }
    composable(CODING_ACCOUNTS_ROUTE, deepLinks = Routes.deepLinks(CODING_ACCOUNTS_ROUTE)) {
        CodingAccountsScreen(onBack = { navigator.back() })
    }
    composable(CODING_COMPUTERS_ROUTE, deepLinks = Routes.deepLinks(CODING_COMPUTERS_ROUTE)) {
        CodingComputersScreen(onBack = { navigator.back() })
    }
    composable(SESSION_ROUTE, deepLinks = Routes.deepLinks(SESSION_ROUTE)) { entry ->
        val computer = entry.arguments?.getString("computer").orEmpty()
        val paneId = entry.arguments?.getString("paneId").orEmpty()
        CodingSessionScreen(initialId = "$computer/$paneId", onBack = { navigator.back() })
    }
    composable(AGENTS_ROUTE, deepLinks = Routes.deepLinks(AGENTS_ROUTE)) { entry ->
        val computer = entry.arguments?.getString("computer").orEmpty()
        val paneId = entry.arguments?.getString("paneId").orEmpty()
        CodingSessionScreen(initialId = "$computer/$paneId", onBack = { navigator.back() }, initialPart = CodingPart.Agents)
    }
    composable(PROJECT_ROUTE, deepLinks = Routes.deepLinks(PROJECT_ROUTE)) { entry ->
        CodingProjectScreen(projectId = entry.arguments?.getString("projectId").orEmpty(), onBack = { navigator.back() })
    }
    composable(PROJECT_ASK_ROUTE, deepLinks = Routes.deepLinks(PROJECT_ASK_ROUTE)) { entry ->
        CodingProjectScreen(projectId = entry.arguments?.getString("projectId").orEmpty(), onBack = { navigator.back() }, shouldFocusLead = true)
    }
    composable(ASSIGN_ROUTE, deepLinks = Routes.deepLinks(ASSIGN_ROUTE)) { entry ->
        CodingAssignScreen(
            isHandoffFirst = entry.arguments?.getString("handoff") == "true",
            accountKey = entry.arguments?.getString("account").orEmpty(),
            onBack = { navigator.back() },
            initialTargetKey = entry.arguments?.getString("target").orEmpty(),
            initialSourceKey = entry.arguments?.getString("source").orEmpty(),
        )
    }
    composable(SETTINGS_ROUTE, deepLinks = Routes.deepLinks(SETTINGS_ROUTE)) { entry ->
        CodingProjectSettingsScreen(
            projectId = entry.arguments?.getString("project").orEmpty(),
            suggestedRepository = entry.arguments?.getString("suggested").orEmpty(),
            onBack = { navigator.back() },
        )
    }
    composable(PROMPTS_ROUTE, deepLinks = Routes.deepLinks(PROMPTS_ROUTE)) { entry ->
        CodingPromptsScreen(projectId = entry.arguments?.getString("projectId").orEmpty(), onBack = { navigator.back() })
    }
    composable(CODING_PROJECTS_ROUTE, deepLinks = Routes.deepLinks(CODING_PROJECTS_ROUTE)) { CodingProjectsScreen(onBack = { navigator.back() }) }
    composable(CODING_QUESTIONS_ROUTE, deepLinks = Routes.deepLinks(CODING_QUESTIONS_ROUTE)) { CodingOneByOneScreen(onBack = { navigator.back() }) }
    composable(OPEN_ROUTE, deepLinks = Routes.deepLinks(OPEN_ROUTE)) { entry ->
        CodingOpenScreen(projectId = entry.arguments?.getString("project").orEmpty(), onBack = { navigator.back() }, onOpened = { computer, paneId ->
            navigator.back()
            navigator.navigate(codingSessionRoute(computer, paneId))
        })
    }
    composable("coding/hooks", deepLinks = Routes.deepLinks("coding/hooks")) { CodingHooksScreen(onBack = { navigator.back() }) }
    composable("coding/preview", deepLinks = Routes.deepLinks("coding/preview")) { CodingPreviewScreen(onBack = { navigator.back() }) }
}

/** What Coding plugs into the shell; listed in `Areas`. */
val codingArea = Area(
    section = AppSection.Coding,
    routes = NavGraphBuilder::codingRoutes,
    demoAnswerers = codingDemoAnswerers,
)
