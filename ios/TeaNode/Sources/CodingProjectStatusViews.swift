import Charts
import SwiftUI
import TeaNodeKit

struct CodingTeamStrip: View {
    let team: CodingTeam

    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(alignment: .top, spacing: 22) {
                ForEach(team.accounts) { account in
                    CodingAccountMiniView(account: account)
                }
                ForEach(team.computers) { computer in
                    CodingComputerMiniView(computer: computer)
                }
            }
            .padding(.vertical, 4)
        }
        .accessibilityLabel("Accounts and computers")
    }
}

private struct CodingAccountMiniView: View {
    let account: CodingAccount
    @ScaledMetric(relativeTo: .body) private var size: CGFloat = 60
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var week: CodingUsageWindow? { account.usageWindows.first(where: \.isLong) }
    private var short: CodingUsageWindow? { account.usageWindows.first(where: { !$0.isLong }) }
    private func remaining(_ window: CodingUsageWindow?) -> Double {
        guard let window else { return 0 }
        return window.hasReset ? 1 : min(1, max(0, (100 - window.usedPercent) / 100))
    }

    var body: some View {
        VStack(spacing: 4) {
            ZStack {
                Circle().stroke(Color.secondary.opacity(0.18), lineWidth: 5)
                Circle().trim(from: 0, to: remaining(week))
                    .stroke(account.isUsageLow ? Color.orange : Color.accentColor.opacity(0.65), style: StrokeStyle(lineWidth: 5, lineCap: .round))
                    .rotationEffect(.degrees(-90))
                Circle().inset(by: 9).stroke(Color.secondary.opacity(0.18), lineWidth: 5)
                Circle().inset(by: 9).trim(from: 0, to: remaining(short))
                    .stroke(account.isUsageLow ? Color.orange : Color.accentColor, style: StrokeStyle(lineWidth: 5, lineCap: .round))
                    .rotationEffect(.degrees(-90))
                if account.isUsageLow || account.isUsedUp == true {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .foregroundStyle(.orange)
                } else if let left = [week, short].compactMap({ $0 }).map({ Int((remaining($0) * 100).rounded()) }).min() {
                    Text("\(left)").font(.headline.monospacedDigit())
                }
            }
            .frame(width: size, height: size)
            Text(verbatim: CodingTeam.agentName(account.codingAgentKind))
                .font(.caption.weight(.semibold))
            if account.isUsageLow || account.isUsedUp == true {
                let reset = account.usedUpUntil ?? short?.resetsAt ?? week?.resetsAt
                Text("back \(CodingWords.moment(reset))")
                    .font(.caption2).foregroundStyle(.orange)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
            } else {
                Text(verbatim: account.planName).font(.caption2).foregroundStyle(.secondary)
            }
        }
        .frame(minWidth: 76)
        .frame(width: dynamicTypeSize.isAccessibilitySize ? 220 : nil)
        .accessibilityElement(children: .combine)
    }
}

private struct CodingComputerMiniView: View {
    let computer: CodingTeamComputer
    @ScaledMetric(relativeTo: .body) private var width: CGFloat = 94

