import Charts
import SwiftUI
import TeaNodeKit

/// CodingAccountsOverview is every account with what it has left.
struct CodingAccountsOverview: View {
    let team: CodingTeam
    @ScaledMetric(relativeTo: .caption2) private var width: CGFloat = 56

    var body: some View {
        CodingOverviewItems(title: "Accounts", explanation: "left: week outside, 5 hours inside", itemWidth: width, itemSpacing: 4) {
            ForEach(team.accounts) { account in
                CodingAccountMiniView(account: account, accountLabelText: accountLabelText(for: account))
            }
        }
    }

    private func accountLabelText(for account: CodingAccount) -> String {
        let sameToolAccounts = team.accounts.filter { $0.accountKey != account.accountKey && $0.codingAgentKind == account.codingAgentKind }
        if !account.planName.isEmpty, sameToolAccounts.allSatisfy({ $0.planName != account.planName }) { return account.planName }
        let organizationName = account.organizationName ?? ""
        if !organizationName.isEmpty, sameToolAccounts.allSatisfy({ $0.organizationName != organizationName }) { return organizationName }
        return !account.accountEmail.isEmpty ? account.accountEmail : !organizationName.isEmpty ? organizationName : account.planName
    }
}

/// CodingComputersOverview is every computer with how busy it is.
struct CodingComputersOverview: View {
    let team: CodingTeam
    @ScaledMetric(relativeTo: .body) private var width: CGFloat = 62

    var body: some View {
        CodingOverviewItems(title: "Computers", explanation: "processor, last hour; memory below", itemWidth: width, itemSpacing: 8) {
            ForEach(team.computers) { computer in CodingComputerMiniView(computer: computer) }
        }
    }
}

/// CodingOverviewItems shares the width of the card between its items, and
/// starts another line when they do not fit beside each other.
private struct CodingOverviewItems<Items: View>: View {
    let title: LocalizedStringKey
    let explanation: LocalizedStringKey
    let itemWidth: CGFloat
    let itemSpacing: CGFloat
    @ViewBuilder let items: Items
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            heading(title, explanation: explanation)
            ViewThatFits(in: .horizontal) {
                HStack(alignment: .top, spacing: itemSpacing) {
                    items.frame(minWidth: itemWidth, idealWidth: itemWidth, maxWidth: .infinity)
                }
                LazyVGrid(columns: [GridItem(.adaptive(minimum: itemWidth), spacing: itemSpacing, alignment: .top)], alignment: .leading, spacing: 12) {
                    items
                }
            }
        }
        .padding(.vertical, 4)
    }

    private func heading(_ title: LocalizedStringKey, explanation: LocalizedStringKey) -> some View {
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 2))
            : AnyLayout(HStackLayout(alignment: .firstTextBaseline, spacing: 6))
        return layout {
            Text(title).font(.subheadline.weight(.semibold))
            Text(explanation).font(.caption2).foregroundStyle(.secondary)
        }
    }
}

private struct CodingAccountMiniView: View {
    let account: CodingAccount
    let accountLabelText: String
    @ScaledMetric(relativeTo: .body) private var size: CGFloat = 52

    private var week: CodingUsageWindow? { account.usageWindows.first(where: \.isLong) }
    private var short: CodingUsageWindow? { account.usageWindows.first(where: { !$0.isLong }) }
    private func remaining(_ window: CodingUsageWindow?) -> Double {
        guard let window else { return 0 }
        return window.hasReset ? 1 : min(1, max(0, (100 - window.usedPercent) / 100))
    }

    private func isLow(_ window: CodingUsageWindow?) -> Bool {
        guard let window else { return false }
        return !window.hasReset && window.usedPercent >= 80
    }

