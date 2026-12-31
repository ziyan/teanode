import SwiftUI

/// FeedSwipeToDismiss lets a card be swiped away, either way, as a message
/// is in Mail: the card follows the finger over the action's color with its
/// word showing ("Dismiss", or "Dismiss All" on a stack's deck), and past two
/// fifths of its width, or flicked, it flies off and is dismissed. Anything
/// shorter springs back.
struct FeedSwipeToDismiss: ViewModifier {
    let isEnabled: Bool
    /// The word for what the swipe does, shown behind the card and read out.
    var actionTitle: LocalizedStringKey = "Dismiss"
    let onDismiss: () -> Void

    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var offset: CGFloat = 0
    @State private var cardWidth: CGFloat = 0
    @State private var isDismissing = false

    /// The share of the width past which letting go dismisses.
    private static let dismissShare: CGFloat = 0.4

    func body(content: Content) -> some View {
        if isEnabled {
            content
                .offset(x: offset)
                .background { swipeBackground }
                .onGeometryChange(for: CGFloat.self) { proxy in proxy.size.width } action: { width in cardWidth = width }
                .gesture(FeedPan(handle: swipe))
                .accessibilityAction(named: Text(actionTitle)) { onDismiss() }
        } else {
            content
        }
    }

    /// What shows where the card was: the destructive red the system's own
    /// swipe actions use, the card's shape, with the word and its symbol in
    /// white, stronger as the card goes further.
    private var swipeBackground: some View {
        RoundedRectangle(cornerRadius: FeedCard.cornerRadius, style: .continuous)
            .fill(Color(.systemRed))
            .overlay(alignment: offset < 0 ? .trailing : .leading) {
                Label(actionTitle, systemImage: "xmark.circle.fill")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.white)
                    .padding(.horizontal, 24)
                    .opacity(cardWidth > 0 ? min(1, abs(offset) / (cardWidth * Self.dismissShare)) : 0)
            }
            .opacity(offset == 0 ? 0 : 1)
            .accessibilityHidden(true)
    }

    private func swipe(_ pan: UIPanGestureRecognizer) {
        guard !isDismissing else { return }
        // The card moves with the finger, so measure in the window.
        let distance = pan.translation(in: nil).x
        switch pan.state {
        case .began, .changed:
            offset = distance
        case .cancelled, .failed:
            springBack()
        case .ended:
            // DragGesture.Value.velocity is four times the remaining predicted distance.
            let predicted = distance + pan.velocity(in: nil).x * 0.25
            let isFarEnough = abs(distance) > cardWidth * Self.dismissShare
            guard isFarEnough || abs(predicted) > cardWidth * 0.8 else {
                springBack()
                return
            }
            isDismissing = true
            if reduceMotion {
                onDismiss()
                return
            }
            let direction: CGFloat = (isFarEnough ? distance : predicted) < 0 ? -1 : 1
            withAnimation(.easeOut(duration: 0.2)) {
                offset = direction * (cardWidth + 60)
            } completion: {
                onDismiss()
            }
        default:
            break
        }
    }

    private func springBack() {
        withAnimation(.spring(duration: 0.3)) { offset = 0 }
    }
}

private struct FeedPan: UIGestureRecognizerRepresentable {
    let handle: (UIPanGestureRecognizer) -> Void

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        // Once the card has recognized the drag it is too late to give it to the scroll view.
        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard let pan = gestureRecognizer as? UIPanGestureRecognizer else { return false }
            let distance = pan.translation(in: nil)
            return abs(distance.x) > abs(distance.y) * 1.5
        }
    }

    func makeCoordinator(converter: CoordinateSpaceConverter) -> Coordinator { Coordinator() }

    func makeUIGestureRecognizer(context: Context) -> UIPanGestureRecognizer {
        let pan = UIPanGestureRecognizer()
        pan.delegate = context.coordinator
        return pan
    }

    func handleUIGestureRecognizerAction(_ recognizer: UIPanGestureRecognizer, context: Context) {
        handle(recognizer)
    }
}
