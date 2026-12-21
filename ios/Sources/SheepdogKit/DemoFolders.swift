import Foundation

/// The demo's folder tree (`/api/folders`): one project root, ~/code, with
/// the demo's spaces and free folders in it. New folders live in this copy.
struct DemoFolders {
    static let root = "/Users/demo/code"
    private static let home = "/Users/demo"

    /// Every folder by path, with whether it is a git checkout.
    private var git: [String: String] = [
        root: "",
        root + "/shop": "repo",
        root + "/shop/packages": "",
        root + "/shop/packages/api": "",
        root + "/shop/packages/web": "",
        root + "/shop/scripts": "",
        root + "/shop-fix-login": "worktree",
        root + "/website": "repo",
        root + "/website/content": "",
        root + "/notes": "",
    ]

    func exists(_ path: String) -> Bool { git[path] != nil }
    func isRepo(_ path: String) -> Bool { !(git[path] ?? "").isEmpty }

    private static func display(_ path: String) -> String { "~" + path.dropFirst(home.count) }

    private static func expand(_ path: String) -> String {
        var p = path.hasPrefix("~/") ? home + path.dropFirst(1) : path
        while p.count > 1, p.hasSuffix("/") { p.removeLast() }
        return p
    }

    /// The routes; nil for a path that is not one.
    mutating func handle(method: String, path: String, query: String?, body: [String: Any]) -> (status: Int, body: [String: Any])? {
        guard path == "/api/folders" else { return nil }
        let outside: (Int, [String: Any]) = (403, ["error": "that folder is outside the project folders", "reason": "outside_projects"])
        if method == "POST" {
            let parent = Self.expand(body["parent"] as? String ?? "")
            let name = body["name"] as? String ?? ""
            guard FolderPicker.validName(name) else { return (400, ["error": "bad name", "reason": "bad_name"]) }
            guard parent == Self.root || parent.hasPrefix(Self.root + "/") else { return outside }
            guard exists(parent) else { return (404, ["error": "no folder at that path", "reason": "not_a_folder"]) }
            let made = parent + "/" + name
            guard !exists(made) else { return (409, ["error": "a folder or file with that name is already there", "reason": "exists"]) }
            git[made] = ""
            return (201, ["path": made, "display": Self.display(made)])
        }
        guard let query else {
            return (200, ["roots": [["name": "code", "path": Self.root, "display": "~/code"]], "shell": true, "needs_access": [] as [Any]])
        }
        guard query.hasPrefix("/") || query.hasPrefix("~/") else { return (400, ["error": "paste a full path starting with / or ~/", "reason": "bad_path"]) }
        let target = Self.expand(query)
        guard !target.split(separator: "/").contains(".."), target == Self.root || target.hasPrefix(Self.root + "/") else { return outside }
        guard exists(target) else { return (404, ["error": "no folder at that path", "reason": "not_a_folder"]) }
        let children = git.keys.filter { ($0 as NSString).deletingLastPathComponent == target && $0 != target }
            .sorted { $0.lowercased() < $1.lowercased() }
        let atRoot = target == Self.root
        return (200, [
            "path": target, "display": Self.display(target), "name": (target as NSString).lastPathComponent,
            "root": Self.root, "parent": atRoot ? NSNull() as Any : (target as NSString).deletingLastPathComponent as Any,
            "git": git[target] ?? "", "can_start": !atRoot, "can_shell": true, "truncated": false, "needs_access": [] as [Any],
            "entries": children.map { ["name": ($0 as NSString).lastPathComponent, "path": $0, "git": git[$0] ?? ""] },
        ])
    }
}
