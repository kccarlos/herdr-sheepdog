import SheepdogKit
import SwiftUI

// Projects in the lists: on iPhone at the top of the Agents page, on iPad in the sidebar. One group over
// all computers. What needs you stands first, and can be answered there.

/// A project that needs you, with the question and its answers: in the list, not only on its page.
struct ProjectNeedsYouCard: View {
    let item: ProjectListItem
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.openAgentWindow) private var openWindow

    private var route: ProjectRoute { ProjectRoute(computerID: item.computerID, id: item.head.id) }

    var body: some View {
        let head = item.head
        let page = model.projectPages.page(route, model)
        let detail = [item.computerName, head.workingWords].compactMap { $0 }.joined(separator: " · ").trimmedOrNil
        let ask = ProjectAsk.first(head, questions: page.computer?.questions ?? [])
        Group {
            switch ask {
            case let .decision(decision):
                ProjectDecisionCard(
                    decision: decision, name: head.name, detail: detail, answering: page.answering,
                    error: page.answerError.flatMap { $0.n == decision.n ? $0.text : nil }, most: Projects.answersInList, open: open,
                    choose: { page.choose(decision, option: $0) }
                )
            case let .permission(question, _, _):
                let card = model.projectCard(question, name: head.name, on: item.computerID)
                let current = model.currentComputerID
                ApprovalCardView(
                    card: card, idPrefix: "project.permission", meta: question.createdAt.map { Agent.duration(Date().timeIntervalSince($0)) },
                    questionLines: QuestionPresentation.questionLines, computer: model.other(than: item.computerID), openAsker: open,
                    answer: { model.answer(question: card.pending.id, options: $0, on: current) }
                )
            case nil:
                // The question is on its way, or only its terminal can show it.
                VStack(alignment: .leading, spacing: 8) {
                    ProjectCardHeader(name: head.name, detail: detail, open: open)
                    Text(head.line).font(.body.weight(.semibold)).foregroundStyle(Theme.ink).fixedSize(horizontal: false, vertical: true)
                }
                .modifier(ProjectCardFrame(needsYou: true))
            }
        }
        .modifier(StandsStill(mark: SettleMark(id: ask?.id ?? "")))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("flock.project.\(head.id)")
    }

    private func open() { openWindow(.project(route)) }
}

/// The group "Projects": its heading with New project, one row for each, and the archive.
struct ProjectsGroup: View {
    let projects: ProjectsList
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.openAgentWindow) private var openWindow
    @Environment(\.sceneID) private var sceneID
    @Environment(\.dynamicTypeSize) private var textSize

    var body: some View {
        VStack(spacing: 8) {
            heading
            if projects.isEmpty { empty }
            if !projects.others.isEmpty || !projects.archived.isEmpty { rows }
        }
    }

    private var heading: some View {
        let layout = textSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 0)) : AnyLayout(HStackLayout(spacing: 8))
        return layout {
            AgentSectionHeader(group: .working, count: projects.others.isEmpty ? nil : projects.others.count, title: "Projects")
            if !projects.isEmpty { newProject }
        }
    }

    private var newProject: some View {
        Button(action: start) {
            Label("New project", systemImage: "plus")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(Theme.primaryText)
                .frame(minHeight: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .fixedSize()
        .padding(.vertical, -6)
        .accessibilityIdentifier("projects.new")
    }

    private var empty: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Give a goal to one agent. It splits the work and brings the results back here.")
                .font(.subheadline)
                .foregroundStyle(Theme.ink)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityIdentifier("projects.empty")
            Button(action: start) { Label("New project", systemImage: "plus") }
                .buttonStyle(ProjectPillStyle())
                .accessibilityIdentifier("projects.new")
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.card, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line))
    }

    private var rows: some View {
        VStack(spacing: 0) {
            ForEach(projects.others) { item in
                if item.id != projects.others.first?.id { divider }
                ProjectListRow(item: item) { openWindow(.project(ProjectRoute(computerID: item.computerID, id: item.head.id))) }
            }
            if !projects.archived.isEmpty {
                if !projects.others.isEmpty { divider }
                ProjectsArchivedRow(count: projects.archived.count).padding(.horizontal, 14)
            }
        }
        .background(Theme.card, in: RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: Theme.Radius.card, style: .continuous).strokeBorder(Theme.line))
    }

    private var divider: some View { Rectangle().fill(Theme.line).frame(height: 1).padding(.leading, textSize.isAccessibilitySize ? 14 : 42) }

    private func start() { model.startProject(from: sceneID) }
}

