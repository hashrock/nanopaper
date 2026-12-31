import Foundation
#if canImport(UIKit)
import UIKit
#endif

// The implementation of package cloud: the files in Documents/drawings of
// the app's iCloud container. A metadata query lists them, as only it knows
// of those not on this device yet, and every read and write is coordinated
// with the system, which may be carrying the file at the time.

#if os(iOS)

func makeFolder() throws -> any Folder { CloudFolder() }

final class CloudFolder: Folder, @unchecked Sendable {
    private let lock = NSLock()
    private var dir: URL?
    private var sink: (@Sendable () -> Void)?
    private var gathered = false
    // On the main thread alone.
    private var query: NSMetadataQuery?
    private var observers: [NSObjectProtocol] = []

    private func locked<T>(_ body: () throws -> T) rethrows -> T {
        lock.lock()
        defer { lock.unlock() }
        return try body()
    }

    private func url(_ name: String) throws -> URL {
        guard let dir = locked({ dir }) else { throw CloudError.unavailable }
        return dir.appendingPathComponent(name)
    }

    func open(container: String) async throws {
        // Slow the first time, so not on the main thread: this is not.
        guard FileManager.default.ubiquityIdentityToken != nil,
              let root = FileManager.default.url(forUbiquityContainerIdentifier: container)
        else { throw CloudError.unavailable }
        let d = root.appendingPathComponent("Documents").appendingPathComponent("drawings")
        try FileManager.default.createDirectory(at: d, withIntermediateDirectories: true)
        locked { dir = d }
        await MainActor.run { self.startQuery() }
    }

    @MainActor private func startQuery() {
        guard query == nil else { return }
        let q = NSMetadataQuery()
        q.searchScopes = [NSMetadataQueryUbiquitousDocumentsScope]
        q.predicate = NSPredicate(format: "%K LIKE '*'", NSMetadataItemFSNameKey)
        for n in [Notification.Name.NSMetadataQueryDidFinishGathering, .NSMetadataQueryDidUpdate] {
            observers.append(NotificationCenter.default.addObserver(forName: n, object: q, queue: .main) { [weak self] _ in
                guard let self else { return }
                let f = self.locked { () -> (@Sendable () -> Void)? in
                    self.gathered = true
                    return self.sink
                }
                f?()
            })
        }
        query = q
        q.start()
    }

    func list() async throws -> [File] {
        // Until the query has seen everything, a file missing says nothing.
        for _ in 0..<200 where !locked({ gathered }) {
            try await Task.sleep(nanoseconds: 100_000_000)
        }
        guard locked({ gathered }), FileManager.default.ubiquityIdentityToken != nil,
              let d = locked({ dir })
        else { throw CloudError.unavailable }
        let base = d.standardizedFileURL.resolvingSymlinksInPath().path
        return await MainActor.run { () -> [File] in
            guard let q = self.query else { return [] }
            q.disableUpdates()
            defer { q.enableUpdates() }
            return q.results.compactMap { r in
                guard let item = r as? NSMetadataItem,
                      let u = item.value(forAttribute: NSMetadataItemURLKey) as? URL,
                      u.deletingLastPathComponent().standardizedFileURL.resolvingSymlinksInPath().path == base
                else { return nil }
                let at = (item.value(forAttribute: NSMetadataItemFSContentChangeDateKey) as? Date)?.timeIntervalSince1970 ?? 0
                let size = (item.value(forAttribute: NSMetadataItemFSSizeKey) as? NSNumber)?.int64Value ?? 0
                let status = item.value(forAttribute: NSMetadataUbiquitousItemDownloadingStatusKey) as? String
                let clash = (item.value(forAttribute: NSMetadataUbiquitousItemHasUnresolvedConflictsKey) as? NSNumber)?.boolValue ?? false
                return File(name: u.lastPathComponent, stamp: "\(at)-\(size)",
                            ready: status == NSMetadataUbiquitousItemDownloadingStatusCurrent, conflicted: clash)
            }
        }
    }

    func fetch(name: String) async throws {
        try FileManager.default.startDownloadingUbiquitousItem(at: try url(name))
    }

