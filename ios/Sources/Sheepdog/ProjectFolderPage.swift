import SheepdogKit
import SwiftUI

/// "Folder" of New project: the computer's folders that are free, those that are in use and by whom, and
/// the way to all others. One tap chooses.
struct ProjectFolderPage: View {
    /// Nil while they are read, or when they could not be.
    let folders: ProjectFolders?
    let computerName: String
    let failure: String?
    let choose: (ProjectFolders.Folder) -> Void
    let browse: () -> Void
    let tryAgain: () -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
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
        .navigationSubtitle(computerName)
        .navigationBarTitleDisplayMode(.inline)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("projectFolders")
    }

    private func rows(_ folders: [ProjectFolders.Folder]) -> some View {
        ForEach(folders) { folder in
            if folder.id != folders.first?.id { Rectangle().fill(Theme.line).frame(height: 1).padding(.leading, 46) }
            Button { choose(folder) } label: {
                HStack(spacing: 12) {
                    Image(systemName: "folder").dynamicTypeSize(...DynamicTypeSize.xxxLarge).foregroundStyle(folder.isTaken ? Theme.muted : Theme.ink).frame(minWidth: 20)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(folder.name).font(.body.weight(folder.isTaken ? .regular : .semibold)).foregroundStyle(folder.isTaken ? Theme.muted : Theme.ink)
                        Text(folder.detail).font(.footnote).foregroundStyle(Theme.muted)
                    }
                    .multilineTextAlignment(.leading)
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .frame(minHeight: 56)
                .contentShape(Rectangle())
            }
            .buttonStyle(UndimmedButtonStyle())
            .disabled(folder.isTaken)
            .accessibilityElement(children: .combine)
            .accessibilityIdentifier("projectFolders.\(folder.name)")
        }
    }
}
