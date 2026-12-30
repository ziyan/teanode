import SwiftUI
import TeaNodeKit

struct CodingProjectActivityView: View {
    let activity: CodingProjectActivity
    var feedPostedAt: String?
    private var isFeed: Bool { feedPostedAt != nil }
    @Environment(\.calendar) private var calendar
    @State private var selectedStart: Date?

    private let blue = ChartPalette.seriesColor(at: 0)
    private let orange = ChartPalette.seriesColor(at: 1)
    private let scaleWidth: CGFloat = 30

    var body: some View {
        let hours = activity.hours(calendar: calendar)
        let selected = hours.first { $0.id == selectedStart }
        if !hours.isEmpty {
            let title = selected.map(hourTitle) ?? periodTitle
            if isFeed {
                Text(verbatim: title).font(.subheadline.weight(.semibold))
                    #if DEBUG
                        .id("feed-project-activity-heading")
                    #endif
                plots(hours, selected: selected)
            } else {
                Section {
                    plots(hours, selected: selected)
                } header: {
                    Text(verbatim: title).textCase(nil)
                }
                if let selected, !selected.items.isEmpty {
                    Section {
                        ForEach(selected.items, id: \.itemUrl) { item in
                            HStack(alignment: .firstTextBaseline) {
                                Text(verbatim: item.itemTitle)
                                Spacer()
                                if let url = URL(string: item.itemUrl) {
                                    Link(item.itemLabel, destination: url).buttonStyle(.borderless)
                                        .fixedSize(horizontal: true, vertical: false)
                                }
                            }
                            .font(.subheadline)
                        }
                    } header: {
                        Text("Merged \(hourRange(selected))").textCase(nil)
                    }
                }
            }
        }
    }

    private var periodTitle: String {
        guard let feedPostedAt, let end = ServerTime.date(feedPostedAt) else {
            return String(localized: "Last 24 hours")
        }
        let time = end.formatted(date: .omitted, time: .shortened)
        let until = calendar.isDateInToday(end) ? time : String(localized: "\(dayLabel(end)), \(time)")
        return String(localized: "24 hours until \(until)")
    }

    private func hourRange(_ hour: CodingActivityHour) -> String {
        let clock = Date.FormatStyle().hour().minute()
        let start = hour.id.formatted(clock)
        let isRepeated = start == hour.end.formatted(clock) || start == hour.id.addingTimeInterval(-3600).formatted(clock)
        let style = isRepeated ? clock.timeZone(.specificName(.short)) : clock
        return String(localized: "\(hour.id.formatted(style)) to \(hour.end.formatted(style))")
    }

    private func dayLabel(_ date: Date) -> String {
        if calendar.isDateInToday(date) { return String(localized: "Today") }
        if calendar.isDateInYesterday(date) { return String(localized: "Yesterday") }
        return date.formatted(date: .abbreviated, time: .omitted)
    }

    private func hourTitle(_ hour: CodingActivityHour) -> String {
        String(localized: "\(dayLabel(hour.id)), \(hourRange(hour))")
    }

    private func sessions(_ average: Double?) -> String {
        average?.formatted(.number.precision(.fractionLength(0...1))) ?? String(localized: "No reading")
    }