    var body: some View {
        VStack(spacing: 4) {
            ZStack {
                Circle().inset(by: 2.5).stroke(Color.secondary.opacity(0.18), lineWidth: 5)
                Circle().inset(by: 2.5).trim(from: 0, to: remaining(week))
                    .stroke(isLow(week) ? Color.orange : Color.accentColor.opacity(0.65), style: StrokeStyle(lineWidth: 5, lineCap: .round))
                    .rotationEffect(.degrees(-90))
                Circle().inset(by: 9.5).stroke(Color.secondary.opacity(0.18), lineWidth: 5)
                Circle().inset(by: 9.5).trim(from: 0, to: remaining(short))
                    .stroke(isLow(short) ? Color.orange : Color.accentColor, style: StrokeStyle(lineWidth: 5, lineCap: .round))
                    .rotationEffect(.degrees(-90))
                if account.isUsageLow || account.isUsedUp == true {
                    // Sized by the ring, with room between them.
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: size * 0.21))
                        .foregroundStyle(.orange)
                        .offset(y: -size * 0.02)
                } else if let left = [week, short].compactMap({ $0 }).map({ Int((remaining($0) * 100).rounded()) }).min() {
                    Text("\(left)").font(.system(size: size * 0.27, weight: .semibold).monospacedDigit())
                }
            }
            .frame(width: size, height: size)
            Text(verbatim: CodingTeam.agentName(account.codingAgentKind))
                .font(.caption2.weight(.semibold))
                .lineLimit(2)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            Text(verbatim: accountLabelText)
                .font(.caption2).foregroundStyle(.secondary).lineLimit(1)
            if account.isUsageLow || account.isUsedUp == true {
                Text("back \(CodingWords.moment(account.recoveryAt))")
                    .font(.caption2).foregroundStyle(.orange)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .frame(maxWidth: .infinity)
        .accessibilityElement(children: .combine)
    }
}

private struct CodingComputerMiniView: View {
    let computer: CodingTeamComputer
    @ScaledMetric(relativeTo: .caption2) private var graphHeight: CGFloat = 40

    private var memoryFraction: Double {
        guard let health = computer.computerHealth, let used = health.memoryUsedBytes, let total = health.memoryTotalBytes, total > 0 else { return 0 }
        return min(1, max(0, used / total))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(verbatim: computer.computerName).font(.caption.weight(.semibold)).lineLimit(1)
            if let samples = computer.computerSamples, !samples.isEmpty {
                GeometryReader { geometry in
                    let points = samples.enumerated().map { index, sample in
                        CGPoint(x: geometry.size.width * CGFloat(index) / CGFloat(max(1, samples.count - 1)),
                            y: geometry.size.height * (1 - min(100, max(0, sample.cpuUsedPercent)) / 100))
                    }
                    Path { path in
                        guard let first = points.first, let last = points.last else { return }
                        path.move(to: CGPoint(x: first.x, y: geometry.size.height))
                        path.addLine(to: first)
                        for point in points.dropFirst() { path.addLine(to: point) }
                        path.addLine(to: CGPoint(x: last.x, y: geometry.size.height))
                        path.closeSubpath()
                    }
                    .fill(Color.accentColor.opacity(0.15))
                    Path { path in
                        guard let first = points.first else { return }
                        path.move(to: first)
                        for point in points.dropFirst() { path.addLine(to: point) }
                    }
                    .stroke(Color.accentColor, lineWidth: 2)
                }
                .frame(height: graphHeight)
            } else {
                Text("No readings yet")
                    .font(.caption2).foregroundStyle(.secondary)
                    .lineLimit(3).minimumScaleFactor(0.8)
                    .frame(height: graphHeight, alignment: .bottom)
            }
            GeometryReader { geometry in
                Capsule().fill(Color.secondary.opacity(0.2))
                    .overlay(alignment: .leading) {
                        Capsule().fill(Color.accentColor.opacity(0.7)).frame(width: geometry.size.width * memoryFraction)
                    }
            }
            .frame(height: 4)
            if computer.isAnswering {
                let cpu = Int((computer.computerHealth?.cpuUsedPercent ?? 0).rounded())
                let temperature = computer.computerHealth?.temperatureCelsius.map { Int($0.rounded()) }
                Text(verbatim: temperature.map { "\(cpu)% · \($0)°" } ?? "\(cpu)%")
                    .font(.caption2).foregroundStyle(.secondary)
            } else {
                Text("offline").font(.caption2).foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .opacity(computer.isAnswering ? 1 : 0.55)
        .accessibilityElement(children: .combine)
    }
}

struct CodingTeamSummary: View {
    let team: CodingTeam
    let waitingCount: Int

