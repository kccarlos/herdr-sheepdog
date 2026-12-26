import CryptoKit
import Foundation

// The files on a plan's card (dev/reference/ws-contract.md "Plans"), with the rules and the words of
// the web app's card (web/voice/planfiles.js). The assistant's list is its words and stands inside
// their frame; what is really there is Sheepdog's and stands outside, by number.

/// A file the assistant says the plan needs.
public struct ListedFile: Decodable, Equatable, Sendable {
    public let name: String
    public let bytes: Int64?
    public let sha256, note: String?

    public var line: String { [name, bytes.map(planFileSize)].compactMap { $0 }.joined(separator: ", ") }
}

/// A file that is there. Sheepdog cleaned its name, and counted and hashed it.
public struct AddedFile: Decodable, Equatable, Sendable {
    public let n: Int
    public let name: String
    public let bytes: Int64
    public let sha256, by: String
    /// The entry of the assistant's list it was added for, from 1.
    public let entry: Int?
    /// Why it is not the file that entry describes.
    public let problem: String?

    enum CodingKeys: String, CodingKey { case n, name, bytes, sha256, by, problem, entry = "for" }
}

/// A file the person picked. It waits or is on its way until `failure` says why it is not there.
public struct PlanUpload: Equatable, Identifiable, Sendable {
    public let id = UUID()
    /// Without its bytes once it cannot be sent again.
    public private(set) var file: Attachments.LoadedFile
    public let bytes: Int64
    public let entry: Int?
    public internal(set) var failure: String?
    public internal(set) var canRetry = false
    let sha256: String
    /// It was sent before, and may have arrived although no answer came.
    var tried = false

    init(_ file: Attachments.LoadedFile, entry: Int?) {
        self.file = file
        self.entry = entry
        bytes = Int64(file.data.count)
        if file.data.isEmpty {
            failure = "The file is empty."
        } else if file.data.count > Attachments.maxBytes {
            failure = Self.tooBig
        }
        sha256 = failure == nil ? SHA256.hash(data: file.data).map { String(format: "%02x", $0) }.joined() : ""
        if failure != nil { drop() }
    }

    mutating func drop() { file = .init(data: Data(), name: file.name, mimeType: file.mimeType) }

    static let tooBig = "A file has at most 20 MB."
    /// Without the bytes: the screen compares cards often.
    public static func == (a: Self, b: Self) -> Bool { a.id == b.id && a.failure == b.failure && a.canRetry == b.canRetry }
}

/// What was picked and is still read from the phone or iCloud.
public struct PlanReading: Equatable, Sendable {
    public let id = UUID()
    public let name: String
    public let entry: Int?
}

/// One line of the card's Files.
public struct PlanFileRow: Equatable, Identifiable, Sendable {
    public enum What: Equatable, Sendable {
        case missing(entry: Int)
        case added(Int)
        case adding(UUID)
        case failed(UUID, canRetry: Bool)
    }

    public let what: What
    public let title: String
    /// Its name and size.
    public var detail: String?
    public var problem: String?
    /// What to know before a photo is picked for it.
    public var note: String?
    public var id: String { "\(what)" }
}

func planFileSize(_ bytes: Int64) -> String { bytes.formatted(.byteCount(style: .file)) }

extension PlanCard {
    /// Whether a file is on its way: Start waits for it.
    public var isAdding: Bool { reading != nil || nextUpload != nil }
    public var nextUpload: PlanUpload? { uploads.first { $0.failure == nil } }
    public var takesFiles: Bool { plan.state == .waiting }
    /// What closing the card now leaves out.
    public var unfinished: [String] { (reading.map { [$0.name] } ?? []) + uploads.filter { $0.failure == nil }.map(\.file.name) }
    /// How many more files the plan takes.
    public var room: Int { max(0, Self.maxFiles - (plan.added?.count ?? 0) - uploads.count) }
    public static let maxFiles = 20
    /// Whether the list has the checksum of this entry: only the unchanged file can match it.
    public func isExact(_ entry: Int?) -> Bool { entry.map { plan.files?[$0 - 1].sha256?.nonEmpty != nil } ?? false }
    public var filesHeading: String? { (plan.files?.count).flatMap { $0 == 0 ? nil : "This plan needs \(Self.count($0))" } }
    public var addTitle: String { filesHeading == nil ? "Add a file" : "Add another file" }