    private func plots(_ hours: [CodingActivityHour], selected: CodingActivityHour?) -> some View {
        let maximum = activity.workingSessionCounts.compactMap { $0 }.max() ?? 0
        let mostMerges = hours.map(\.mergedCount).max() ?? 0
        let reading = selected == nil ? activity.latestReading : selected?.average
        return VStack(spacing: 10) {
            heading("Sessions at work", color: blue, number: sessions(reading),
                    unit: reading == nil ? nil : (selected == nil ? (isFeed ? "at the end" : "now") : "on average"))
            VStack(spacing: 0) {
                plot(hours, selected: selected, peak: maximum, isBars: false)
                if mostMerges > 0 {
                    heading("Merged", color: orange, number: (selected?.mergedCount ?? hours.reduce(0) { $0 + $1.mergedCount }).formatted(),
                            unit: selected == nil ? "in 24 hours" : "in this hour")
                        .padding(.top, 16).padding(.bottom, 10)
                    plot(hours, selected: selected, peak: Double(mostMerges), isBars: true)
                }
            }
            .background {
                if let selected {
                    GeometryReader { geometry in
                        let width = max(1, geometry.size.width - scaleWidth)
                        RoundedRectangle(cornerRadius: 3)
                            .fill(.primary.opacity(0.12))
                            .frame(width: width * (selected.span.upperBound - selected.span.lowerBound))
                            .offset(x: width * selected.span.lowerBound)
                    }
                }
            }
            timeAxis(hours)
        }
        .overlay {
            GeometryReader { geometry in
                let width = max(1, geometry.size.width - scaleWidth)
                let target = Color.clear.contentShape(Rectangle())
                    .onTapGesture(coordinateSpace: .local) { point in
                        let picked = hour(at: point.x, width: width, hours: hours)
                        selectedStart = selectedStart == picked ? nil : picked
                    }
                if isFeed {
                    target
                } else {
                    target.gesture(ActivityDrag { position in
                        selectedStart = hour(at: position, width: width, hours: hours)
                    })
                }
            }
        }
        .accessibilityRepresentation {
            GeometryReader { geometry in
                let width = max(1, geometry.size.width - scaleWidth)
                HStack(spacing: 0) {
                    ForEach(hours) { hour in
                        Button {
                            selectedStart = selectedStart == hour.id ? nil : hour.id
                        } label: {
                            Rectangle().frame(width: width * (hour.span.upperBound - hour.span.lowerBound))
                        }
                        .buttonStyle(.borderless)
                        .accessibilityLabel("\(hourTitle(hour)), sessions at work: \(sessions(hour.average)), merged: \(hour.mergedCount)")
                        .accessibilityAddTraits(selectedStart == hour.id ? .isSelected : [])
                    }
                }
            }
        }
        #if DEBUG
        .onAppear {
            if DemoServer.screen == "coding-project-activity-selected" || DemoServer.screen == "feed-project-activity-selected" {
                selectedStart = hours.max { $0.mergedCount < $1.mergedCount }?.id
            }
        }
        #endif
    }

    private func hour(at position: CGFloat, width: CGFloat, hours: [CodingActivityHour]) -> Date? {
        let fraction = max(0, min(Double(position / width), Double(1).nextDown))
        return hours.first { $0.span.contains(fraction) }?.id
    }

