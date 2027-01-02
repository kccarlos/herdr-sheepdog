# App Store review audit (iPhone and iPad app)

An audit of the iPhone and iPad app in [ios/](../../ios/README.md) against Apple's App
Store rules, done before the first App Store submission. The goal is to pass review the first
time. This page does not change product code. It lists what passes, what needs a fix, and what
the CEO decided (2026-10-26), plus drafts for every App Store Connect form.

Audited on 2026-10-25 against `main` at `7347491d` (app 0.1.20). Sources were fetched the same
day:

- the [App Review Guidelines](https://developer.apple.com/app-store/review/guidelines/);
- [Upcoming requirements](https://developer.apple.com/news/upcoming-requirements/);
- [App privacy details](https://developer.apple.com/app-store/app-privacy-details/);
- [Age ratings values and definitions](https://developer.apple.com/help/app-store-connect/reference/app-information/age-ratings-values-and-definitions/);
- [Screenshot specifications](https://developer.apple.com/help/app-store-connect/reference/app-information/screenshot-specifications/);
- [Overview of export compliance](https://developer.apple.com/help/app-store-connect/manage-app-information/overview-of-export-compliance/);
- the [required reason API](https://developer.apple.com/documentation/bundleresources/describing-use-of-required-reason-api) list.

App Store Connect was only read (with `asc`), never changed. Nothing has been submitted.

**Status words.** **pass**: nothing to do except say it in the reviewer notes. **fix**: a change
in the repository. **CEO**: a decision or an App Store Connect action that only the CEO can
take. **SVM** marks a fix that edits `SessionViewModel` (or `SessionViewModel+*.swift`). Those
fixes wait for the architecture phases that are running in parallel
([0009-ios-state-architecture.md](../design/0009-ios-state-architecture.md)).

**CEO decisions (2026-10-26).** Name `Sheepdog: Voice for AI Agents` (29 characters); subtitle
`Manage coding agents by voice` (29); no "Herdr" in the name or subtitle; EU trader status
declared by the CEO in App Store Connect; privacy label "Data Not Collected"; no Mac and no
Vision Pro availability; the CEO records a real-use video; the first App Store version is
`0.2.0` (the app has since passed that number: it shares one with the daemon,
[release.md](release.md#one-version-number-two-tags)). Rows below say "decided" where one of these settles them.

**Progress.** Done: privacy manifests (#416), purpose strings (#417), privacy policy and
reviewer notes (#421), privacy and licence links in the app (#422), the AI consent screen with
a withdraw switch (PR 5, #433), and the demo asking for the microphone on first use (PR 6, #434). Left:
screenshots, entering the metadata, and the CEO's own steps (section 3, submission checklist).
[ios/docs/app-review-notes.md](../../ios/docs/app-review-notes.md) now carries section 4 and the
decided name.

## 1. Top rejection risks, in order

| # | Risk | Guideline | Status |
|---|---|---|---|
| 1 | The earlier name "Sheepdog — voice for Herdr agents" had **33 characters**; the limit is 30. | 2.3.7 | decided: `Sheepdog: Voice for AI Agents` (29) |
| 2 | "Herdr" is another developer's product name (herdr, `github.com/herdrdev/herdr`). Putting it in the app name needs that developer's approval. Subtitles may not reference other apps. | 4.1(c), 5.2.1, 5.2.2, 2.3.7 | decided: not in the name or subtitle; the description may say it works with herdr |
| 3 | The app has **no consent for third-party AI**. The voice audio, the transcript text, agent screens and attached photos go from the phone to the user's daemon, and the daemon passes them on to Google, OpenAI, Anthropic or DeepSeek. The microphone purpose string says the voice goes "only to the sheepdog daemon", which leaves the AI out. | 5.1.2(i), 5.1.1(ii) | done (consent screen, Settings ▸ Privacy switch, #433); the purpose strings are done (#417) |
| 4 | A reviewer cannot use the real product: it needs a self-hosted daemon. The demo covers the flow. A video of real use would remove the doubt. | 2.1(a), 4.2.3(i) | CEO records it (keep `<VIDEO LINK>`) + pass |
| 5 | The app has **no privacy policy link**. The policy is also out of date: it says the connection is plain HTTP, and it does not mention photo attachments or AI consent. | 5.1.1(i) | done (#421, #422) |
| 6 | No target has a **privacy manifest** (`PrivacyInfo.xcprivacy`), although the code calls required-reason APIs: `UserDefaults` and `ProcessInfo.systemUptime`. | Upcoming requirements, May 1 2024 | done (#416) |
| 7 | The drafts reviewers will read contradict the binary. `app-review-notes.md` describes ATS wrongly, and `testflight-metadata.md` says "plain HTTP". | 2.3.1, 2.1 | done (#421) |
| 8 | `NSAllowsArbitraryLoads = true`, which reviewers ask about. | ATS justification | pass, with notes |
| 9 | The `audio` background mode, with "Keep listening with the screen locked" on by default. | 2.5.4 | pass, with notes |
| 10 | The phone shell runs commands on the user's computer. | 2.5.2, 4.2.7 | pass, with notes |
| 11 | EU **trader status** (DSA) has to be declared, because the app ships to the EU. | DSA, Feb 2025 | decided: the CEO declares trader status in App Store Connect |
| 12 | The app is available on Apple silicon Macs and Vision Pro by default, where nobody has tested it. | 2.1, 2.4 | decided: turn both off |
| 13 | The demo asks for the microphone and speech recognition as soon as it starts, before the user asks for anything that needs them. | 5.1.1(iv), HIG | done (PR 6, #434) |

## 2. Checklist

One row per requirement. The evidence column gives `file:line` on `main` at `7347491d`. The
fix column says what to change. "PR n" refers to the PR list in section 3.

### Performance (2.x)

| Guideline: requirement | Status | Evidence | Fix |
|---|---|---|---|
| 2.1(a): the app is complete, with no placeholder content and working URLs | pass | The first-run screen explains what the app needs and offers the demo ([ios-launch-review-2026-10-20.md](../archive/ios-launch-review-2026-10-20.md) P0 1). The demo's Settings show no empty daemon pages (P1 7). The URLs in `ios/Sources/SheepdogKit/SetupHelp.swift:10-15` resolve: the repository is public (`gh repo view`: PUBLIC). | None. Check every URL again on the submission day. |
| 2.1(a): if the app has a login, give a demo account, or a demo mode with Apple's prior approval | pass | There is no login or account. Pairing is a QR code from the user's own computer. The built-in demo needs no network (`ios/Sources/SheepdogKit/DemoDaemon.swift`, `DemoWorld.swift`). | Reviewer notes (section 4) walk through the demo. Because there is no account, the demo-account rule does not apply. |
| 2.1(a): the reviewer must be able to see the real features | CEO (video) | Real use needs a sheepdog daemon on a Mac or Linux computer that runs herdr. The film on the website is drawn, with an imagined example. | Decided: the CEO records it. A 1 to 2 minute screen recording on a real iPhone: scan the pairing code, start a voice session, approve a prompt, open an agent window and a shell. Link it in the reviewer notes (an unlisted video, or a GitHub release asset). Offering reviewers a reachable test daemon is possible but exposes a real computer. Not recommended. |
| 2.1(a): no crashes on device; built with the release SDK | pass | `ios.yml` runs the unit and UI tests on Xcode 27.1 (`.github/workflows/ios.yml:158`). Xcode Cloud archives with "Latest Release" ([xcode-cloud.md](xcode-cloud.md)). | Before submitting, install the exact TestFlight build on one iPhone and one iPad and walk the reviewer notes. |
| SDK minimum: built with Xcode 26 or later and the iOS 26 SDK (since 2026-04-28) | pass | Xcode 27.1 locally and in CI. The deployment target is iOS 26.0 (`ios/project.yml:4-6`). | None. |
| 2.3.1, 2.3.7: accurate metadata; name of 30 characters or fewer; no trademark stuffing; the subtitle does not reference other apps | decided | Name `Sheepdog: Voice for AI Agents` (29), subtitle `Manage coding agents by voice` (29). The App Store Connect record is still named "Sheepdog for herdr" (read with `asc apps list`). | The CEO renames the record (a mutation). Keep Claude, Codex, Gemini and herdr out of the keywords. |
| 2.3.3, 2.3.4: screenshots show the app in use | pass (plan) | `LaunchReviewScreenshotsUITests` already drives the demo without a daemon ([ios-launch-review-2026-10-20.md](../archive/ios-launch-review-2026-10-20.md)). | Section 8 gives the plan. The demo is labelled "Demo" on screen, which is honest. |
| 2.3.8: metadata is suitable for 4+ | pass | The icon and screens contain no mature content. | None. |
| 2.3.10: no references to other platforms in metadata | pass | The description mentions Mac and Linux only as the computer the daemon runs on. | Keep it that way; do not mention Android. |
| 2.4.1: iPhone apps should run on iPad | pass | `TARGETED_DEVICE_FAMILY: "1,2"` (`ios/project.yml:98`). There is an iPad layout ([app-screens.md](../../docs/app-screens.md#ipad)). | None. iPad screenshots are required (section 8). |
| iPad multitasking: all four orientations, several scenes, no `UIRequiresFullScreen` | pass | `ios/project.yml:136-144`. | None. Fix the open iPad flake `testOpenInNewWindow` (a separate task) before the review build. |
| 2.4 (Mac and visionOS): an iPad app is offered on Apple silicon Macs and Vision Pro unless you opt out | decided: off | Not tested there. Microphone, Live Activity and APNs behave differently on those devices. | The CEO, in App Store Connect ▸ Pricing and Availability, untick "Make this app available" for Mac and for Apple Vision Pro for 1.0. |
| 2.5.1: public APIs only | pass | No `NSClassFromString`, `dlopen` or private selectors in `ios/Sources` (grep). | None. |
| 2.5.2: no downloading or running code that changes the app | pass | The phone shell and agent windows send keystrokes to a terminal on the user's own computer and draw its output (`ios/Sources/SheepdogKit/PhoneShell.swift`, SwiftTerm). Nothing is executed on the phone, and the app's features do not change. This works like the SSH clients on the store (Termius is 4+). | Say so in the reviewer notes. |
| 2.5.4: background modes only for their purpose | pass; look again while `SilentPush.isOn` is false, as `remote-notification` is then declared and not used yet | `UIBackgroundModes: audio` (`ios/project.yml:156-157`). During a voice session the app records and plays live two-way audio, like a call. With "Keep listening with the screen locked" off, the audio stops in the background (`ios/Sources/Sheepdog/SessionViewModel.swift:454-463`, `ios/Sources/SheepdogKit/SettingsStore.swift:47-49`, default on). The microphone indicator shows while it records. | Explain it in the reviewer notes. Keep the default only if the CEO accepts it. Off by default would be safer but changes the product (CEO, low risk either way). |
| 2.5.6: web browsing uses WebKit | pass | No web view. Help links open in Safari (`ios/Sources/Sheepdog/Banners.swift:27`). | None. |
| 2.5.16 / ActivityKit: Live Activities and widgets show related, current content | pass | The Live Activity mirrors the voice session and the agents waiting. It ends with the session (`ios/Sources/Sheepdog/AwayControls.swift:133-140`), has a stale date (`:193`) and contains no ads. | None. |
| Live Activity push updates | done (#416) | `Activity.request(…, pushType: .token)` (`ios/Sources/Sheepdog/AwayControls.swift:109-113`), so the daemon updates it through the relay. The comment at `ios/project.yml:158-159` says "no push updates", which is wrong. No extra entitlement is needed: `aps-environment` covers it. | Fix the comment (PR 1). Mention it in the reviewer notes. |

### Design (4.x)

| Guideline: requirement | Status | Evidence | Fix |
|---|---|---|---|
| 4.1(c): no other developer's product name in the app name or icon without approval | decided | "Herdr" is out of the name and subtitle. The icon has no herdr mark. | Chosen: the description says what the app works with ("in the herdr terminal"), a factual compatibility statement that 2.3.7 allows outside the name, subtitle and keywords. Keywords stay free of herdr and every other trademark. No permission is needed for that use; asking herdr's maintainers is an optional courtesy (keep any reply, per 5.2.2). |
| 4.2: minimum functionality, more than a repackaged website | pass | A native SwiftUI app: two-way live voice, a Live Activity, a control widget, approval cards, a terminal renderer, iPad scenes, App Intents. | None. |
| 4.2.3(i): works without installing another app | pass, with notes | The daemon is a computer program, not an iOS app, but real use needs it. The demo works on its own. | The reviewer notes state the requirement first and point to the demo and the video (risk 4). |
| 4.2.7: remote desktop clients | pass, once Show screen (Mac) ships | The app is a remote-desktop client that connects only to the user's own paired computers. It shows their terminals and, with Show screen (Mac), their screen through the Mac's built-in Screen Sharing. The user pairs from that computer and enters that Mac's account once; nothing is mirrored from the phone, and the app connects to no other computer. Connections are LAN or Tailscale. The screen goes straight from the Mac to the phone, never to the daemon, the push relay or an AI service ([privacy.md](../../docs/privacy.md#the-iphone-app)). | Say it in the reviewer notes ([ios/docs/app-review-notes.md](../../ios/docs/app-review-notes.md)) when the feature ships: it is not in the build this audit covered. If a reviewer cites 4.2.7(a) ("local and LAN-based"), answer that Tailscale is the user's own private network to their own computer. |
| 4.5.4: notifications are not required; no sensitive data in pushes; no marketing | pass | Permission is asked only when the daemon reports push as enabled, never in the demo (`ios/Sources/Sheepdog/PushNotifications.swift:133`; [ios-launch-review-2026-10-20.md](../archive/ios-launch-review-2026-10-20.md) P0 4). The content is encrypted end to end, so the relay and APNs see ciphertext ([push.md](../reference/push.md)). The app has no marketing pushes. | None. |
| Time-sensitive notifications are only for things that need action now | pass | `com.apple.developer.usernotifications.time-sensitive` (`ios/project.yml:120`) is used for "an agent needs your approval". | Mention it in the notes. |
| 4.8: offer Sign in with Apple when third-party login is used | pass | The app has no login. | None. |

### Legal and privacy (5.x)

| Guideline: requirement | Status | Evidence | Fix |
|---|---|---|---|
| 5.1.1(i): a privacy policy link in App Store Connect **and inside the app** | done (#422) | `AboutView` (`ios/Sources/Sheepdog/SettingsScreens.swift:401-452`) and the first-run screen have no privacy link. `SetupHelp` has no privacy URL (`ios/Sources/SheepdogKit/SetupHelp.swift:10-15`). | PR 2: add `SetupHelp.privacyURL` and a "Privacy policy" link to About, the first-run screen and the consent screen. |
| 5.1.1(i): the policy says what is collected, how it is used, retention and deletion, how to withdraw consent, and that third parties give equal protection | done (#421) | [privacy.md](../../docs/privacy.md) has four problems. (1) Its iPhone section still says the connection is "plain HTTP … because the daemon has no TLS". (2) Its camera row leaves out the photo attachments. (3) Its notification row says permission is asked "after the first connection", but it is asked only when the daemon can send. (4) It does not say that the AI providers are the user's choice with the user's own keys, how to withdraw consent, or the third-party protection statement. It also names the app "Sheepdog for herdr". | PR 3: rewrite the app section of privacy.md with those facts, and add an "AI services" section that the consent screen links to. |
| 5.1.1(ii): consent for data use; an easy way to withdraw it; accurate purpose strings | done (PR 5 / #433, #417) | The microphone string (`ios/project.yml:245-249`) names the AI step (#417), and Settings ▸ Privacy ▸ "Send to AI services" provides consent and withdrawal (`AIConsentModel`, `PrivacyView`). | PR 4: purpose strings (done, #417). PR 5: consent with a withdraw switch in Settings (done, #433). |
| 5.1.1: the Mac password for Show screen | pass, once Show screen (Mac) ships | The Mac password (and account name) is optional to save (Remember on this device). It is stored as a Keychain item that is when-unlocked, this device only, never synced and opened with user presence (Face ID or passcode), one item per computer. It goes only to the user's own Mac to sign in, never to the developer, the relay or an AI service. `NSFaceIDUsageDescription` says what Face ID opens. Face ID gives the app no biometric data. | Say it in the reviewer notes with the feature. With no passcode the app does not save the password. |
| 5.1.1(iii): data minimisation; prefer out-of-process pickers | pass | Photos come through `PhotosPicker` and files through `fileImporter` (`ios/Sources/Sheepdog/AttachButton.swift:16,68`), so there is no photo-library permission. The camera is used only for the QR code and for a photo the user takes. | None. |
| 5.1.1(iv): respect permissions; ask in context | done (PR 6, #434) | The demo asks for speech recognition (`ios/Sources/Sheepdog/DemoVoice.swift:61`) and the microphone on the first tap of the microphone ([ios-launch-review-2026-10-20.md](../archive/ios-launch-review-2026-10-20.md) P2). The demo works when both are declined. | PR 6: ask on the first tap of the microphone in the demo (done, #434). |
| 5.1.1(v): offer account deletion if the app creates accounts | pass | The app creates no accounts. A paired computer is removed in Settings, and its keys are deleted from the keychain and the Secure Enclave ([0008-security.md](../design/0008-security.md#12-removing-a-computer)). | None. |
| 5.1.2(i): **clearly disclose sharing with third-party AI and get explicit permission first** | done (PR 5, #433) | Consent screen (`AIConsentModel`, `SessionViewModel+Consent.swift`, `ConsentUITests`) discloses sharing with the user's configured AI services before the first real voice session or typed line, with Agree, Learn more, and Settings ▸ Privacy withdrawal. Data path: phone → user's daemon → voice provider (Gemini Live or GPT-Live), and → orchestrator provider (Gemini, DeepSeek, Anthropic, an OpenAI-compatible endpoint, or local Ollama) ([privacy.md](../../docs/privacy.md#what-goes-to-which-provider)). | PR 5 (section 3, done, #433). |
| 5.1.2(i): App Tracking Transparency | pass | No tracking, no ads, no analytics SDK. | None. Set `NSPrivacyTracking` to false (PR 1). |
| 5.1.2(i): system features (push and others) are not required to use the app | pass | Every permission is optional, and the demo works with all of them declined ([ios-launch-review-2026-10-20.md](../archive/ios-launch-review-2026-10-20.md)). | None. |
| 5.2.1, 5.2.2: third-party trademarks and services | pass | herdr is named in the description and in the app as the thing the app works with, not in the name. The app uses SwiftTerm (MIT, `ios/project.yml:23-26`). | The SwiftTerm licence notice is in About (#422). |
| App Store Connect: content rights declaration | CEO | `contentRightsDeclaration: null` (read with `asc`). | Recommended answer: "No, it does not contain, show, or access third-party content". The app shows only the user's own terminals and computers (Show screen) and the answers of the user's own AI accounts. |

### Technical requirements

| Requirement | Status | Evidence | Fix |
|---|---|---|---|
| Privacy manifest with the reasons for required-reason APIs, in each bundle that calls them | done (#416) | No `*.xcprivacy` anywhere in `ios/`. Calls: `UserDefaults.standard` (app, Kit), `UserDefaults(suiteName:)` for the App Group (`ios/Sources/SheepdogPush/PushContentKeyStore.swift:123,132`, compiled into the app's Kit and into the Notification Service Extension), and `ProcessInfo.systemUptime` (`ios/Sources/Sheepdog/SessionViewModel.swift:343`, `ios/Sources/SheepdogKit/SessionCore.swift`). No file-timestamp, disk-space or keyboard APIs. TestFlight uploads go through today, but App Store submission can fail with ITMS-91053. | PR 1: `PrivacyInfo.xcprivacy` in Sheepdog, SheepdogKit, SheepdogWidgets and SheepdogNotificationService. `NSPrivacyTracking` false, no tracking domains, no collected data types. API types: UserDefaults with `CA92.1` (and `1C8F.1` where the App Group suite is used), and SystemBootTime with `35F9.1` (app and Kit). |
| Third-party SDKs: listed SDKs need their own manifest and signature | pass | The only package in the app is SwiftTerm 1.99.0. It is not on Apple's list and has no manifest. Its iOS sources call no required-reason API: the `UserDefaults` uses are in `Sources/SwiftTerm/Mac/` only (checked on the v1.99.0 tag). swift-png and swift-argument-parser are build-tool dependencies and are not shipped. | None. Check again when the SwiftTerm pin changes. |
| ATS: an exception needs a reason | pass, with notes | `NSAllowsArbitraryLoads: true` (`ios/project.yml:182-193`). The code still refuses plain HTTP to anything but loopback and the demo host: `DaemonEndpoint.allowsConnection` (`ios/Sources/SheepdogKit/DaemonClient.swift:78`), checked before every request and socket (`:109-127`, `VoiceSocket.swift:132`, `TermSocket.swift:177`). TLS to the daemon is pinned to the certificate from the pairing code (`PinnedTrust.swift`; [0008-security.md](../design/0008-security.md#34-the-app-checks-the-pin)). ATS cannot express "a self-signed certificate on a LAN or Tailscale IP address, checked by pin": exception domains cannot name IP addresses, and ATS runs a system trust check even after the delegate accepts the pin. | The reviewer notes explain it (section 4). If Apple asks for the ATS justification, answer: "connects only to the user's own self-hosted server at a private IP address, over TLS pinned to that server's self-signed certificate". |
| Export compliance (`ITSAppUsesNonExemptEncryption`) | exempt (our reading, from 0.2.17) | `false` in the app and in the Notification Service Extension (`ios/project.yml`). Every cipher and hash the app uses is Apple's: URLSession TLS; CryptoKit (AES-GCM for push content, SHA-1, SHA-256, SHA-512 and MD5); CommonCrypto (AES for the screen session's records, input events and SRTP media, HMAC-SHA1, PBKDF2, DES); Security (Secure Enclave P-256 signatures in `DeviceKey.swift`). libsrtp runs on CommonCrypto, with its own AES and SHA-1 left out ([Vendor/Marionette/README.md](../../ios/Vendor/Marionette/README.md)). The app's own code does only the big-integer maths of SRP and Diffie-Hellman in the Mac login, for authentication and key agreement. No proprietary algorithm. 0.2.16 declared `true` and was rejected (section 6.1). | None for each upload. Decide on the yearly self-classification report (section 6.1). |
| Entitlements match capabilities on the App ID | pass | Push, time-sensitive notifications and App Groups are enabled on the App ID. TestFlight 0.1.20 was archived with them ([xcode-cloud.md](xcode-cloud.md)). | None. |
| App Store Connect: age rating answered (new questions since 2026-01-31) | CEO | `asc age-rating view` shows only override fields, so the new questions are unanswered. | Fill it in with section 6.3. |
| App Store Connect: review contact, copyright, category, availability | CEO | Not filled. | Section 7. |
| EU Digital Services Act: trader status | decided: trader | Required for distribution in the EU. A trader's address, phone number and email are shown on the product page. | The CEO declares trader status with their real name in App Store Connect ▸ Business. The name, address and phone are entered there only and never written in this repository. |
| Accessibility Nutrition Labels | optional | VoiceOver labels, Dynamic Type and dark mode are covered ([ios-launch-review-2026-10-20.md](../archive/ios-launch-review-2026-10-20.md)). | Optional for 1.0. If filled: VoiceOver, Larger Text, Dark Interface, Sufficient Contrast, Reduced Motion. Claim only what was tested. |

## 3. What is left

Fix PRs, in order of rejection risk. Status as of 2026-10-26.

| PR | Title | Status | Risk it removes |
|---|---|---|---|
| 1 | `fix(ios): privacy manifests for the app and its extensions` | done (#416) | 6 |
| 2 | `feat(ios): privacy policy and licences in About and Welcome` | done (#422) | 5 |
| 3 | `docs: privacy policy and reviewer notes for the App Store` | done (#421) | 5, 7 |
| 4 | `fix(ios): purpose strings name the AI step` | done (#417) | 3 (part) |
| 5 | `feat(ios): ask before voice and screens go to AI services` | done (#433) | 3 |
| 6 | `fix(ios): demo asks for the microphone on first use` | done (#434) | 13 |
| 7 | Screenshots (section 8) | script merged (`ios/scripts/appstore-shots.sh`); capture & upload left (CEO) | 2.3.3 |
| 8 | Enter the metadata (section 7) in App Store Connect | left (CEO) | 2.3.1 |

PR 5 is a one-time consent screen before the first real pairing or voice session, never in
the demo. It names the services the connected daemon uses (the voice provider and the
orchestrator provider, read from the daemon's model settings, with a generic list when they
are unknown) and has **Agree** and **Learn more** (privacy.md "AI services"). Settings ▸
Privacy ▸ "AI services" shows the choice and has a **withdraw switch**: withdrawing stops the
voice and disconnects until the user agrees again. The choice is stored per device and asked
again if the policy version changes. UI tests cover agree, decline and withdraw. It touches
`SessionViewModel` (starting the voice and connecting check consent), so it follows the
architecture phases.

PR 6 moves the speech and microphone requests from the start of the demo to the first tap of
the microphone (`DemoVoice.swift`) and removes the demo UI tests' alert dismissals.

The reviewer notes keep one blank, `<VIDEO LINK>`, until the CEO has recorded the video, and the
"Settings > Privacy" wording is final once PR 5 lands. The contact name, phone and email go in
App Store Connect, not in this repository.

### Submission checklist (CEO, in App Store Connect)

Nothing here has been done. Each step is a change in App Store Connect that only the CEO makes.

1. Run `ios/scripts/appstore-shots.sh` to capture the three screenshot sets (PR 5 #433 AI consent, PR 6 #434 demo microphone, and the screenshot script are done;
   the version is `MARKETING_VERSION` in `ios/project.yml`).
2. Business: declare EU trader status with your real name, address, phone and email, and
   verify them. They are shown on the product page and are never put in the repository.
3. Apps, the app record: rename it to `Sheepdog: Voice for AI Agents`; subtitle `Manage coding
   agents by voice`; category Developer Tools, secondary Productivity.
4. Pricing and Availability: Free; every country or region except mainland China; turn off
   "Make this app available" for Mac and for Apple Vision Pro.
5. Record a 1 to 2 minute video of real use on an iPhone (scan the pairing code, start a voice
   session, approve a prompt, open an agent window and a shell). Upload it as an unlisted
   video or a GitHub release asset, and put its link in the reviewer notes in place of
   `<VIDEO LINK>`.
6. Install the exact TestFlight build (current `0.2.x`, `0.2.12` on `main`) on one iPhone and one iPad and walk the
   reviewer notes once.
7. App Privacy: choose "Data Not Collected" (section 5). Privacy Policy URL from section 7.
8. Age rating: answer the questions with section 6.3 (expected 4+).
9. Export compliance: nothing to answer, since the Info.plist declares no non-exempt encryption (section 6.1). Content rights: "No" (section 6.2).
10. Version `0.2.x` page: paste the promotional text, description, keywords, support URL and
    marketing URL from section 7; upload the screenshots from section 8; copyright
    `2026 <your seller name>`.
11. App Review Information: your contact name, phone and email; no sign-in needed; paste the
    notes from section 4 (limit 4,000 characters) with the video link filled in.
12. Select the `0.2.x` build, then submit for review. Submission needs your OK.

## 4. Reviewer notes (draft for App Review Information ▸ Notes)

The canonical reviewer notes draft (limit 4,000 characters, ~3,500 characters) now lives in
[ios/docs/app-review-notes.md](../../ios/docs/app-review-notes.md). Fill `<VIDEO LINK>` before pasting.

## 5. App Privacy (nutrition label) draft

**Recommended answer: "Data Not Collected".** In Apple's definition, "collect" means sending
data off the device so that the developer or its third-party partners can access it for longer
than it takes to serve the request in real time. That is not the case here:

- **The daemon** is software the user runs on their own computer. The developer cannot reach
  it.
- **The AI providers** are called by that daemon with the user's own API keys, under the user's
  own accounts. No AI SDK is in the app, and the app talks to no provider directly. Apple
  counts as third-party partners the vendors "whose code you've added to your app", and no
  provider fits that.
- **The push relay** (operated by the developer on Cloudflare) sees the device push token, the
  daemon's IP address, the time, the size and the kind of each notification. It never sees the
  content, which is end-to-end encrypted. It keeps no database, and Workers observability is
  off (`relay/wrangler.toml`: `[observability] enabled = false`). The IP address is used only
  as a rate-limit key (`relay/src/index.ts:73`). Data that is sent with a request and not
  retained does not have to be declared.
- **The gateway for AI personal assistants** (dev/design/0019; the Sheepdog project runs the
  shared one on Cloudflare) is used only after the user connects one on their computer. The
  user's computer talks to it; the app never does. It passes questions, plans and answers
  through without storing them, but keeps the computer's name (on a Mac often the person's
  first name), which assistant connected and when, and the sign-in records, until disconnected
  or 90 days unused; Cloudflare can restore deleted records for 30 more days.
- **Show screen (Mac)** sends the Mac's screen and the touches and keys you type straight between the phone and that Mac. The developer never receives them. The Mac account's name and password stay in the phone's Keychain.
- **No analytics, no crash reporting SDK, no ads, no tracking.**

**CEO decision (2026-10-26): "Data Not Collected".** The conservative alternative would
declare Audio Data, Other User Content and Photos or Videos, each as *Not linked to the user*,
*Not used for tracking*, purpose *App Functionality*. It is not chosen. Keep it ready in case
the reviewer asks, because the consent screen tells users that their voice goes to Google or
OpenAI.

**Before the shared gateway opens (owner, in App Store Connect; nothing is changed yet).**
The answer above still rests on the app itself sending nothing to the gateway. The project does
keep the records listed above. If the label should cover the whole service and not only the
app, "Data Not Collected" no longer holds: declare Name (the computer's name), Device ID (the
computer's id) and Other Data (the sign-in records), purpose *App Functionality*, *Linked to the
user*, *Not used for tracking*; and match `PrivacyInfo.xcprivacy` to it. Also check that the
Privacy Policy URL says who runs the gateway, and paste the current
[reviewer notes](../../ios/docs/app-review-notes.md).

## 6. Questionnaires

### 6.1 Export compliance

- **What is declared.** From 0.2.17 the app's Info.plist has `ITSAppUsesNonExemptEncryption = false`
  again, like the Notification Service Extension's. 0.2.16 declared `true` (decision 2026-12-14),
  because libsrtp then compiled its own AES and HMAC-SHA1 for the media stream. Apple rejected that
  upload (ITMS-90592): it declared non-exempt encryption without an approved compliance code. libsrtp
  now runs on CommonCrypto (`ios/Vendor/Marionette/README.md`, "Changes from Marionette").
- **Why `false` is accurate, in our reading.** This is not legal advice. Apple says to set the key to
  `NO` if the app, with every library it links, "only uses forms of encryption that are exempt from
  export compliance documentation requirements". It adds that "the use of encryption that's built
  into the operating system … is exempt from export documentation upload requirements" ([Complying
  with encryption export regulations](https://developer.apple.com/documentation/security/complying-with-encryption-export-regulations)).
  Every cipher, hash and MAC in the app comes from iOS:
  - **The daemon:** URLSession TLS (pinned with CryptoKit SHA-256); CryptoKit AES-GCM for push
    content; Security for the Secure Enclave P-256 sign-in key and the keychain.
  - **The Mac's Screen Sharing (vendored Marionette):** CommonCrypto AES-128 (credential block, rekey,
    records, input events), AES-256 in counter mode and HMAC-SHA1 (SRTP media, through libsrtp),
    PBKDF2-HMAC-SHA512 and DES; CryptoKit SHA-512, SHA-256, SHA-1 and MD5.
  - **The app's own code** does the big-integer maths of SRP-6a and Diffie-Hellman in the Mac login
    (`ModularPower.swift` on BigInt). It serves authentication (SRP proves both ends) and key
    agreement. iOS has no public API for either. It uses no proprietary or unpublished algorithm.
  - **Checked in a local archive of 0.2.17 (2026-12-14):** `nm` on every binary and dSYM finds no
    cipher or hash of the app's own, only CommonCrypto, CryptoKit and Security imports. Neither the
    AES S-box nor SHA-1's constants are in any binary; 0.2.16's app executable had both.
- **Where the reading could be wrong.**
  - The SRP and Diffie-Hellman maths is ours, and the key it agrees protects content: it unwraps the
    record keys, and the SRTP keys travel inside the records. We read Apple's question ("standard
    encryption algorithms instead of, or in addition to, the operating system's") as being about
    ciphers, hashes and MACs. If key agreement counts, the answer is `true` and the app needs
    approved documentation before the key may say so.
  - The protocol code around the primitives is also ours: SRTP's key derivation and counter layout in
    libsrtp, and the record framing in ARDCrypto.
- **If App Store Connect asks anyway** (an app-level encryption declaration, or a build without the
  key), answer:
  - the app uses encryption;
  - it does not qualify for the Category 5 Part 2 exemptions, because screen content is encrypted,
    not only authenticated;
  - it uses no proprietary or non-standard algorithm;
  - it uses no standard algorithm instead of, or in addition to, the operating system's.
- **Obligations.** Apple notes that an app using exempt encryption "might alternatively be required to
  submit a year-end self-classification report" to the U.S. government. That report, and a French
  declaration if App Store Connect asks for one before release in France, are the CEO's decision.

### 6.2 Content rights

"Does your app contain, show, or access third-party content?": **No** (see the 5.2 row).

### 6.3 Age rating (expected result 4+)

These are the questions App Store Connect asks today (the fields of `asc age-rating edit`). All
of them are answered with the lowest value.

| Section | Question | Answer |
|---|---|---|
| In-app controls | Parental controls | No |
| | Age assurance | No |
| Capabilities | Unrestricted web access | No. The app has no browser or web view. The shell is a terminal on the user's own computer, as in SSH clients rated 4+. Show screen (Mac) is a remote-desktop view of the user's own Mac, as in other remote-desktop clients, not a browser. |
| | User-generated content (shared with other users) | No. Nothing a user makes is shown to other users. |
| | Social media; social media restricted to 13 and over | No; No |
| | Messaging and chat (between users) | No. The voice and the agents are the user's own tools, not other people. |
| | Advertising | No |
| Mature themes | Profanity or crude humour; Horror or fear; Alcohol, tobacco or drugs | None |
| Medical or wellness | Medical or treatment information; Health or wellness topics | None; No |
| Sexuality or nudity | Mature or suggestive themes; Sexual content or nudity; Graphic sexual content | None |
| Violence | Cartoon or fantasy; Realistic; Prolonged graphic; Guns or other weapons | None |
| Chance | Gambling; Simulated gambling; Contests; Loot boxes | No; None; None; No |
| Kids | Made for Kids / kids age band | Not set |
| Overrides | Age rating override | None |

## 7. Metadata

| Field | Draft | Notes |
|---|---|---|
| Name (≤ 30) | `Sheepdog: Voice for AI Agents` (29), decided by the CEO | Replaces `Sheepdog — voice for Herdr agents` (33, too long, and it used another product's name). "Sheepdog" alone is too generic to be unique: "Iron Sheepdog" and "SheepDogAG" are on the store. The home-screen label stays `Sheepdog`. |
| Subtitle (≤ 30) | `Manage coding agents by voice` (29), decided by the CEO | The tagline "Manage your Herdr agent swarm by voice." has 39 characters, and subtitles may not reference other apps. |
| Keywords (≤ 100, comma-separated) | `voice,coding,agent,terminal,developer,ai,assistant,approval,cli,remote,shell,supervise,hands-free` (97) | No trademarks (Claude, Codex, Gemini, herdr). Words already in the name and subtitle are not repeated. |
| Promotional text (≤ 170) | `Hear what your coding agents did, answer their approval prompts by tap or by voice, and look at any agent's terminal from your iPhone or iPad. Free and open source.` (164) | Can change without review. |
| Description (≤ 4,000) | See below. | |
| Support URL | `https://github.com/kccarlos/herdr-sheepdog/blob/main/docs/iphone-app.md#troubleshooting` | iphone-app.md has no Support section yet; the Troubleshooting section is the support page. |
| Marketing URL | `https://github.com/kccarlos/herdr-sheepdog` | Optional. |
| Privacy policy URL | `https://sheepdog.top/privacy/` | The website's copy of [privacy.md](../../docs/privacy.md). |
| Category | Primary **Developer Tools**, secondary **Productivity** | |
| Price | Free, no in-app purchases | |
| Availability | Every country or region except mainland China | China mainland would also need an ICP filing. EU trader status is declared (risk 11). |
| Mac and Vision Pro | Off (decided) | Risk 12. |
| Copyright | `2026 <seller name>` (CEO) | |
| Version | `0.2.x` (decided first App Store version `0.2.0`) | `MARKETING_VERSION` in `ios/project.yml`, one number with the daemon and the Mac app. |
| Review contact | CEO fills in App Store Connect | Not in the repository. |

Description draft (about 1,500 characters):

> Sheepdog lets you manage the coding agents running on your computer by voice: Claude Code,
> Codex and others, in the herdr terminal.
>
> Talk to Sheepdog to hear what your agents did. Answer their approval prompts by tap or by
> voice. Open any agent's terminal, or a shell on your computer, when you are away from your
> desk. A Live Activity keeps the voice session on the Lock Screen and in the Dynamic Island,
> and notifications tell you when an agent needs you.
>
> Sheepdog works with sheepdog, a free open-source program you run on your own Mac or Linux
> computer. Install it from the herdr plugin marketplace, run "sheepdog setup", and scan the
> pairing code it shows. The app connects only to your computer, over your Wi-Fi or Tailscale,
> with an encrypted connection checked against that code.
>
> Your computer uses the AI services you choose, with your own API keys: Google Gemini or OpenAI
> for the voice, and Gemini, DeepSeek, Anthropic, an OpenAI-compatible service or a local model
> for answers. The app asks before anything goes to them. There is no account, no tracking and
> no ads. Notifications are encrypted end to end.
>
> No computer at hand? Tap "Try the demo": scripted agents run on your iPhone, one asks for
> your approval, and the voice reads the news aloud. No network needed.
>
> On iPad: a sidebar of agents, several windows, and drag and drop.
>
> Source code and setup: github.com/kccarlos/herdr-sheepdog

The provider names in the description are statements of what the app works with, which
2.3.7 allows. They stay out of the name, the subtitle and the keywords.

## 8. Screenshot plan

**Sizes.** iPad screenshots are required, because the app runs on iPad. For iPhone, Apple
requires the large Face ID set unless the large Dynamic Island set is provided, and the
screenshot page also asks for at least one medium Dynamic Island screenshot. Providing both
Dynamic Island sets covers every rule:

| Set | Simulator (already exists; do not create one) | Pixels (iPhone portrait; iPad landscape) |
|---|---|---|
| iPhone, Dynamic Island, large | iPhone Air (or any iPhone 17 Pro Max) | 1260 × 2736 (Air) / 1320 × 2868 (Pro Max) |
| iPhone, Dynamic Island, medium | iPhone 17 | 1206 × 2622 |
| iPad 13" | iPad Pro 13-inch (M5), landscape | 2752 × 2064 |

Up to 10 per set. PNG or JPEG, with no alpha channel. Smaller devices are scaled from these.
`LaunchReviewScreenshotsUITests` takes its shots on iPhone 17 Pro, so add the three
destinations above.

**Screens (5 per set, from the demo, light mode, in this order):**

1. **Approval card** (codex-payments): "Yes, proceed". Caption: "Approve by tap or by voice."
2. **All agents:** four agents with their states (iPad: the sidebar). Caption: "Every agent
   at a glance."
3. **Agent window:** the scripted terminal and the key bar. Caption: "Open any agent's
   terminal."
4. **Card sheet:** "Your agents", with the agents in different states. Caption: "Ask for a
   card, see it at once."
5. **Conversation:** updates, an approval and the voice's answers. Caption: "Hear what your
   agents did."

There is no Live Activity shot: the debug gallery is a stand-in, not a real Lock Screen.
`ios/scripts/appstore-shots.sh` takes all three sets: status bar 9:41 at full battery, not
charging, and the demo's clock started at 9:38 (`-sheepdogDemoClock 09:38`, debug builds
only) so the in-app times agree.

Optional sixth: dark mode of shot 1.

Rules: show the "Demo" label, as it is on screen. Show no real names, addresses or tokens.
Captions, if any, go in a plain band above the screenshot in brand colours
([brand.md](../reference/brand.md)). Show no prices and no other apps' icons. An app preview video is
optional; skip it for 1.0.