extension SessionViewModel {
    func startProject(from sceneID: UUID?) {
        SceneCoordinator.shared.request(from: sceneID)
        presentation.present(.newProject)
    }
}

/// A project on the Agents page: its name, one sentence of its lead, and where it stands.
struct ProjectListRow: View {
    let item: ProjectListItem
    let open: () -> Void
    @Environment(\.dynamicTypeSize) private var textSize

    private var isLarge: Bool { textSize.isAccessibilitySize }
    private var chevron: some View { Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron) }

    /// "Ready" is green until it was opened; what waits for a tap of the owner is dark.
    private var line: Text {
        let words = item.line()
        if item.isNew, let ready = words.range(of: "Ready") {
            return Text(words[..<ready.lowerBound]).foregroundStyle(Theme.muted) + Text("Ready").fontWeight(.semibold).foregroundStyle(Theme.done)
                + Text(words[ready.upperBound...]).foregroundStyle(Theme.muted)
        }
        return Text(words).fontWeight(item.waitsForYou ? .semibold : .regular).foregroundStyle(item.waitsForYou ? Theme.ink : Theme.muted)
    }

    var body: some View {
        let head = item.head
        Button(action: open) {
            HStack(alignment: .top, spacing: 10) {
                if !isLarge { ProjectSignView(sign: item.sign).padding(.top, 2) }
                VStack(alignment: .leading, spacing: 2) {
                    if isLarge { HStack { ProjectSignView(sign: item.sign); Spacer(minLength: 8); chevron } }
                    Text(head.name)
                        .font(.body.weight(.semibold))
                        .foregroundStyle(Theme.ink)
                        .lineLimit(textSize.isAccessibilitySize ? nil : 1)
                    if let say = head.say?.trimmedOrNil {
                        Text(say).font(.footnote).foregroundStyle(Theme.muted).lineLimit(textSize.isAccessibilitySize ? 3 : 1)
                    }
                    line
                        .font(.footnote)
                        .lineLimit(isLarge ? nil : 2)
                }
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, alignment: .leading)
                if !isLarge { chevron.padding(.top, 4) }
            }
            .padding(14)
            .contentShape(Rectangle())
        }
        .buttonStyle(ProjectRowStyle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel([head.name, head.say, item.line()].compactMap { $0 }.joined(separator: ", "))
        .accessibilityAddTraits(.isButton)
        .accessibilityIdentifier("flock.project.\(head.id)")
    }
}

/// Darker under the finger: within a tenth of a second, also when the computer is slow.
private struct ProjectRowStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.background(configuration.isPressed ? Theme.fill : Color.clear)
    }
}

/// "Archived (4)", always the last row when there is one.
struct ProjectsArchivedRow: View {
    let count: Int
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID

    var body: some View {
        Button {
            SceneCoordinator.shared.request(from: sceneID)
            model.presentation.present(.archivedProjects)
        } label: {
            HStack(spacing: 10) {
                Image(systemName: "archivebox").font(.subheadline).frame(minWidth: 18)
                Text("Archived (\(count))").font(.subheadline)
                Spacer(minLength: 8)
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(Theme.chevron)
            }
            .foregroundStyle(Theme.muted)
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityIdentifier("projects.archived")
    }
}

/// The archive, of all computers.
struct ArchivedProjectsSheet: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @State private var failure: String?

    var body: some View {
        let archived = model.projectsList.archived
        NavigationStack {
            List {
                if let failure { Text(failure).font(.footnote).foregroundStyle(Theme.danger).accessibilityIdentifier("projects.archived.error") }
                ForEach(archived) { item in
                    let route = ProjectRoute(computerID: item.computerID, id: item.head.id)
                    HStack(spacing: 12) {
                        Button { model.presentation.dismiss(then: .openWindow(.project(route))) } label: {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(item.head.name).font(.body.weight(.semibold)).foregroundStyle(Theme.ink)
                                Text([item.computerName, item.head.say?.trimmedOrNil ?? item.head.lastAt.map { ProjectHead.when($0) }].compactMap { $0 }.joined(separator: " · "))
                                    .font(.footnote).foregroundStyle(Theme.muted).lineLimit(2)
                            }
                            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                            .contentShape(Rectangle())
                        }
                        .accessibilityHint("Opens it, to read")
                        ProjectTextButton("Take out") {
                            Task { failure = await model.takeOutOfArchive(route) }
                        }
                        .accessibilityLabel("Take \(item.head.name) out of the archive")
                        .accessibilityIdentifier("projects.archived.\(item.head.id).out")
                    }
                    .buttonStyle(.borderless) // in a list's row, each button takes its own tap
                }
            }
            .overlay {
                if archived.isEmpty { ContentUnavailableView("Nothing is archived", systemImage: "archivebox") }
            }
            .navigationTitle("Archived")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() }.accessibilityIdentifier("projects.archived.done") } }
        }
        .tint(Theme.primaryText)
        .task { for computer in model.projectComputers { await computer.projects.readArchive() } }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("projects.archivedSheet")
    }
}