    private func heading(_ title: LocalizedStringKey, color: Color, number: String, unit: LocalizedStringKey?) -> some View {
        let label = HStack(spacing: 6) {
            ChartSwatch(color: color)
            Text(title).fontWeight(.semibold)
        }
        let figure = HStack(alignment: .firstTextBaseline, spacing: 4) {
            Text(verbatim: number).bold().monospacedDigit().fixedSize()
            if let unit { Text(unit).foregroundStyle(.secondary) }
        }
        return ViewThatFits(in: .horizontal) {
            HStack {
                label
                Spacer()
                figure
            }
            VStack(alignment: .leading, spacing: 2) {
                label
                figure
            }
        }
        .font(.footnote)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func timeAxis(_ hours: [CodingActivityHour]) -> some View {
        Canvas { context, size in
            let width = size.width - scaleWidth
            for hour in hours where hour.isTimeLabel {
                let label = context.resolve(Text(hour.id, format: .dateTime.hour().minute()).font(.caption2).foregroundStyle(.secondary))
                let half = label.measure(in: size).width / 2
                let position = min(max(half, width * hour.span.lowerBound), size.width - half)
                context.draw(label, at: CGPoint(x: position, y: size.height / 2))
            }
        }
        .frame(height: 16)
        .dynamicTypeSize(...DynamicTypeSize.large)
    }

    // Both plots use the same horizontal coordinates, including the partial hours.
    private func plot(_ hours: [CodingActivityHour], selected: CodingActivityHour?, peak: Double, isBars: Bool) -> some View {
        let top = max(2, ceil(peak / 2) * 2)
        return Canvas { context, size in
            let width = size.width - scaleWidth
            // Keep the top and bottom scale labels inside the canvas.
            let height = size.height - 16
            context.translateBy(x: 0, y: 8)
            let grid = GraphicsContext.Shading.color(Color(.separator))
            for fraction in [0.0, 0.5, 1.0] {
                let level = height * (1 - fraction)
                context.fill(Path(CGRect(x: 0, y: level, width: width, height: 0.5)), with: grid)
                let tick = Text(Int(top * fraction).formatted()).font(.caption2).foregroundStyle(.secondary)
                context.draw(tick, at: CGPoint(x: size.width, y: level), anchor: .trailing)
            }
            for hour in hours where hour.isTimeLabel {
                let position = width * hour.span.lowerBound
                var line = Path()
                line.move(to: CGPoint(x: position, y: 0))
                line.addLine(to: CGPoint(x: position, y: height))
                context.stroke(line, with: grid, style: StrokeStyle(lineWidth: 0.5, dash: [2, 3]))
            }
            if isBars {
                for hour in hours where hour.mergedCount > 0 {
                    let barHeight = height * Double(hour.mergedCount) / top
                    let barWidth = width * (hour.span.upperBound - hour.span.lowerBound)
                    let rect = CGRect(x: width * hour.span.lowerBound + barWidth * 0.1, y: height - barHeight, width: barWidth * 0.8, height: barHeight)
                    let opacity = ChartPalette.markOpacity(isChosen: selected?.id == hour.id, isAnyChosen: selected != nil)
                    context.fill(Path(roundedRect: rect, cornerRadius: 2), with: .color(orange.opacity(opacity)))
                }
            } else {
                var previous: CGPoint?
                for (index, sessions) in activity.workingSessionCounts.enumerated() {
                    guard let sessions else {
                        previous = nil
                        continue
                    }
                    let position = width * (Double(index) + 0.5) / Double(activity.workingSessionCounts.count)
                    let point = CGPoint(x: position, y: height * (1 - sessions / top))
                    if let previous {
                        var path = Path()
                        path.move(to: previous)
                        path.addLine(to: point)
                        context.stroke(path, with: .color(blue), style: StrokeStyle(lineWidth: 2, lineCap: .round))
                        path.addLine(to: CGPoint(x: position, y: height))
                        path.addLine(to: CGPoint(x: previous.x, y: height))
                        context.fill(path, with: .color(blue.opacity(0.15)))
                    } else {
                        context.fill(Path(ellipseIn: CGRect(x: point.x - 1.5, y: point.y - 1.5, width: 3, height: 3)), with: .color(blue))
                    }
                    previous = point
                }
                if let selected, let average = selected.average {
                    let position = width * (selected.span.lowerBound + selected.span.upperBound) / 2
                    let level = height * (1 - average / top)
                    let dot = Path(ellipseIn: CGRect(x: position - 4, y: level - 4, width: 8, height: 8))
                    context.fill(dot, with: .color(blue))
                    context.stroke(dot, with: .color(Color(.systemBackground)), lineWidth: 2)
                }
            }
        }
        .frame(height: isBars ? 74 : 108)
        .dynamicTypeSize(...DynamicTypeSize.large)
    }
}

// Decline vertical pans before they can take the drag away from the page.
private struct ActivityDrag: UIGestureRecognizerRepresentable {
    let select: (CGFloat) -> Void

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var startX: CGFloat = 0

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard let pan = gestureRecognizer as? UIPanGestureRecognizer else { return false }
            let velocity = pan.velocity(in: pan.view)
            return abs(velocity.x) > abs(velocity.y)
        }
    }

    func makeCoordinator(converter: CoordinateSpaceConverter) -> Coordinator { Coordinator() }

    func makeUIGestureRecognizer(context: Context) -> UIPanGestureRecognizer {
        let pan = UIPanGestureRecognizer()
        pan.delegate = context.coordinator
        return pan
    }

    func handleUIGestureRecognizerAction(_ recognizer: UIPanGestureRecognizer, context: Context) {
        // Choosing an hour can wrap the header and move the gesture's view.
        let translation = recognizer.translation(in: nil).x
        if recognizer.state == .began {
            context.coordinator.startX = context.converter.localLocation.x - translation
        }
        select(context.coordinator.startX + translation)
    }
}
