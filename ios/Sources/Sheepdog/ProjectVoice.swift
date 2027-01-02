import SheepdogKit
import SwiftUI

/// Talking on a project's page. Today this is the voice as everywhere else: it knows the projects by
/// their names, not which page is open. Binding a session to `route` (what "it" means, the name in the
/// bar, the questions it reads) belongs here and nowhere else in the page.
@MainActor
enum ProjectVoice {
    /// The round button of an empty field. True when the voice bar is to take the field's place.
    static func start(on route: ProjectRoute, _ model: SessionViewModel) -> Bool {
        if model.showsNoVoice {
            model.showNoVoice()
            return false
        }
        if !model.voice.wantsConnection { model.connect() }
        return true
    }
}