extension SessionViewModel {
    /// Why it did not work; nil when it did.
    func takeOutOfArchive(_ route: ProjectRoute) async -> String? {
        guard let store = projectStore(route) else { return "That computer is no longer paired." }
        do {
            try await store.act(route.id, .archive(false))
            Haptics.tap()
            return nil
        } catch {
            return store.words(error)
        }
    }
}

/// "Archived · Undo", over the dock for 5 seconds.
struct ProjectUndoBar: View {
    @EnvironmentObject private var model: SessionViewModel
    @State private var failure: String?

    var body: some View {
        if let archived = model.projectPages.archived {
            HStack(spacing: 8) {
                Text(failure ?? "Archived").font(.subheadline).foregroundStyle(failure == nil ? Theme.ink : Theme.danger)
                Spacer(minLength: 8)
                ProjectTextButton("Undo") {
                    Task {
                        failure = await model.takeOutOfArchive(archived.route)
                        if failure == nil { model.projectPages.endUndo() }
                    }
                }
                .accessibilityLabel("Undo: take \(archived.name) out of the archive")
                .accessibilityIdentifier("projects.undo")
            }
            .padding(.horizontal, 16)
            .background(Capsule().fill(Theme.card).shadow(color: .black.opacity(0.12), radius: 10, y: 4))
            .overlay(Capsule().strokeBorder(Theme.line))
            .onChange(of: archived) { failure = nil }
        }
    }
}

// MARK: - The sidebar of iPad

/// The section "Projects" over the computers.
struct ProjectsSidebarSection: View {
    let projects: ProjectsList
    let selected: ProjectRoute?
    let open: (ProjectRoute) -> Void
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.sceneID) private var sceneID

    var body: some View {
        HStack {
            Text("Projects").font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink).accessibilityAddTraits(.isHeader)
            Spacer(minLength: 8)
            Button { model.startProject(from: sceneID) } label: {
                Image(systemName: "plus").font(.system(size: 15, weight: .semibold)).foregroundStyle(Theme.ink).frame(width: 44, height: 44).contentShape(Circle()).hoverEffect()
            }
            .buttonStyle(.plain)
            .accessibilityLabel("New project")
            .accessibilityIdentifier("projects.new")
        }
        .padding(.leading, 10)
        .padding(.top, 8)
        if projects.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                Text("Give a goal to one agent. It splits the work and brings the results back here.")
                    .font(.footnote).foregroundStyle(Theme.muted).fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("projects.empty")
                ProjectTextButton("New project") { model.startProject(from: sceneID) }
            }
            .padding(.horizontal, 10)
        }
        ForEach(projects.all) { item in row(item) }
        if !projects.archived.isEmpty { ProjectsArchivedRow(count: projects.archived.count).padding(.horizontal, 13) }
    }

    private func row(_ item: ProjectListItem) -> some View {
        let route = ProjectRoute(computerID: item.computerID, id: item.head.id)
        let isSelected = selected == route
        let needsYou = item.head.asksYou && !item.isOffline
        let shape = RoundedRectangle(cornerRadius: 10, style: .continuous)
        return Button { open(route) } label: {
            HStack(alignment: .firstTextBaseline, spacing: 12) {
                ProjectSignView(sign: item.sign).alignmentGuide(.firstTextBaseline) { $0[.bottom] - 3 }
                VStack(alignment: .leading, spacing: 1) {
                    Text(item.head.name).font(.body.weight(isSelected ? .semibold : .regular)).foregroundStyle(Theme.ink).lineLimit(2)
                    Text(item.line())
                        .font(.caption.weight(needsYou ? .semibold : .regular))
                        .foregroundStyle(needsYou ? Theme.blockedText : isSelected ? Theme.mutedOnFill : Theme.muted)
                        .lineLimit(2)
                }
                .multilineTextAlignment(.leading)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .frame(minHeight: 44)
            .background(shape.fill(isSelected ? Theme.line : .clear))
            .contentShape(.hoverEffect, shape)
            .contentShape(shape)
            .hoverEffect(.highlight)
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(item.head.name), \(item.line())")
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("sidebar.project.\(item.head.id)")
    }
}