    var body: some View {
        let workingCount = team.sessions.filter { $0.herdrSessionState == "working" }.count
        let pausedCount = team.projects.filter { $0.isPaused == true }.count
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) {
                if workingCount > 0 {
                    CodingCountText.make(String(localized: "\(workingCount) working"), count: workingCount, font: .footnote, isAccent: true)
                }
                if workingCount > 0 && (waitingCount > 0 || pausedCount > 0) { Text("·").foregroundStyle(.tertiary) }
                if waitingCount > 0 {
                    CodingCountText.make(String(localized: "\(waitingCount) questions for you"), count: waitingCount, font: .footnote)
                }
                if waitingCount > 0 && pausedCount > 0 { Text("·").foregroundStyle(.tertiary) }
                if pausedCount > 0 {
                    CodingCountText.make(String(localized: "\(pausedCount) paused"), count: pausedCount, font: .footnote)
                }
            }
            .fixedSize(horizontal: true, vertical: false)
            VStack(alignment: .leading, spacing: 3) { parts(workingCount: workingCount, pausedCount: pausedCount) }
        }
        .accessibilityAddTraits(.isHeader)
    }

    @ViewBuilder private func parts(workingCount: Int, pausedCount: Int) -> some View {
        if workingCount > 0 {
            CodingCountText.make(String(localized: "\(workingCount) working"), count: workingCount, font: .footnote, isAccent: true)
        }
        if waitingCount > 0 {
            CodingCountText.make(String(localized: "\(waitingCount) questions for you"), count: waitingCount, font: .footnote)
        }
        if pausedCount > 0 {
            CodingCountText.make(String(localized: "\(pausedCount) paused"), count: pausedCount, font: .footnote)
        }
    }
}

private enum CodingCountText {
    static func make(_ words: String, count: Int, font: Font, isProblem: Bool = false, isAccent: Bool = false) -> Text {
        var styled = AttributedString(words)
        styled.foregroundColor = isProblem ? .red : .secondary
        if let range = styled.range(of: String(count)) {
            styled[range].font = font.weight(.bold)
            styled[range].foregroundColor = isProblem ? .red : (isAccent ? .accentColor : .primary)
        }
        return Text(styled).font(font)
    }
}

struct CodingProjectProgressView: View {
    let fraction: Double
    let change: Double?

    var body: some View {
        let current = min(1, max(0, fraction))
        let previous = min(1, max(0, fraction - (change ?? 0)))
        GeometryReader { geometry in
            Capsule().fill(Color.secondary.opacity(0.18))
                .overlay(alignment: .leading) {
                    Capsule().fill(Color.accentColor.opacity(0.55))
                        .frame(width: geometry.size.width * min(current, previous))
                }
                .overlay(alignment: .leading) {
                    if current > previous {
                        Capsule().fill(Color.accentColor)
                            .frame(width: geometry.size.width * (current - previous))
                            .offset(x: geometry.size.width * previous)
                    }
                }
        }
        .frame(height: 8)
        .accessibilityLabel("Project progress")
        .accessibilityValue(Text("\(Int((current * 100).rounded())) percent"))
    }
}

struct CodingProjectStepsView: View {
    let steps: [CodingProjectStep]
    @ScaledMetric(relativeTo: .title3) private var markerSize: CGFloat = 24
    @ScaledMetric(relativeTo: .caption) private var rowHeight: CGFloat = 62

