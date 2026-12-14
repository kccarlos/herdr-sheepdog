import Security
import XCTest
@testable import SheepdogKit

/// The screen session's states (design board 11): a pure reducer, tested
/// without a network or a clock. High Performance only, one quiet reconnect,
/// back within 60 s resumes, later reconnects behind Face ID.
final class ScreenSessionMachineTests: XCTestCase {
    private let offPage = ScreenFailurePage(.screenSharingOff)

    private func connected(saved: Bool = true) -> ScreenSessionMachine {
        var machine = ScreenSessionMachine()
        if saved {
            _ = machine.handle(.showScreen(passwordSaved: true))
            _ = machine.handle(.unlock(.password))
        } else {
            _ = machine.handle(.showScreen(passwordSaved: false))
            _ = machine.handle(.signedIn)
        }
        _ = machine.handle(.connected)
        return machine
    }

    func testASavedPasswordUnlocksWithFaceIDThenConnects() {
        var machine = ScreenSessionMachine()
        XCTAssertEqual(machine.state, .idle(faceIDCancelled: false))
        XCTAssertEqual(machine.handle(.showScreen(passwordSaved: true)), [.unlock])
        XCTAssertEqual(machine.state, .unlocking)
        XCTAssertEqual(machine.handle(.unlock(.password)), [.connect])
        XCTAssertEqual(machine.state, .connecting(.reaching))
        XCTAssertEqual(machine.handle(.step(.signingIn)), [])
        XCTAssertEqual(machine.state, .connecting(.signingIn))
        XCTAssertEqual(machine.handle(.connected), [])
        XCTAssertEqual(machine.state, .connected(screenLocked: false))
    }

    func testNothingSavedGoesToTheSignInPage() {
        var machine = ScreenSessionMachine()
        XCTAssertEqual(machine.handle(.showScreen(passwordSaved: false)), [])
        XCTAssertEqual(machine.state, .signingIn(rejected: false))
        XCTAssertEqual(machine.handle(.signedIn), [.connect])
        XCTAssertEqual(machine.state, .connecting(.reaching))
    }

    /// Face ID cancelled is the person's choice: a note, not a failure (8 b).
    func testFaceIDCancelledIsANoteOnTheComputerPage() {
        var machine = ScreenSessionMachine()
        _ = machine.handle(.showScreen(passwordSaved: true))
        XCTAssertEqual(machine.handle(.unlock(.cancelled)), [])
        XCTAssertEqual(machine.state, .idle(faceIDCancelled: true))
    }

    /// The saved password is gone (or no passcode): ask for it.
    func testAnUnlockThatFindsNothingAsksForThePassword() {
        var machine = ScreenSessionMachine()
        _ = machine.handle(.showScreen(passwordSaved: true))
        XCTAssertEqual(machine.handle(.unlock(.nothing)), [])
        XCTAssertEqual(machine.state, .signingIn(rejected: false))
    }

    /// `.credentials` with attempt 2 or more, and authenticationFailed.
    func testARejectedPasswordShowsTheSignInPageWithItsError() {
        var machine = ScreenSessionMachine()
        _ = machine.handle(.showScreen(passwordSaved: true))
        _ = machine.handle(.unlock(.password))
        _ = machine.handle(.credentialsRejected)
        XCTAssertEqual(machine.state, .signingIn(rejected: true))

        var other = ScreenSessionMachine()
        _ = other.handle(.showScreen(passwordSaved: false))
        _ = other.handle(.signedIn)
        XCTAssertEqual(other.handle(.failed(ScreenFailurePage(.wrongPassword))), [])
        XCTAssertEqual(other.state, .signingIn(rejected: true))
    }