    /// Next to Start: what it would start without. `short`: there is little room at the largest text.
    public func missingNote(short: Bool = false) -> String? {
        let missing = (plan.files ?? []).indices.filter { !isThere($0 + 1) }.count
        guard missing > 0 else { return nil }
        let one = missing == 1
        return "\(Self.count(missing)) \(one ? "is" : "are") missing." + (short ? "" : " You can start without \(one ? "it" : "them").")
    }

    public var fileRows: [PlanFileRow] {
        let kept = plan.isOpen || plan.state == .started // a plan that is over has none
        let added = kept ? plan.added ?? [] : []
        var rows: [PlanFileRow] = []
        for entry in (kept ? plan.files ?? [] : []).indices.map({ $0 + 1 }) {
            let here = added.filter { $0.entry == entry }.map(row) + uploads.filter { $0.entry == entry }.map(row) + readingRows(entry)
            rows += here.isEmpty ? [PlanFileRow(what: .missing(entry: entry), title: "File \(entry): missing", note: takesFiles && isExact(entry) ? Self.exactNote : nil)] : here
        }
        return rows + added.filter { $0.entry == nil }.map(row) + uploads.filter { $0.entry == nil || !kept }.map(row) + readingRows(nil)
    }
    static let exactNote = "If you pick a photo, it keeps its time and place, because the list names the exact file."

    private func readingRows(_ entry: Int?) -> [PlanFileRow] {
        guard let reading, reading.entry == entry else { return [] }
        return [PlanFileRow(what: .adding(reading.id), title: "\(Self.place(entry)): adding…", detail: reading.name)]
    }

    public mutating func read(_ name: String, entry: Int?) -> UUID {
        fileProblem = nil
        let new = PlanReading(name: name, entry: entry)
        reading = new
        return new.id
    }

    /// `entry`: the one the person pressed Add for; nil finds the entry by the file's name.
    public mutating func pick(_ files: [Attachments.LoadedFile], entry: Int? = nil) {
        fileProblem = nil
        reading = nil
        for file in files {
            let named = (plan.files ?? []).indices.first { i in
                plan.files?[i].name.split(separator: "/").last?.lowercased() == file.name.lowercased() && !isThere(i + 1) && !uploads.contains { $0.entry == i + 1 }
            }
            uploads.append(PlanUpload(file, entry: entry ?? named.map { $0 + 1 }))
        }
    }

    public mutating func dropUpload(_ id: UUID) {
        uploads.removeAll { $0.id == id }
        if reading?.id == id { reading = nil }
    }

    public mutating func retryUpload(_ id: UUID) {
        guard let i = uploads.firstIndex(where: { $0.id == id }) else { return }
        uploads[i].failure = nil
    }

    /// The caller then reads the plan again: the file may have arrived although no answer came.
    public mutating func uploadFailed(_ id: UUID, _ error: Error, computerName: String, linkUsable: Bool) {
        guard let i = uploads.firstIndex(where: { $0.id == id }) else { return }
        uploads[i].failure = Self.reason(error, computerName: computerName, linkUsable: linkUsable)
        if case .rejected(413, _) = error as? DaemonError {
            uploads[i].canRetry = false
        } else if case .rejected(415, _) = error as? DaemonError {
            uploads[i].canRetry = false
        } else {
            uploads[i].canRetry = true
        }
        uploads[i].tried = true
        if !uploads[i].canRetry { uploads[i].drop() }
    }

    public mutating func removeFailed(_ n: Int, _ error: Error, computerName: String, linkUsable: Bool) {
        guard let name = plan.added?.first(where: { $0.n == n })?.name else { return }
        fileProblem = "\(name) was not removed. " + Self.reason(error, computerName: computerName, linkUsable: linkUsable)
    }