    private var memoryFraction: Double {
        guard let health = computer.computerHealth, let used = health.memoryUsedBytes, let total = health.memoryTotalBytes, total > 0 else { return 0 }
        return min(1, max(0, used / total))
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(verbatim: computer.computerName).font(.caption.weight(.semibold)).lineLimit(1)
            GeometryReader { geometry in
                let samples = computer.computerSamples ?? []
                Path { path in
                    guard let first = samples.first else { return }
                    path.move(to: CGPoint(x: 0, y: geometry.size.height * (1 - first.cpuUsedPercent / 100)))
                    for (index, sample) in samples.enumerated() {
                        let x = geometry.size.width * CGFloat(index) / CGFloat(max(1, samples.count - 1))
                        path.addLine(to: CGPoint(x: x, y: geometry.size.height * (1 - min(100, max(0, sample.cpuUsedPercent)) / 100)))
                    }
                }
                .stroke(Color.accentColor, lineWidth: 2)
            }
            .frame(height: 22)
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
        .frame(width: width)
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
        let parts = [
            workingCount > 0 ? String(localized: "\(workingCount) working") : "",
            waitingCount > 0 ? String(localized: "\(waitingCount) questions for you") : "",
            pausedCount > 0 ? String(localized: "\(pausedCount) paused") : "",
        ].filter { !$0.isEmpty }
        Text(verbatim: parts.joined(separator: " · "))
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(.secondary)
            .accessibilityAddTraits(.isHeader)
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

    var body: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 72), spacing: 8)], spacing: 10) {
            ForEach(Array(steps.enumerated()), id: \.offset) { _, step in
                VStack(spacing: 3) {
                    Image(systemName: symbol(step.stepState))
                        .font(.title3)
                        .foregroundStyle(step.stepState == "waiting_for_person" ? Color.orange : Color.accentColor)
                    Text(verbatim: step.stepLabel)
                        .font(.caption)
                        .multilineTextAlignment(.center)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .accessibilityElement(children: .combine)
                .accessibilityLabel(Text(verbatim: step.stepLabel + ", " + stateName(step.stepState)))
            }
        }
    }

    private func symbol(_ state: String) -> String {
        switch state {
        case "done": "checkmark.circle.fill"
        case "in_progress": "circle.lefthalf.filled"
        case "waiting_for_person": "hand.raised.circle.fill"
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
                    FeedMediaImage(path: pictureUrl).frame(height: 190).clipShape(.rect(cornerRadius: 12))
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

struct CodingProjectCard: View {
    let teamProject: CodingTeamProject
    let model: CodingTeamModel
    @Binding var sheet: CodingTeamSheet?
    @Binding var retired: CodingTeamSession?
    @Binding var problemText: String?
    let sessionsShown: Int
    @Environment(AppModel.self) private var app

    private var otherSessions: [CodingTeamSession] { teamProject.sessions.filter { !$0.isLead } }
    private var activeSessions: [CodingTeamSession] { otherSessions.filter { $0.herdrSessionState == "working" } }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            NavigationLink(value: CodingTeamRoute.project(teamProject.id)) {
                CodingProjectOverview(teamProject: teamProject)
            }
            .buttonStyle(.plain)
            if let question = model.shownQuestions(projectId: teamProject.id).first {
                CodingProjectQuestionInline(question: question, model: model)
            }
            ForEach(activeSessions.prefix(sessionsShown)) { session in
                CodingTeamSessionLink(session: session, isShort: true,
                    onGiveWork: { sheet = .assign(CodingAssignStart()) },
                    onHandoff: { sheet = .assign(CodingAssignStart(isHandoff: true)) },
                    onClearGoal: { Task { await clearGoal(session) } },
                    onRetire: { retired = session },
                    onKeepOpen: { Task { await keepOpen(session) } })
            }
            if otherSessions.count > activeSessions.prefix(sessionsShown).count {
                Text("\(otherSessions.count - activeSessions.prefix(sessionsShown).count) more sessions, \(max(0, activeSessions.count - sessionsShown)) working")
                    .font(.subheadline).foregroundStyle(.secondary)
            }
            HStack {
                if let counts = teamProject.changeCounts {
                    let parts = [
                        counts.mergedTodayCount > 0 ? String(localized: "\(counts.mergedTodayCount) merged today") : "",
                        counts.openCount > 0 ? String(localized: "\(counts.openCount) open") : "",
                        counts.failingCount > 0 ? String(localized: "\(counts.failingCount) failing") : "",
                    ].filter { !$0.isEmpty }
                    if !parts.isEmpty {
                        Text(verbatim: parts.joined(separator: " · ")).font(.caption).foregroundStyle(.secondary)
                    }
                }
                Spacer(minLength: 4)
                if teamProject.lead != nil {
                    Button("Ask the lead") { sheet = .askLead(teamProject) }
                        .buttonStyle(.bordered)
                }
                Menu {
                    Button("Open a session", systemImage: "plus") { sheet = .open(teamProject) }
                    Button("Assign work", systemImage: "person.crop.circle.badge.plus") { sheet = .assign(CodingAssignStart()) }
                    Button("Settings", systemImage: "gearshape") { sheet = .project(teamProject.project) }
                } label: {
                    Label("Project actions", systemImage: "ellipsis.circle")
                        .labelStyle(.iconOnly)
                        .frame(minWidth: 44, minHeight: 44)
                }
            }
        }
        .padding(.vertical, 6)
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
    @State private var answerText = ""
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
                TextField("Type an answer", text: $answerText, axis: .vertical).lineLimit(1...4)
                Button("Send answer") { Task { await answer(answerText) } }
                    .disabled(answerText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || isBusy)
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
            Button { Task { await answer(answerText) } } label: { Text(verbatim: answerText) }
                .buttonStyle(.bordered)
        }
        Button("Later") { Task { await postpone() } }.buttonStyle(.bordered)
        Button("Reply") {
            isWriting.toggle()
            model.isWritingAnswer = isWriting
        }.buttonStyle(.bordered)
    }

    private func answer(_ text: String) async {
        isBusy = true
        defer { isBusy = false }
        do {
            _ = try await model.connection.answerCodingProjectQuestion(id: question.id, answerText: text)
            model.doneQuestionIds.insert(question.id)
            model.isWritingAnswer = false
            await model.load()
        } catch { problemText = app.describe(error) }
    }

    private func postpone() async {
        isBusy = true
        defer { isBusy = false }
        do {
            try await model.connection.postponeCodingQuestion(id: question.id)
            model.doneQuestionIds.insert(question.id)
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

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Chart {
                ForEach(Array(activity.workingSessionCounts.enumerated()), id: \.offset) { index, sessionCount in
                    if let sessionCount {
                        let time = start.addingTimeInterval(Double(index * activity.activityStepMinutes) * 60)
                        LineMark(x: .value("Time", time), y: .value("Sessions", sessionCount))
                            .foregroundStyle(Color.accentColor)
                            .interpolationMethod(.linear)
                    }
                }
                ForEach(activity.mergedAts, id: \.self) { mergedAt in
                    if let time = ServerTime.date(mergedAt) {
                        PointMark(x: .value("Merged", time), y: .value("Sessions", 0))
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
        .accessibilityLabel("Sessions at work, and what was merged")
    }
}
