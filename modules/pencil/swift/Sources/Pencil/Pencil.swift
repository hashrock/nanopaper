import Foundation
#if canImport(UIKit)
import UIKit
#endif

// The implementation of package pencil.
//
// On iPadOS a gesture recognizer that never recognizes is added to every
// window. It sees the Apple Pencil's touches, with their coalesced
// (240 Hz) and predicted samples, force, altitude and azimuth, while the
// touches still go on to MyGo's view, which handles fingers. Another
// sees fingers tap together, which MyGo, a pointer and a pinch, does not
// tell.

#if os(iOS)

@MainActor
func makeTracker() throws -> any Tracker { PencilTracker() }

@MainActor
final class PencilTracker: Tracker {
    // The recognizers added, by window: the pencil's and the fingers' taps.
    private var pencils: [ObjectIdentifier: PencilObserver] = [:]
    private var taps: [ObjectIdentifier: TapObserver] = [:]
    private var sink: (@Sendable ([Sample]) -> Void)?
    private var tapSink: (@Sendable (Int) -> Void)?
    private var observers: [NSObjectProtocol] = []

    func watch(f: @escaping @Sendable ([Sample]) -> Void) -> any Closer {
        sink = f
        attachAll()
        return NativeCloser { [weak self] in
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    guard let self else { return }
                    self.sink = nil
                    for (_, r) in self.pencils { r.view?.removeGestureRecognizer(r) }
                    self.pencils.removeAll()
                }
            }
        }
    }

    func watchTaps(f: @escaping @Sendable (Int) -> Void) -> any Closer {
        tapSink = f
        attachAll()
        return NativeCloser { [weak self] in
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    guard let self else { return }
                    self.tapSink = nil
                    for (_, r) in self.taps { r.view?.removeGestureRecognizer(r) }
                    self.taps.removeAll()
                }
            }
        }
    }

    private func attachAll() {
        if observers.isEmpty {
            // Windows made later (a scene connecting, a window becoming key).
            let names: [Notification.Name] = [UIWindow.didBecomeKeyNotification, UIWindow.didBecomeVisibleNotification]
            for name in names {
                let o = NotificationCenter.default.addObserver(forName: name, object: nil, queue: .main) { [weak self] _ in
                    MainActor.assumeIsolated { self?.attachAll() }
                }
                observers.append(o)
            }
        }
        for scene in UIApplication.shared.connectedScenes {
            guard let ws = scene as? UIWindowScene else { continue }
            for w in ws.windows {
                let key = ObjectIdentifier(w)
                if let sink, pencils[key] == nil {
                    let r = PencilObserver(window: w, sink: sink)
                    w.addGestureRecognizer(r)
                    pencils[key] = r
                }
                if let tapSink, taps[key] == nil {
                    let r = TapObserver(window: w, sink: tapSink)
                    w.addGestureRecognizer(r)
                    taps[key] = r
                }
            }
        }
    }
}

/// TapObserver sees fingers tap together, as two to undo and three to
/// redo in drawing apps: two or more fingers down, all lifted within
/// tapTime of the first, none moved more than tapSlop. It never
/// recognizes, so the fingers still reach the views under it.
final class TapObserver: UIGestureRecognizer, UIGestureRecognizerDelegate {
    private weak var window: UIWindow?
    private let sink: @Sendable (Int) -> Void
    private var origins: [ObjectIdentifier: CGPoint] = [:]
    private var down = 0, most = 0
    private var began: TimeInterval = 0
    private var spoiled = false

    private let tapTime: TimeInterval = 0.35
    private let tapSlop: CGFloat = 20

    init(window: UIWindow, sink: @escaping @Sendable (Int) -> Void) {
        self.window = window
        self.sink = sink
        super.init(target: nil, action: nil)
        cancelsTouchesInView = false
        delaysTouchesBegan = false
        delaysTouchesEnded = false
        allowedTouchTypes = [NSNumber(value: UITouch.TouchType.direct.rawValue)]
        requiresExclusiveTouchType = false
        delegate = self
    }

    func gestureRecognizer(_ g: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool { true }
    func gestureRecognizer(_ g: UIGestureRecognizer, shouldBeRequiredToFailBy other: UIGestureRecognizer) -> Bool { false }
    func gestureRecognizer(_ g: UIGestureRecognizer, shouldRequireFailureOf other: UIGestureRecognizer) -> Bool { false }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
        if down == 0 {
            origins.removeAll()
            most = 0
            began = event.timestamp
            spoiled = false
        }
        for t in touches {
            origins[ObjectIdentifier(t)] = t.location(in: window)
            down += 1
        }
        most = max(most, down)
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent) {
        for t in touches {
            guard let o = origins[ObjectIdentifier(t)] else { continue }
            let p = t.location(in: window)
            if hypot(p.x - o.x, p.y - o.y) > tapSlop { spoiled = true }
        }
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent) {
        lift(touches, event)
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent) {
        spoiled = true
        lift(touches, event)
    }

    private func lift(_ touches: Set<UITouch>, _ event: UIEvent) {
        down = max(down - touches.count, 0)
        if down > 0 { return }
        if !spoiled && most >= 2 && event.timestamp - began <= tapTime {
            sink(most)
        }
        // Back to .possible for the next touches, never having recognized.
        state = .failed
    }

    override func reset() {
        super.reset()
        down = 0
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

// macOS: MyGo's pointer events carry a tablet's pressure already, and a
// trackpad's taps are clicks.
func makeTracker() throws -> any Tracker { throw NativeError.unsupported }

#endif