    var body: some View {
        GeometryReader { geometry in
            let stepWidth = max(max(64, markerSize + 16), geometry.size.width / CGFloat(max(1, steps.count)))
            ScrollView(.horizontal, showsIndicators: false) {
                ZStack(alignment: .topLeading) {
                    if steps.count > 1 {
                        Capsule()
                            .fill(Color.secondary.opacity(0.28))
                            .frame(width: stepWidth * CGFloat(steps.count - 1), height: 2)
                            .offset(x: stepWidth / 2, y: markerSize / 2)
                        if let finishedIndex = steps.lastIndex(where: { $0.stepState == "done" }), finishedIndex > 0 {
                            Capsule()
                                .fill(Color.accentColor)
                                .frame(width: stepWidth * CGFloat(finishedIndex), height: 2)
                                .offset(x: stepWidth / 2, y: markerSize / 2)
                        }
                    }
                    HStack(alignment: .top, spacing: 0) {
                        ForEach(Array(steps.enumerated()), id: \.offset) { _, step in
                            VStack(spacing: 4) {
                                Image(systemName: symbol(step.stepState))
                                    .font(.title3)
                                    .foregroundStyle(color(step.stepState))
                                    .frame(width: markerSize, height: markerSize)
                                    .background(Color(.secondarySystemGroupedBackground), in: .circle)
                                Text(verbatim: step.stepLabel)
                                    .font(.caption.weight(isCurrent(step.stepState) ? .semibold : .regular))
                                    .foregroundStyle(isCurrent(step.stepState) ? Color.primary : Color.secondary)
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                            }
                            .frame(width: stepWidth)
                            .accessibilityElement(children: .ignore)
                            .accessibilityLabel(Text(verbatim: step.stepLabel + ", " + stateName(step.stepState)))
                        }
                    }
                }
                .frame(width: stepWidth * CGFloat(steps.count), alignment: .leading)
            }
        }
        .frame(height: max(rowHeight, markerSize + 34))
    }

    private func isCurrent(_ state: String) -> Bool { state == "in_progress" || state == "waiting_for_person" }

    private func color(_ state: String) -> Color {
        switch state {
        case "done", "in_progress": .accentColor
        case "waiting_for_person": .orange
        default: .secondary
        }
    }

    private func symbol(_ state: String) -> String {
        switch state {
        case "done": "checkmark.circle.fill"
        case "in_progress": "circle.inset.filled"
        case "waiting_for_person": "questionmark.circle.fill"
        default: "circle"
        }
    }

    private func stateName(_ state: String) -> String {
        switch state {
        case "done": String(localized: "Done")
        case "in_progress": String(localized: "In progress")
        case "waiting_for_person": String(localized: "Waiting for you")
        case "not_started": String(localized: "Not started")
        default: state
        }
    }
}