    func testSomeoneAtTheMacChoosesThenWaits() {
        var machine = ScreenSessionMachine()
        _ = machine.handle(.showScreen(passwordSaved: false))
        _ = machine.handle(.signedIn)
        _ = machine.handle(.someoneAtTheMac)
        XCTAssertEqual(machine.state, .choosing)
        _ = machine.handle(.chose(askToShare: true))
        XCTAssertEqual(machine.state, .waitingForMac)
        _ = machine.handle(.connected)
        XCTAssertEqual(machine.state, .connected(screenLocked: false))

        var own = ScreenSessionMachine()
        _ = own.handle(.showScreen(passwordSaved: false))
        _ = own.handle(.signedIn)
        _ = own.handle(.someoneAtTheMac)
        _ = own.handle(.chose(askToShare: false))
        XCTAssertEqual(own.state, .connecting(.signingIn))
    }

    func testTheWaitingStepIsTheWaitingPage() {
        var machine = ScreenSessionMachine()
        _ = machine.handle(.showScreen(passwordSaved: false))
        _ = machine.handle(.signedIn)
        _ = machine.handle(.step(.waitingForMac))
        XCTAssertEqual(machine.state, .waitingForMac)
    }

    /// Every failure is a page with the fix; the password in memory goes.
    func testAFailureIsAPageAndDropsThePassword() {
        var machine = ScreenSessionMachine()
        _ = machine.handle(.showScreen(passwordSaved: true))
        _ = machine.handle(.unlock(.password))
        XCTAssertEqual(machine.handle(.failed(offPage)), [.forgetPassword])
        XCTAssertEqual(machine.state, .failed(offPage))
        // Try again is a new connection, behind Face ID again.
        XCTAssertEqual(machine.handle(.showScreen(passwordSaved: true)), [.unlock])
    }

    /// `cancelled` has no page: back to the computer page.
    func testACancelledAttemptGoesBackQuietly() {
        var machine = ScreenSessionMachine()
        _ = machine.handle(.showScreen(passwordSaved: false))
        _ = machine.handle(.signedIn)
        XCTAssertEqual(machine.handle(.failed(nil)), [.forgetPassword])
        XCTAssertEqual(machine.state, .idle(faceIDCancelled: false))
    }

    func testTheLockedNoticeComesAndGoes() {
        var machine = connected()
        _ = machine.handle(.screenLocked(true))
        XCTAssertEqual(machine.state, .connected(screenLocked: true))
        _ = machine.handle(.screenLocked(false))
        XCTAssertEqual(machine.state, .connected(screenLocked: false))
    }

    /// A recoverable drop reconnects once, with the password in memory: no
    /// second Face ID. Then the password goes, and a second drop is a page.
    func testOneQuietReconnectWithoutASecondUnlock() {
        var machine = connected()
        let lost = ScreenFailurePage(.cantReach)
        XCTAssertEqual(machine.handle(.dropped(lost, recoverable: true)), [.connect])
        XCTAssertEqual(machine.state, .reconnecting)
        XCTAssertEqual(machine.handle(.step(.signingIn)), [])
        XCTAssertEqual(machine.state, .reconnecting)
        XCTAssertEqual(machine.handle(.connected), [.forgetPassword])
        XCTAssertEqual(machine.state, .connected(screenLocked: false))
        XCTAssertEqual(machine.handle(.dropped(lost, recoverable: true)), [.forgetPassword])
        XCTAssertEqual(machine.state, .failed(lost))
    }

    /// The Mac always asks who is at it, on a reconnect too (board 11's
    /// Connecting rows): the choice shows, and the reconnect still ends by
    /// dropping the password.
    func testSomeoneAtTheMacDuringAQuietReconnect() {
        var machine = connected()
        _ = machine.handle(.dropped(ScreenFailurePage(.cantReach), recoverable: true))
        XCTAssertEqual(machine.handle(.someoneAtTheMac), [])
        XCTAssertEqual(machine.state, .choosing)
        _ = machine.handle(.chose(askToShare: true))
        XCTAssertEqual(machine.state, .waitingForMac)
        XCTAssertEqual(machine.handle(.connected), [.forgetPassword])
        XCTAssertEqual(machine.state, .connected(screenLocked: false))

        var own = connected()
        _ = own.handle(.dropped(ScreenFailurePage(.cantReach), recoverable: true))
        _ = own.handle(.someoneAtTheMac)
        _ = own.handle(.chose(askToShare: false))
        XCTAssertEqual(own.state, .reconnecting)
        XCTAssertEqual(own.handle(.connected), [.forgetPassword])
    }