    /// Whether the person's own files are all that changed. An upload whose file is there now is done.
    mutating func onlyOwnFiles(_ fresh: AssistantPlan, removed: Int?) -> Bool {
        let was = plan.added ?? [], now = fresh.added ?? []
        let before = was.filter { $0.n != removed }
        var strange = false
        for file in now where !was.contains(where: { $0.n == file.n }) {
            if let i = uploads.firstIndex(where: { !$0.sha256.isEmpty && $0.sha256 == file.sha256 && $0.entry == file.entry }) {
                uploads.remove(at: i)
            } else {
                strange = true
            }
        }
        if let removed, !now.contains(where: { $0.n == removed }) { fileProblem = nil }
        return !strange && now != was && now.starts(with: before) && fresh.isSame(as: plan)
    }

    private func isThere(_ entry: Int) -> Bool { plan.added?.contains { $0.entry == entry } == true }
    private static func count(_ n: Int) -> String { n == 1 ? "1 file" : "\(n) files" }
    private static func place(_ entry: Int?) -> String { entry.map { "File \($0)" } ?? "Another file" }

    private func row(_ file: AddedFile) -> PlanFileRow {
        PlanFileRow(what: .added(file.n), title: "\(Self.place(file.entry)): added by \(file.by == "person" ? "you" : plan.source)",
                    detail: "\(file.name), \(planFileSize(file.bytes))",
                    problem: file.problem?.nonEmpty.map { takesFiles ? $0 + " You can remove it and add the right one." : $0 })
    }

    private func row(_ upload: PlanUpload) -> PlanFileRow {
        PlanFileRow(what: upload.failure == nil ? .adding(upload.id) : .failed(upload.id, canRetry: upload.canRetry),
                    title: "\(Self.place(upload.entry)): \(upload.failure == nil ? "adding…" : "not added")",
                    detail: "\(upload.file.name), \(planFileSize(upload.bytes))", problem: upload.failure)
    }

    private static func reason(_ error: Error, computerName: String, linkUsable: Bool) -> String {
        if let refusal = error as? FactoryRefusal, refusal.code != "proof_required" { return refusal.message }
        if case let .rejected(status, _) = error as? DaemonError {
            switch status {
            case 400: return "The file did not arrive whole. Try again."
            case 403: return "Files are off on \(computerName), like the shell. Turn on Shell from your phone on its setup page, then try again."
            case 408: return "The upload took too long. Try again with a faster connection."
            case 413: return PlanUpload.tooBig
            case 415: return "Only pictures, text, PDF and ZIP files can be added."
            default: break
            }
        }
        if ActionRunner.isTransport(error) { return "\(computerName) did not answer. Try again." }
        return factoryActionError(error, computerName: computerName, linkUsable: linkUsable, retry: "try again")
    }
}

extension DaemonClient {
    /// `POST /api/plans/{id}/files`: the daemon takes 15 minutes for one file; this gives up after two without progress.
    /// One that was sent before is sent again only when the plan does not have it.
    public func addPlanFile(_ id: String, _ upload: PlanUpload) async throws -> AssistantPlan {
        if upload.tried {
            let now = try await plan(id)
            if now.added?.contains(where: { $0.sha256 == upload.sha256 && $0.entry == upload.entry }) == true { return now }
        }
        let boundary = "sheepdog-\(UUID().uuidString)"
        let body = Attachments.multipartBody(data: upload.file.data, fileName: upload.file.name, mimeType: upload.file.mimeType, boundary: boundary)
        let entry = upload.entry.map { [URLQueryItem(name: "for", value: "\($0)")] } ?? []
        var req = try request(encodedPath: planPath(id) + "/files", query: entry, method: "POST", body: body)
        req.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
        req.timeoutInterval = 120
        return try await factoryReply(AssistantPlan.self, request: req, what: "the plan with the file", structuredRefusal: true)
    }

    public func removePlanFile(_ id: String, _ n: Int) async throws -> AssistantPlan {
        let req = try request(encodedPath: planPath(id) + "/files/\(n)", method: "DELETE")
        return try await factoryReply(AssistantPlan.self, request: req, what: "the plan without the file", structuredRefusal: true)
    }
}