struct CodingProjectOverview: View {
    let teamProject: CodingTeamProject
    var isDetailed = false
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var report: CodingProject { teamProject.project }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ViewThatFits(in: .horizontal) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    name
                    pausedLabel
                    Spacer(minLength: 4)
                    progressLabel
                }
                VStack(alignment: .leading, spacing: 4) {
                    name
                    HStack { pausedLabel; Spacer(minLength: 4); progressLabel }
                }
            }
            if let fraction = teamProject.progressFraction {
                CodingProjectProgressView(fraction: fraction, change: teamProject.progressChange)
            }
            if let headline = report.headlineText, !headline.isEmpty {
                Text(verbatim: headline)
                    .font(.body)
                    .lineLimit(isDetailed ? nil : 2)
            } else if let leadText = teamProject.lead?.openingText, !leadText.isEmpty {
                Text(verbatim: leadText)
                    .font(.body)
                    .lineLimit(isDetailed ? nil : 2)
            }
            if let steps = report.projectSteps, !steps.isEmpty { CodingProjectStepsView(steps: steps) }
            if isDetailed {
                if let pictureUrl = teamProject.pictureUrl, !pictureUrl.isEmpty {
                    FeedMediaImage(path: pictureUrl)
                        .aspectRatio(16.0 / 9.0, contentMode: .fit)
                        .clipShape(.rect(cornerRadius: 12))
                }
                if let next = report.nextText, !next.isEmpty {
                    Text("Next: \(next)").font(.subheadline).foregroundStyle(.secondary)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var name: some View { Text(verbatim: report.projectName).font(.title3.weight(.bold)) }

    @ViewBuilder private var pausedLabel: some View {
        if teamProject.isPaused == true {
            Text("Paused until \(CodingWords.moment(teamProject.pausedUntil))")
                .font(.caption.weight(.semibold)).foregroundStyle(.red)
                .padding(.horizontal, 8).padding(.vertical, 3)
                .background(Color.red.opacity(0.12), in: .capsule)
                .fixedSize(horizontal: !dynamicTypeSize.isAccessibilitySize, vertical: true)
        }
    }

    private var progressLabel: some View {
        HStack(spacing: 5) {
            if let change = teamProject.progressChange, abs(change) >= 0.005 {
                Text(verbatim: String(format: "%+.0f", change * 100))
                    .font(.subheadline.weight(.bold))
                    .foregroundStyle(change > 0 ? Color.accentColor : Color.secondary)
            }
            if let fraction = teamProject.progressFraction {
                Text("\(Int((fraction * 100).rounded()))%")
                    .font(.title2.weight(.bold).monospacedDigit())
            }
        }
    }
}

private struct CodingProjectCardMenuButton: View, Equatable {
    let projectId: String
    let onOpen: () -> Void
    let onAssign: () -> Void
    let onSettings: () -> Void

    nonisolated static func == (left: CodingProjectCardMenuButton, right: CodingProjectCardMenuButton) -> Bool {
        left.projectId == right.projectId
    }

    var body: some View {
        Menu {
            Button("Open a session", systemImage: "plus", action: onOpen)
            Button("Assign work", systemImage: "person.crop.circle.badge.plus", action: onAssign)
            Button("Settings", systemImage: "gearshape", action: onSettings)
        } label: {
            Label("Project actions", systemImage: "ellipsis.circle")
                .labelStyle(.iconOnly)
                .frame(minWidth: 44, minHeight: 44)
        }
    }
}

/// CodingProjectCard is a project as the rows of a section: the project, its
/// question, the sessions at work, and what can be done. Each is a row of its
/// own, because a press on a row fires every link in it.
struct CodingProjectCard: View {
    let teamProject: CodingTeamProject
    let model: CodingTeamModel
    @Binding var sheet: CodingTeamSheet?
    @Binding var retired: CodingTeamSession?
    @Binding var problemText: String?
    let sessionsShown: Int
    let onOpenProject: (String) -> Void
    let onOpenSession: (CodingTeamSession) -> Void
    @Environment(AppModel.self) private var app

    private var otherSessions: [CodingTeamSession] { teamProject.sessions.filter { !$0.isLead } }
    private var activeSessions: [CodingTeamSession] { otherSessions.filter { $0.herdrSessionState == "working" } }

    var body: some View {
        Group {
            Button {
                onOpenProject(teamProject.id)
            } label: {
                CodingProjectOverview(teamProject: teamProject)
                    .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityHint("Open project")
            if let question = model.shownQuestions(projectId: teamProject.id).first {
                CodingProjectQuestionInline(question: question, model: model)
            }
            ForEach(activeSessions.prefix(sessionsShown)) { session in
                CodingTeamSessionLink(session: session, isShort: true,
                    onOpen: { if let current = model.session(id: session.id) { onOpenSession(current) } },
                    onGiveWork: { sheet = .assign(CodingAssignStart(targetSessionId: session.id)) },
                    onHandoff: { sheet = .assign(CodingAssignStart(isHandoff: true, sourceSessionId: session.id)) },
                    onClearGoal: { if let current = model.session(id: session.id) { Task { await clearGoal(current) } } },
                    onRetire: { retired = model.session(id: session.id) },
                    onKeepOpen: { if let current = model.session(id: session.id) { Task { await keepOpen(current) } } })
            }
            if otherSessions.count > activeSessions.prefix(sessionsShown).count {
                Text("\(otherSessions.count - activeSessions.prefix(sessionsShown).count) more sessions, \(max(0, activeSessions.count - sessionsShown)) working")
                    .font(.subheadline).foregroundStyle(.secondary)
            }
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 4) {
                    changeCounts
                    Spacer(minLength: 2)
                    cardActions
                }
                VStack(alignment: .leading, spacing: 4) {
                    changeCounts
                    HStack { Spacer(minLength: 0); cardActions }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .listRowSeparator(.hidden)
    }

    @ViewBuilder private var changeCounts: some View {
        if let counts = teamProject.changeCounts {
            HStack(spacing: 6) {
                if counts.mergedTodayCount > 0 {
                    CodingCountText.make(String(localized: "\(counts.mergedTodayCount) merged today"), count: counts.mergedTodayCount, font: .caption2)
                }
                if counts.openCount > 0 {
                    CodingCountText.make(String(localized: "\(counts.openCount) open"), count: counts.openCount, font: .caption2)
                }
                if counts.failingCount > 0 {
                    CodingCountText.make(String(localized: "\(counts.failingCount) failing"), count: counts.failingCount, font: .caption2, isProblem: true)
                }
            }
            .fixedSize(horizontal: true, vertical: false)
        }
    }

    private var cardActions: some View {
        HStack(spacing: 2) {
            if teamProject.lead != nil {
                Button("Ask the lead") { sheet = .askLead(teamProject) }
                    .buttonStyle(.bordered)
            }
            CodingProjectCardMenuButton(
                projectId: teamProject.id,
                onOpen: { sheet = .open(model.project(id: teamProject.id) ?? teamProject) },
                onAssign: { sheet = .assign(CodingAssignStart()) },
                onSettings: { sheet = .project((model.project(id: teamProject.id) ?? teamProject).project) }
            )
            .equatable()
        }
        .fixedSize(horizontal: true, vertical: false)
    }

    private func clearGoal(_ session: CodingTeamSession) async {
        do {
            var work = CodingWork()
            work.isGoalCleared = true
            try await model.connection.assignCodingWork(computerName: session.computerName, paneId: session.paneId, work: work)
            await model.load()
        } catch { problemText = app.describe(error) }
    }

    private func keepOpen(_ session: CodingTeamSession) async {
        do {
            try await model.connection.cancelCodingAssignment(id: session.retiringAssignmentId)
            await model.load()
        } catch { problemText = app.describe(error) }
    }
}

struct CodingProjectQuestionInline: View {
    let question: CodingProjectQuestion
    let model: CodingTeamModel
    @Environment(AppModel.self) private var app
    @State private var isBusy = false
    @State private var isWriting = false
    @State private var replyDraft = CodingQuestionReplyDraft()
    @State private var problemText: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            Text(verbatim: question.question.questionText).font(.headline)
            if !question.question.questionDetail.isEmpty {
                Text(verbatim: question.question.questionDetail).font(.subheadline)
            }
            ViewThatFits(in: .horizontal) {
                HStack { actions }
                VStack(alignment: .leading) { actions }
            }
            if isWriting {
                TextField("Type an answer", text: Binding(
                    get: { replyDraft.answerText(for: question.id) },
                    set: { replyDraft.setAnswerText($0, for: question.id) }
                ), axis: .vertical).lineLimit(1...4)
                Button("Send answer") {
                    let questionId = question.id
                    let answerText = replyDraft.answerText(for: questionId)
                    Task { await answer(answerText, questionId: questionId) }
                }
                .disabled(replyDraft.answerText(for: question.id).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isBusy)
                .buttonStyle(.borderless)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.orange.opacity(0.12), in: .rect(cornerRadius: 12))
        .disabled(isBusy)
        .toast(done: .constant(nil), problem: $problemText)
        .onDisappear { model.isWritingAnswer = false }
    }

    @ViewBuilder private var actions: some View {
        ForEach(question.answers, id: \.self) { answerText in
            Button {
                let questionId = question.id
                Task { await answer(answerText, questionId: questionId) }
            } label: { Text(verbatim: answerText) }
                .buttonStyle(.bordered)
        }
        Button("Later") {
            let questionId = question.id
            Task { await postpone(questionId: questionId) }
        }.buttonStyle(.bordered)
        Button("Reply") {
            isWriting.toggle()
            model.isWritingAnswer = isWriting
        }.buttonStyle(.bordered)
    }

    private func answer(_ text: String, questionId: String) async {
        isBusy = true
        defer { isBusy = false }
        do {
            _ = try await model.connection.answerCodingProjectQuestion(id: questionId, answerText: text)
            model.doneQuestionIds.insert(questionId)
            model.isWritingAnswer = false
            await model.load()
        } catch { problemText = app.describe(error) }
    }

    private func postpone(questionId: String) async {
        isBusy = true
        defer { isBusy = false }
        do {
            try await model.connection.postponeCodingQuestion(id: questionId)
            model.postponeQuestion(id: questionId)
            model.isWritingAnswer = false
            await model.load()
        } catch { problemText = app.describe(error) }
    }
}

struct CodingProjectActivityView: View {
    let activity: CodingProjectActivity

    private var start: Date { ServerTime.date(activity.activityStartsAt) ?? .now }
    private var end: Date { start.addingTimeInterval(Double(activity.activityStepMinutes * max(1, activity.workingSessionCounts.count)) * 60) }
    private var maximum: Double { max(1, activity.workingSessionCounts.compactMap { $0 }.max() ?? 1) }

    private func workingCount(at time: Date) -> Double {
        guard activity.activityStepMinutes > 0, !activity.workingSessionCounts.isEmpty else { return 0 }
        let index = Int((time.timeIntervalSince(start) / Double(activity.activityStepMinutes * 60)).rounded())
        return activity.workingSessionCounts[min(activity.workingSessionCounts.count - 1, max(0, index))] ?? 0
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Chart {
                ForEach(Array(activity.workingSessionCounts.enumerated()), id: \.offset) { index, sessionCount in
                    if let sessionCount {
                        let time = start.addingTimeInterval(Double(index * activity.activityStepMinutes) * 60)
                        AreaMark(x: .value("Time", time), y: .value("Sessions", sessionCount))
                            .foregroundStyle(Color.accentColor.opacity(0.15))
                            .interpolationMethod(.linear)
                        LineMark(x: .value("Time", time), y: .value("Sessions", sessionCount))
                            .foregroundStyle(Color.accentColor)
                            .interpolationMethod(.linear)
                    }
                }
                ForEach(activity.mergedAts, id: \.self) { mergedAt in
                    if let time = ServerTime.date(mergedAt) {
                        BarMark(x: .value("Merged", time), y: .value("Sessions", workingCount(at: time)), width: .fixed(1))
                            .foregroundStyle(Color.accentColor.opacity(0.5))
                        PointMark(x: .value("Merged", time), y: .value("Sessions", workingCount(at: time)))
                            .foregroundStyle(Color.accentColor)
                            .symbolSize(45)
                    }
                }
            }
            .chartXScale(domain: start...end)
            .chartYScale(domain: 0...maximum)
            .chartXAxis(.hidden)
            .chartYAxis(.hidden)
            .frame(height: 90)
            HStack {
                Text(start, format: .dateTime.weekday(.abbreviated).hour().minute())
                Spacer()
                Text("Now")
            }
            .font(.caption)
            .foregroundStyle(.secondary)
        }
        .accessibilityLabel(activity.mergedAts.isEmpty ? "Sessions at work" : "Sessions at work, and what was merged")
    }
}