    /// Runs body with the file's URL as the system coordinates it.
    private func coordinate<T>(_ start: (NSFileCoordinator, NSErrorPointer, @escaping (URL) -> Void) -> Void,
                               _ body: @escaping (URL) throws -> T) throws -> T {
        var failed: NSError?
        var result: Result<T, Error>?
        start(NSFileCoordinator(filePresenter: nil), &failed) { u in
            result = Result { try body(u) }
        }
        if let failed { throw failed }
        guard let result else { throw CocoaError(.fileReadUnknown) }
        return try result.get()
    }

    func read(name: String) async throws -> Data {
        let u = try url(name)
        return try coordinate({ $0.coordinate(readingItemAt: u, options: [], error: $1, byAccessor: $2) }) {
            try Data(contentsOf: $0)
        }
    }

    /// Fails unless the file holds was, or for an empty was is not there.
    private static func check(_ u: URL, holds was: Data) throws {
        if FileManager.default.fileExists(atPath: u.path) {
            guard !was.isEmpty, try Data(contentsOf: u) == was else { throw CloudError.changed }
        } else if !was.isEmpty {
            throw CloudError.changed
        }
    }

    func write(name: String, data: Data, was: Data) async throws {
        let u = try url(name)
        try coordinate({ $0.coordinate(writingItemAt: u, options: .forReplacing, error: $1, byAccessor: $2) }) {
            try Self.check($0, holds: was)
            try data.write(to: $0, options: .atomic)
        }
    }

    func remove(name: String, was: Data) async throws {
        let u = try url(name)
        try coordinate({ $0.coordinate(writingItemAt: u, options: .forDeleting, error: $1, byAccessor: $2) }) {
            try Self.check($0, holds: was)
            try FileManager.default.removeItem(at: $0)
        }
    }

    private static func id(_ v: NSFileVersion) -> String {
        "\(v.modificationDate?.timeIntervalSince1970 ?? 0)-\(v.localizedNameOfSavingComputer ?? "")"
    }

    func conflicts(name: String) async throws -> [Version] {
        let u = try url(name)
        return try (NSFileVersion.unresolvedConflictVersionsOfItem(at: u) ?? []).map { v in
            let data = try coordinate({ $0.coordinate(readingItemAt: v.url, options: [], error: $1, byAccessor: $2) }) {
                try Data(contentsOf: $0)
            }
            return Version(id: Self.id(v), data: data)
        }
    }

    func resolve(name: String, ids: [String]) async throws {
        for v in NSFileVersion.unresolvedConflictVersionsOfItem(at: try url(name)) ?? [] where ids.contains(Self.id(v)) {
            v.isResolved = true
            try v.remove()
        }
    }

    func watch(f: @escaping @Sendable () -> Void) -> any Closer {
        locked { sink = f }
        return NativeCloser { [weak self] in
            guard let self else { return }
            self.locked {
                self.sink = nil
                self.gathered = false
                self.dir = nil
            }
            DispatchQueue.main.async {
                self.query?.stop()
                self.query = nil
                self.observers.forEach { NotificationCenter.default.removeObserver($0) }
                self.observers = []
            }
        }
    }

    func awake() -> any Closer {
        let t = BackgroundTime()
        DispatchQueue.main.async { MainActor.assumeIsolated { t.begin() } }
        return NativeCloser { DispatchQueue.main.async { MainActor.assumeIsolated { t.end() } } }
    }
}

@MainActor
private final class BackgroundTime {
    private var id = UIBackgroundTaskIdentifier.invalid

    nonisolated init() {}

    func begin() {
        id = UIApplication.shared.beginBackgroundTask(withName: "iCloud") { [weak self] in
            MainActor.assumeIsolated { self?.end() }
        }
    }

    func end() {
        guard id != .invalid else { return }
        UIApplication.shared.endBackgroundTask(id)
        id = .invalid
    }
}

#else

// macOS: the app keeps its drawings on the Mac alone.
func makeFolder() throws -> any Folder { throw NativeError.unsupported }

#endif
