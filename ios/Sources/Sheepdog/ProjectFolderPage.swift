import SheepdogKit
import SwiftUI

/// "Folder" of New project: the computer's folders that are free, those that are in use and by whom, and
/// the way to all others. One tap chooses.
struct ProjectFolderPage: View {
    /// Nil while they are read, or when they could not be.
    let folders: ProjectFolders?
    let computerName: String
    let failure: String?
    var new = ProjectNewFolder.Offer.none
    var projectName = ""
    let choose: (ProjectFolders.Folder) -> Void
    var chooseNew: () -> Void = {}
    /// It makes the new folder there.
    var choosePlace: (ProjectNewFolder.Place) -> Void = { _ in }
    var browsePlaces: () -> Void = {}
    let browse: () -> Void
    let tryAgain: () -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
                ComputerLine(computerName)
                switch new {
                case let .ready(new): SheetCard { newFolder(new) }.padding(.bottom, 12)
                case let .off(why):
                    SheetCard {
                        FolderRow(symbol: "folder.badge.plus", name: "New folder", detail: why, isPlain: true, isOff: true)
                            .accessibilityIdentifier("projectFolders.new")
                    }
                    .padding(.bottom, 12)
                case .none, .reading: EmptyView()
                }
                if let folders {
                    if !folders.free.isEmpty {
                        SheetLabel("Free")
                        SheetCard { rows(folders.free) }.padding(.bottom, 12)
                    }
                    if !folders.taken.isEmpty {
                        SheetLabel("In use")
                        SheetCard { rows(folders.taken) }.padding(.bottom, 12)
                    }
                } else if let failure {
                    VStack(alignment: .leading, spacing: 8) {
                        Text(failure).font(.subheadline).foregroundStyle(Theme.ink).accessibilityIdentifier("projectFolders.failed")
                        Button("Try again", action: tryAgain).buttonStyle(PillButtonStyle(fullWidth: false))
                    }
                    .padding(.bottom, 12)
                } else {
                    ProgressView("Reading \(computerName)…").frame(maxWidth: .infinity, minHeight: 88)
                }
                Button(action: browse) { PlaceRow(symbol: "folder", title: "Browse folders…", chevron: "chevron.right") }
                    .buttonStyle(UndimmedButtonStyle())
                    .accessibilityIdentifier("projectFolders.browse")
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 16)
            .frame(maxWidth: 660, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .sheetPaper()
        .navigationTitle("Folder")
        .computerUnderTitle(computerName)
        .navigationBarTitleDisplayMode(.inline)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("projectFolders")
    }

    @ViewBuilder
    private func newFolder(_ new: ProjectNewFolder) -> some View {
        Button(action: chooseNew) {
            FolderRow(symbol: "folder.badge.plus", name: "New folder",
                      detail: new.folder(projectName)?.display ?? "With the project's name, in \(new.place.display)", isPlain: true)
        }
        .buttonStyle(UndimmedButtonStyle())
        .accessibilityIdentifier("projectFolders.new")
        FolderRow.divider
        ChoiceRow(title: "Make it in", options: new.places.map { .init(value: $0.path, name: $0.display) } + [.init(value: "", name: "Browse folders…")],
                  chosen: Binding(get: { new.place.path }, set: { path in
                      if let place = new.places.first(where: { $0.path == path }) { choosePlace(place) } else { browsePlaces() }
                  }), identifier: "projectFolders.place")
    }

    private func rows(_ folders: [ProjectFolders.Folder]) -> some View {
        ForEach(folders) { folder in
            if folder.id != folders.first?.id { FolderRow.divider }
            Button { choose(folder) } label: { FolderRow(name: folder.name, detail: folder.detail, isOff: folder.isTaken) }
            .buttonStyle(UndimmedButtonStyle())
            .disabled(folder.isTaken)
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("projectFolders.\(folder.name)")
        }
    }
}