    func testSomeoneAtTheMacDuringAFaceIDReconnect() {
        var machine = connected()
        _ = machine.handle(.background)
        _ = machine.handle(.foreground(away: 90))
        _ = machine.handle(.unlock(.password))
        _ = machine.handle(.step(.waitingForMac))
        XCTAssertEqual(machine.state, .waitingForMac)
        XCTAssertEqual(machine.handle(.connected), [.forgetPassword])

        var choosing = connected()
        _ = choosing.handle(.background)
        _ = choosing.handle(.foreground(away: 90))
        _ = choosing.handle(.unlock(.password))
        _ = choosing.handle(.someoneAtTheMac)
        XCTAssertEqual(choosing.state, .choosing)
    }

    /// A fresh connection after a reconnect does not count as one.
    func testAFreshConnectionDoesNotForgetLikeAReconnect() {
        var machine = connected()
        _ = machine.handle(.dropped(ScreenFailurePage(.cantReach), recoverable: true))
        _ = machine.handle(.done)
        _ = machine.handle(.showScreen(passwordSaved: false))
        _ = machine.handle(.signedIn)
        XCTAssertEqual(machine.handle(.connected), [])
    }

    func testTheReconnectFailingShowsItsPage() {
        var machine = connected()
        _ = machine.handle(.dropped(ScreenFailurePage(.cantReach), recoverable: true))
        XCTAssertEqual(machine.handle(.failed(offPage)), [.forgetPassword])
        XCTAssertEqual(machine.state, .failed(offPage))
    }

    /// The session ended on the Mac (8 a): no automatic retry.
    func testEndedOnTheMacIsAPage() {
        var machine = connected()
        let ended = ScreenFailurePage(.endedOnMac)
        XCTAssertEqual(machine.handle(.dropped(ended, recoverable: false)), [.forgetPassword])
        XCTAssertEqual(machine.state, .failed(ended))
    }

    func testBackWithinSixtySecondsResumes() {
        var machine = connected()
        XCTAssertEqual(machine.handle(.background), [.suspend])
        XCTAssertEqual(machine.state, .suspended)
        XCTAssertEqual(machine.handle(.foreground(away: 60)), [.resume])
        XCTAssertEqual(machine.state, .connected(screenLocked: false))
    }

    /// Back after more than 60 s (14 c): the session goes, and one reconnect
    /// runs behind Face ID; cancelling it returns to the computer page.
    func testBackLaterReconnectsBehindFaceID() {
        var machine = connected()
        _ = machine.handle(.background)
        XCTAssertEqual(machine.handle(.foreground(away: 61)), [.disconnect, .forgetPassword, .unlock])
        XCTAssertEqual(machine.state, .reconnecting)
        XCTAssertEqual(machine.handle(.unlock(.password)), [.connect])
        XCTAssertEqual(machine.state, .reconnecting)
        _ = machine.handle(.connected)
        XCTAssertEqual(machine.state, .connected(screenLocked: false))

        var cancelled = connected()
        _ = cancelled.handle(.background)
        _ = cancelled.handle(.foreground(away: 180))
        _ = cancelled.handle(.unlock(.cancelled))
        XCTAssertEqual(cancelled.state, .idle(faceIDCancelled: true))
    }

