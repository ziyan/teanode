import Charts
import SwiftUI
import TeaNodeKit

struct CodingLeadMessagesScreen: View {
    let projectId: String
    let model: CodingTeamModel
    @State private var leadMessages: [CodingLeadMessage]?
    @State private var problemText: String?

    var body: some View {
        List {
            ForEach(leadMessages ?? []) { report in
                VStack(alignment: .leading, spacing: 6) {
                    Text(verbatim: report.senderName).font(.headline)
                    Text(verbatim: report.messageText).textSelection(.enabled)
                    HStack {
                        if report.isUrgent { Text("Urgent").foregroundStyle(.orange) }
                        if report.toldAt == nil { Text("Waiting") } else { Text("Told") }
                        Spacer()
                        if let createdAt = ServerTime.date(report.createdAt) {
                            Text(verbatim: CodingWords.ago(report.createdAt))
                                .contextMenu { Text(verbatim: createdAt.formatted(date: .complete, time: .standard)) }
                        }
                    }
                    .font(.footnote)
                    .foregroundStyle(.secondary)
                }
            }
        }
        .overlay {
            if let problemText {
                LoadFailedView(problemText: problemText) { await load() }
            } else if leadMessages == nil {
                ProgressView()
            } else if leadMessages?.isEmpty == true {
                ContentUnavailableView("No messages yet", systemImage: "tray")
            }
        }
        .navigationTitle("Messages to the lead")
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            leadMessages = try await model.connection.codingLeadMessages(projectId: projectId)
            problemText = nil
        } catch is CancellationError {
        } catch {
            problemText = error.localizedDescription
        }
    }
}

struct CodingForecastText: View {
    let window: CodingUsageWindow

    var body: some View {
        if let forecast = window.forecast {
            let reset = CodingWords.moment(window.resetsAt)
            VStack(alignment: .leading, spacing: 2) {
                if forecast.isStale {
                    Text("Last reading \(CodingWords.ago(forecast.observedAt))")
                } else {
                    if ServerTime.date(forecast.projectedAt) == ServerTime.date(window.resetsAt) {
                        Text("\(Int(forecast.projectedPercent.rounded()))% used by reset \(reset)")
                    } else {
                        Text("Used up around \(CodingWords.moment(forecast.projectedAt)), resets \(reset)")
                    }
                    if forecast.isAverage { Text("Average since the window started") }
                }
            }
            .font(.subheadline)
            .foregroundStyle(forecast.isWarning ? Color.orange : Color.secondary)
        }
    }
}

struct CodingForecastScreen: View {
    let account: CodingAccount
    let model: CodingTeamModel
    @State private var windows: [CodingUsageWindow]?
    @State private var problemText: String?

    var body: some View {
        List {
            ForEach(windows ?? [], id: \.windowMinutes) { window in
                Section {
                    CodingUsageRow(window: window, isLow: window.forecast?.isWarning == true)
                    if let forecast = window.forecast, let reset = ServerTime.date(window.resetsAt) {
                        CodingForecastText(window: window)
                        CodingUsageChart(window: window, forecast: forecast, reset: reset)
                    }
                }
            }
        }
        .overlay {
            if let problemText {
                LoadFailedView(problemText: problemText) { await load() }
            } else if windows == nil {
                ProgressView()
            } else if windows?.isEmpty == true {
                ContentUnavailableView("No reading", systemImage: "chart.xyaxis.line")
            }
        }
        .navigationTitle(Text(verbatim: account.name))
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            windows = try await model.connection.codingForecast(accountKey: account.accountKey)?.usageWindows ?? []
            problemText = nil
        } catch is CancellationError {
        } catch {
            problemText = error.localizedDescription
        }
    }
}

private struct CodingUsageChart: View {
    let window: CodingUsageWindow
    let forecast: CodingForecast
    let reset: Date
    @State private var selection: Date?

    private var start: Date { reset.addingTimeInterval(-Double(window.windowMinutes) * 60) }

    private var samples: [Date: Double] {
        var readings: [Date: Double] = [:]
        for sample in forecast.samples ?? [] {
            if let date = ServerTime.date(sample.observedAt) { readings[date] = sample.usedPercent }
        }
        if let date = ServerTime.date(forecast.observedAt) { readings[date] = window.usedPercent }
        return readings
    }

    var body: some View {
        let readings = samples
        let dates = readings.keys.sorted()
        let observed = ServerTime.date(forecast.observedAt)
        let projected = forecast.isStale ? nil : ServerTime.date(forecast.projectedAt)
        let selected = selection ?? observed ?? start
        let nearest = dates.min { abs($0.timeIntervalSince(selected)) < abs($1.timeIntervalSince(selected)) }
        let reading = readingAt(selected, nearest: nearest, observed: observed, projected: projected, readings: readings)
        VStack(alignment: .leading) {
            Text("\(reading.percent.formatted(.number.precision(.fractionLength(1))))% used · \(reading.date.formatted())")
                .font(.footnote.monospacedDigit())
            Chart {
                RuleMark(y: .value("100%", 100)).foregroundStyle(.secondary)
                RuleMark(x: .value("Reset", reset)).foregroundStyle(.secondary)
                ForEach(dates, id: \.self) { date in
                    LineMark(x: .value("Time", date), y: .value("Used", readings[date] ?? 0), series: .value("Used", "used"))
                        .foregroundStyle(Color.accentColor)
                }
                if let observed, let projected, projected > observed {
                    ForEach([observed, projected], id: \.self) { date in
                        LineMark(x: .value("Time", date), y: .value("Used", date == observed ? window.usedPercent : forecast.projectedPercent),
                                 series: .value("Forecast", "forecast"))
                            .lineStyle(StrokeStyle(lineWidth: 2, dash: [5, 4]))
                            .foregroundStyle(forecast.isWarning ? Color.orange : Color.accentColor)
                    }
                }
                PointMark(x: .value("Time", reading.date), y: .value("Used", reading.percent))
                    .foregroundStyle(.primary)
            }
            .chartXScale(domain: start...reset)
            .chartYScale(domain: 0...100)
            .chartYAxis {
                AxisMarks(values: [0, 50, 100]) { tick in
                    AxisGridLine()
                    AxisValueLabel { Text(verbatim: "\(tick.as(Int.self) ?? 0)%") }
                }
            }
            .chartXSelection(value: $selection)
            .frame(height: 166)
            if let observed, let projected, projected > observed {
                Text("Dashed line shows the forecast").font(.caption).foregroundStyle(.secondary)
            }
        }
    }

    private func readingAt(_ selected: Date, nearest: Date?, observed: Date?, projected: Date?, readings: [Date: Double]) -> (date: Date, percent: Double) {
        if let observed, let projected, selected > observed, projected > observed {
            let fraction = min(1, selected.timeIntervalSince(observed) / projected.timeIntervalSince(observed))
            return (min(selected, projected), window.usedPercent + fraction * (forecast.projectedPercent - window.usedPercent))
        }
        let date = nearest ?? selected
        return (date, readings[date] ?? window.usedPercent)
    }
}
