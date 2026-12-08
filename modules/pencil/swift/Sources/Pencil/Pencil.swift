import Foundation
#if canImport(UIKit)
import UIKit
#endif

// The implementation of package pencil.
//
// On iPadOS a gesture recognizer that never recognizes is added to every
// window. It sees the Apple Pencil's touches, with their coalesced
// (240 Hz) and predicted samples, force, altitude and azimuth, while the
// touches still go on to MyGo's view, which handles fingers.

#if os(iOS)

@MainActor
func makeTracker() throws -> any Tracker { PencilTracker() }

@MainActor
final class PencilTracker: Tracker {
    private var recognizers: [ObjectIdentifier: PencilObserver] = [:]
    private var sink: (@Sendable ([Sample]) -> Void)?
    private var observers: [NSObjectProtocol] = []

    func watch(f: @escaping @Sendable ([Sample]) -> Void) -> any Closer {
        sink = f
        attachAll()
        // Windows made later (a scene connecting, a window becoming key).
        let names: [Notification.Name] = [UIWindow.didBecomeKeyNotification, UIWindow.didBecomeVisibleNotification]
        for name in names {
            let o = NotificationCenter.default.addObserver(forName: name, object: nil, queue: .main) { [weak self] _ in
                MainActor.assumeIsolated { self?.attachAll() }
            }
            observers.append(o)
        }
        return NativeCloser { [weak self] in
            DispatchQueue.main.async {
                MainActor.assumeIsolated { self?.detachAll() }
            }
        }
    }

    private func attachAll() {
        guard let sink else { return }
        for scene in UIApplication.shared.connectedScenes {
            guard let ws = scene as? UIWindowScene else { continue }
            for w in ws.windows {
                let key = ObjectIdentifier(w)
                if recognizers[key] != nil { continue }
                let r = PencilObserver(window: w, sink: sink)
                w.addGestureRecognizer(r)
                recognizers[key] = r
            }
        }
    }

    private func detachAll() {
        for o in observers { NotificationCenter.default.removeObserver(o) }
        observers.removeAll()
        for (_, r) in recognizers { r.view?.removeGestureRecognizer(r) }
        recognizers.removeAll()
        sink = nil
    }
}

/// PencilObserver watches pencil touches without ever recognizing, so it
/// takes nothing from the views under it.
final class PencilObserver: UIGestureRecognizer, UIGestureRecognizerDelegate {
    private weak var window: UIWindow?
    private let sink: @Sendable ([Sample]) -> Void
    private var active: UITouch?

    init(window: UIWindow, sink: @escaping @Sendable ([Sample]) -> Void) {
        self.window = window
        self.sink = sink
        super.init(target: nil, action: nil)
        cancelsTouchesInView = false
        delaysTouchesBegan = false
        delaysTouchesEnded = false
        allowedTouchTypes = [NSNumber(value: UITouch.TouchType.pencil.rawValue)]
        requiresExclusiveTouchType = false
        delegate = self
    }

    func gestureRecognizer(_ g: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool { true }
    func gestureRecognizer(_ g: UIGestureRecognizer, shouldBeRequiredToFailBy other: UIGestureRecognizer) -> Bool { false }
    func gestureRecognizer(_ g: UIGestureRecognizer, shouldRequireFailureOf other: UIGestureRecognizer) -> Bool { false }

    private func sample(_ t: UITouch, _ phase: Phase, predicted: Bool) -> Sample {
        // In the view the touch landed in: MyGo's surface, whose points are
        // the window's DIPs on the Go side.
        let space: UIView? = active?.view ?? t.view ?? window
        let p = t.preciseLocation(in: space)
        let maxForce = t.maximumPossibleForce > 0 ? t.maximumPossibleForce : 1
        let pressure = phase == .ended || phase == .canceled ? 0 : min(max(Double(t.force / maxForce), 0), 1)
        return Sample(
            x: Double(p.x), y: Double(p.y),
            pressure: pressure,
            altitude: Double(t.altitudeAngle),
            azimuth: Double(t.azimuthAngle(in: space)),
            time: t.timestamp,
            phase: phase,
            predicted: predicted
        )
    }

    private func emit(_ touches: Set<UITouch>, _ event: UIEvent, _ phase: Phase) {
        guard let t = active, touches.contains(t) else { return }
        var out: [Sample] = []
        let coalesced = event.coalescedTouches(for: t) ?? [t]
        for c in coalesced {
            out.append(sample(c, phase == .began ? .moved : phase, predicted: false))
        }
        if phase == .began, !out.isEmpty {
            out[0].phase = .began
        }
        if phase == .began || phase == .moved {
            for c in event.predictedTouches(for: t) ?? [] {
                out.append(sample(c, .moved, predicted: true))
            }
        }
        if phase == .ended || phase == .canceled {
            // The last real position, as the stroke's end.
            out.append(sample(t, phase, predicted: false))
        }
        if !out.isEmpty { sink(out) }
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
        if active == nil, let t = touches.first(where: { $0.type == .pencil }) {
            active = t
            emit(touches, event, .began)
        }
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent) {
        emit(touches, event, .moved)
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent) {
        emit(touches, event, .ended)
        if let t = active, touches.contains(t) { finish() }
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent) {
        emit(touches, event, .canceled)
        if let t = active, touches.contains(t) { finish() }
    }

    // Force changes while the pencil stands still arrive as estimated
    // property updates; the moves already carry the force, so they are left.

    private func finish() {
        active = nil
        // Back to .possible for the next touch, never having recognized.
        state = .failed
    }

    override func reset() {
        super.reset()
        active = nil
    }
}

#else

// macOS: MyGo's pointer events carry a tablet's pressure already.
func makeTracker() throws -> any Tracker { throw NativeError.unsupported }

#endif