    /// iOS drops the socket in the background: the drop waits for the
    /// person, and coming back reconnects behind Face ID whatever the time
    /// (14 c), never quietly in the background.
    func testADropWhileAwayReconnectsBehindFaceIDOnReturn() {
        var machine = connected()
        _ = machine.handle(.background)
        XCTAssertEqual(machine.handle(.dropped(ScreenFailurePage(.cantReach), recoverable: true)), [])
        XCTAssertEqual(machine.state, .suspended)
        XCTAssertEqual(machine.handle(.foreground(away: 10)), [.disconnect, .forgetPassword, .unlock])
        XCTAssertEqual(machine.state, .reconnecting)

        var ended = connected()
        _ = ended.handle(.background)
        XCTAssertEqual(ended.handle(.dropped(ScreenFailurePage(.endedOnMac), recoverable: false)), [.forgetPassword])
        XCTAssertEqual(ended.state, .failed(ScreenFailurePage(.endedOnMac)))

        var late = connected()
        _ = late.handle(.background)
        _ = late.handle(.dropped(ScreenFailurePage(.cantReach), recoverable: true))
        XCTAssertEqual(late.handle(.foreground(away: 300)), [.disconnect, .forgetPassword, .unlock])
    }

    /// The Face ID reconnect is the session's one reconnect: the password
    /// is gone after it, so a later drop is a page, never a connect.
    func testTheFaceIDReconnectUsesUpTheQuietOne() {
        var machine = connected()
        _ = machine.handle(.background)
        _ = machine.handle(.foreground(away: 61))
        _ = machine.handle(.unlock(.password))
        XCTAssertEqual(machine.handle(.connected), [.forgetPassword])
        let lost = ScreenFailurePage(.cantReach)
        XCTAssertEqual(machine.handle(.dropped(lost, recoverable: true)), [.forgetPassword])
        XCTAssertEqual(machine.state, .failed(lost))
    }

    /// A rejected password is asked for again while the attempt waits in the
    /// back end's prompt: the new one answers it, it starts nothing new.
    /// After authenticationFailed the attempt is over, so it connects anew.
    func testANewPasswordAnswersThePendingPrompt() {
        var machine = ScreenSessionMachine()
        _ = machine.handle(.showScreen(passwordSaved: false))
        _ = machine.handle(.signedIn)
        _ = machine.handle(.credentialsRejected)
        XCTAssertEqual(machine.handle(.signedIn), [.answer])
        XCTAssertEqual(machine.state, .connecting(.signingIn))
        _ = machine.handle(.failed(ScreenFailurePage(.wrongPassword)))
        XCTAssertEqual(machine.state, .signingIn(rejected: true))
        XCTAssertEqual(machine.handle(.signedIn), [.connect])
    }

    func testDoneEndsTheSessionFromAnywhere() {
        var machine = connected()
        XCTAssertEqual(machine.handle(.done), [.disconnect, .forgetPassword])
        XCTAssertEqual(machine.state, .idle(faceIDCancelled: false))

        var connecting = ScreenSessionMachine()
        _ = connecting.handle(.showScreen(passwordSaved: false))
        _ = connecting.handle(.signedIn)
        XCTAssertEqual(connecting.handle(.done), [.disconnect, .forgetPassword])
    }

    /// Events that do not belong to a state change nothing.
    func testStrayEventsAreIgnored() {
        var machine = ScreenSessionMachine()
        XCTAssertEqual(machine.handle(.connected), [])
        XCTAssertEqual(machine.handle(.background), [])
        XCTAssertEqual(machine.handle(.dropped(offPage, recoverable: true)), [])
        XCTAssertEqual(machine.state, .idle(faceIDCancelled: false))
    }

    func testEveryPageHasAButton() {
        for kind in ScreenFailurePage.Kind.allCases {
            XCTAssertFalse(ScreenFailurePage(kind).buttons.isEmpty, "\(kind)")
        }
    }

    /// The credential store's read becomes the machine's unlock event:
    /// found → password, cancelled → cancelled, anything else → nothing
    /// (the sign-in page).
    func testTheStoreReadMapsToTheUnlockResult() {
        let pair = ScreenCredential(account: "studio", password: "pw")
        XCTAssertEqual(ScreenUnlock(.found(pair)), .password)
        XCTAssertEqual(ScreenUnlock(.cancelled), .cancelled)
        XCTAssertEqual(ScreenUnlock(.none), .nothing)
        XCTAssertEqual(ScreenUnlock(.noPasscode), .nothing)
        XCTAssertEqual(ScreenUnlock(.failed(errSecInteractionNotAllowed)), .nothing)
    }
}
