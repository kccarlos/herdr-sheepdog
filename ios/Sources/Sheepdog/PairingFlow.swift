import AVFoundation
import SheepdogKit
import SwiftUI
import UIKit

/// Where the pairing flow is (dev/design/0008-security.md "Pairing"): the
/// camera primer and scanner, the work, and how it ended.
enum PairingStage: Equatable {
    /// Before the system camera prompt.
    case primer
    /// The camera is off for Sheepdog in the Settings app.
    case denied
    /// This device has no camera (an iPad without one, the Simulator).
    case noCamera
    case scanning
    /// A code from outside the app (the voice page's hand-off): asks first.
    case confirm(PairingCode)
    /// Talking to the computer.
    case working(String)
    case paired(String)
    /// The code is used or expired, or the app must scan again.
    case problem(PairingProblem)
    /// Something else: nothing answered, not a pairing code.
    case failed(title: String, detail: String)

    /// Where scanning starts, from the camera's permission.
    static var start: PairingStage {
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .notDetermined: return .primer
        case .authorized: return AVCaptureDevice.default(for: .video) == nil ? .noCamera : .scanning
        default: return .denied
        }
    }

    var id: String {
        switch self {
        case .primer: return "primer"
        case .denied: return "denied"
        case .noCamera: return "noCamera"
        case .scanning: return "scanning"
        case .confirm: return "confirm"
        case .working: return "working"
        case .paired: return "paired"
        case let .problem(p): return p == .codeUsed ? "expired" : "scanAgain"
        case .failed: return "failed"
        }
    }
}

/// Finishes the `.paired` stage at most once whether the user taps "Done"
/// or swipes the sheet down: resolves any local rename and fires `onPaired`.
struct PairingCompletion {
    var pairedID: String?
    var typedName: String?
    private(set) var didFinish = false

    mutating func begin(daemonID: String) {
        pairedID = daemonID
        typedName = nil
        didFinish = false
    }

    mutating func finish(stage: PairingStage) -> (shouldNotifyPaired: Bool, rename: (id: String, name: String)?) {
        guard !didFinish, case let .paired(name) = stage else { return (false, nil) }
        didFinish = true
        guard let suggestion = ComputerNaming.suggestion(for: name), let pairedID else {
            return (true, nil)
        }
        let chosen = (typedName ?? suggestion).trimmingCharacters(in: .whitespacesAndNewlines)
        let rename = (!chosen.isEmpty && chosen != name) ? (pairedID, chosen) : nil
        return (true, rename)
    }
}

/// The pairing flow as one sheet: primer, scanner, "Pairing…", and the end
/// ("Paired with X", "This code has expired", "Please scan again").
struct PairingFlowView: View {
    @EnvironmentObject private var model: SessionViewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State var stage: PairingStage
    /// Runs after "Done" or swipe-dismissal on the paired screen.
    var onPaired: () -> Void = {}
    @State private var completion: PairingCompletion
    @State private var pairingTask: Task<Void, Never>?

    init(stage: PairingStage, onPaired: @escaping () -> Void = {}, pairedID: String? = nil, typedName: String? = nil) {
        _stage = State(initialValue: stage)
        self.onPaired = onPaired
        _completion = State(initialValue: PairingCompletion(pairedID: pairedID, typedName: typedName))
    }

    var body: some View {
        NavigationStack {
            Group {
                switch stage {
                case .scanning: scanner
                case .working: working
                default: message
                }
            }
            .animation(Theme.ease(reduceMotion: reduceMotion), value: stage.id)
            .toolbar {
                // The message screens carry their own "Not now".
                if stage == .scanning || stage == .noCamera {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Cancel") { dismiss() }
                            .tint(stage == .scanning ? .white : Theme.primaryText)
                            .accessibilityIdentifier("pairing.cancel")
                    }
                }
            }
            .toolbarBackground(.hidden, for: .navigationBar)
        }
        .interactiveDismissDisabled(isWorking)
        #if DEBUG
        .onAppear {
            // A sheet presented again on every re-render appears again: the
            // UI test counts it (it is back at once without animations).
            RenderProbe.hit("pairing.appear")
            if DebugLaunch.renderChurnOnPairing { model.startRenderChurn() }
        }
        #endif
        .onDisappear {
            if isWorking {
                pairingTask?.cancel()
                pairingTask = nil
            }
            finishPaired()
        }
        .accessibilityIdentifier("pairing.\(stage.id)")
    }

    private var isWorking: Bool { if case .working = stage { return true } else { return false } }

    // MARK: - Scanner

    private var scanner: some View {
        ZStack {
            QRScannerView { use($0) }
                .ignoresSafeArea()
                .accessibilityLabel("Camera viewfinder")
            RoundedRectangle(cornerRadius: 28, style: .continuous)
                .strokeBorder(.white.opacity(0.9), lineWidth: 3)
                .frame(width: 240, height: 240)
                .accessibilityHidden(true)
            VStack {
                Spacer()
                VStack(spacing: 4) {
                    Text("Scan the code on your computer")
                        .font(.headline)
                    Text("Open the setup page, or run `sheepdog pair`.")
                        .font(.subheadline)
                        .foregroundStyle(.white.opacity(0.8))
                }
                .multilineTextAlignment(.center)
                .foregroundStyle(.white)
                .padding(.horizontal, 20)
                .padding(.vertical, 14)
                .glassEffect(.regular.tint(.black.opacity(0.35)), in: .rect(cornerRadius: Theme.Radius.large))
                .padding(.horizontal, 24)
                .padding(.bottom, 28)
            }
        }
        .background(Color.black.ignoresSafeArea())
    }

    private var working: some View {
        VStack(spacing: 18) {
            ProgressView()
                .controlSize(.large)
            if case let .working(name) = stage {
                Text(name.isEmpty ? "Pairing…" : "Pairing with \(name)…")
                    .font(.headline)
                    .foregroundStyle(Theme.ink)
            }
            Text("Checking the computer's key and enrolling this phone.")
                .font(.subheadline)
                .foregroundStyle(Theme.muted)
                .multilineTextAlignment(.center)
        }
        .padding(28)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.surface.ignoresSafeArea())
        .accessibilityElement(children: .combine)
    }

    // MARK: - Message screens

    private struct Copy {
        var art: Art
        var title: String
        var message: String
        var primary: String
        var secondary: String?
        var warning = false
    }

    private enum Art {
        case mascot(String)
        case symbol(String)
    }

    private var copy: Copy {
        switch stage {
        case .primer:
            return Copy(art: .symbol("qrcode.viewfinder"), title: "Pair with your computer",
                        message: "Sheepdog uses the camera only to read the pairing code on your computer's screen. Nothing is recorded.",
                        primary: "Continue", secondary: "Not now")
        case .denied:
            return Copy(art: .symbol("camera"), title: "Camera access is off",
                        message: "Turn on the camera for Sheepdog in the Settings app to scan the pairing code.",
                        primary: "Open Settings", secondary: "Not now")
        case .noCamera:
            return Copy(art: .symbol("camera"), title: "No camera here",
                        message: "This device has no camera to read the pairing code. Pair from a phone, or try the demo.",
                        primary: "Close", secondary: nil)
        case let .confirm(code):
            let name = code.name.isEmpty ? code.addresses[0] : code.name
            return Copy(art: .mascot("MascotListening"), title: "Pair with \(name)?",
                        message: "This phone gets its own key for this computer, and every other paired device is told. Only pair with a computer you own.",
                        primary: "Pair", secondary: "Cancel")
        case let .paired(name):
            return Copy(art: .mascot("MascotCelebrating"), title: "Paired with \(name)",
                        message: "The connection is encrypted and checked against your computer's key. "
                            + (model.noVoice ? "Answer your agents' questions by tapping them." : "Tap the capsule to talk."),
                        primary: "Done", secondary: nil)
        case let .problem(problem):
            return Copy(art: problem == .pinMismatch ? .symbol("exclamationmark.shield") : .mascot("MascotAlert"),
                        title: problem.title, message: problem.message,
                        primary: "Scan again", secondary: "Not now", warning: problem == .pinMismatch)
        case let .failed(title, detail):
            return Copy(art: .mascot("MascotAlert"), title: title, message: detail, primary: "Scan again", secondary: "Not now")
        case .scanning, .working:
            return Copy(art: .symbol("qrcode"), title: "", message: "", primary: "", secondary: nil)
        }
    }

    private var message: some View {
        let copy = copy
        return GeometryReader { geo in
          ScrollView {
            VStack(spacing: 14) {
                Group {
                    switch copy.art {
                    case let .mascot(name):
                        MascotCard(name: name, width: 150)
                            .frame(maxHeight: 170)
                    case let .symbol(name):
                        Image(systemName: name)
                            .font(.system(size: 52, weight: .regular))
                            .foregroundStyle(copy.warning ? Theme.danger : Theme.primaryText)
                            .frame(width: 112, height: 112)
                            .background(Circle().fill(copy.warning ? Theme.danger.opacity(0.12) : Theme.accentSoft))
                    }
                }
                .accessibilityHidden(true)
                .padding(.top, 24)
                // Above the title: a long name cannot push it off the screen.
                if case let .confirm(code) = stage, code.addresses.contains(where: PairingCode.mayBeOnInternet) {
                    Label("This link has an address that may be on the internet.", systemImage: "globe")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Theme.blockedText)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityIdentifier("pairing.internet")
                }
                Text(copy.title)
                    .font(.title.weight(.bold))
                    .fontDesign(.rounded)
                    .foregroundStyle(Theme.ink)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
                    .accessibilityIdentifier("pairing.title")
                Text(LocalizedStringKey(copy.message))
                    .font(.body)
                    .foregroundStyle(Theme.muted)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
                if case let .confirm(code) = stage { addressList(code.addresses) }
                if case let .paired(name) = stage, let suggestion = ComputerNaming.suggestion(for: name) {
                    nameSuggestion(for: name, suggestion: suggestion)
                }
                if dynamicTypeSize.isAccessibilitySize {
                    actionButtons(copy)
                        .padding(.top, 12)
                }
            }
            .padding(.horizontal, 28)
            .padding(.bottom, 24)
            .frame(maxWidth: 520)
            .frame(maxWidth: .infinity, minHeight: dynamicTypeSize.isAccessibilitySize ? nil : geo.size.height * 0.8)
          }
          .scrollBounceBehavior(.basedOnSize)
        }
        .safeAreaInset(edge: .bottom) {
            if !dynamicTypeSize.isAccessibilitySize {
                actionButtons(copy)
                    .padding(.horizontal, 28)
                    .padding(.top, 8)
                    .padding(.bottom, 12)
                    .frame(maxWidth: 520)
                    .background(Theme.surface)
            }
        }
        .background(Theme.surface.ignoresSafeArea())
    }

    /// Every address in the link, those on the internet first, so a long
    /// list cannot hide one below the fold.
    private func addressList(_ addresses: [String]) -> some View {
        VStack(spacing: 10) {
            Text(addresses.count == 1 ? "Address in this link" : "Addresses in this link")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(Theme.ink)
                .accessibilityAddTraits(.isHeader)
            ForEach(addresses.filter(PairingCode.mayBeOnInternet) + addresses.filter { !PairingCode.mayBeOnInternet($0) }, id: \.self) { address in
                VStack(spacing: 2) {
                    Text(verbatim: address)
                        .font(.callout.monospaced())
                        .foregroundStyle(Theme.ink)
                    if PairingCode.mayBeOnInternet(address) {
                        Label("May be on the internet", systemImage: "globe")
                            .font(.footnote.weight(.semibold))
                            .foregroundStyle(Theme.blockedText)
                    }
                }
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("pairing.address")
            }
        }
        .multilineTextAlignment(.center)
        .fixedSize(horizontal: false, vertical: true)
        .padding(.top, 6)
    }

    private func actionButtons(_ copy: Copy) -> some View {
        VStack(spacing: 4) {
            Button { primary() } label: {
                Text(copy.primary)
                    .font(.body.weight(.semibold))
                    .foregroundStyle(Theme.onAccent)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)
                    .frame(maxWidth: .infinity, minHeight: 50)
                    .background(Capsule().fill(Color.accentColor))
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("pairing.primary")
            if let secondary = copy.secondary {
                Button { dismiss() } label: {
                    Text(secondary)
                        .font(.body.weight(.medium))
                        .foregroundStyle(Theme.muted)
                        .multilineTextAlignment(.center)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 8)
                        .frame(maxWidth: .infinity, minHeight: 44)
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("pairing.secondary")
            }
        }
    }

    /// A computer named like a machine ID ("M944QD4VY") gets a plain
    /// suggestion, prefilled and editable. Clearing it keeps the name.
    private func nameSuggestion(for name: String, suggestion: String) -> some View {
        VStack(spacing: 8) {
            Text("This computer calls itself “\(name)”. Name it something you will recognise, or clear this to keep that.")
                .font(.footnote)
                .foregroundStyle(Theme.muted)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            TextField("Name", text: Binding(get: { completion.typedName ?? suggestion }, set: { completion.typedName = $0 }))
                .font(.body)
                .multilineTextAlignment(.center)
                .textInputAutocapitalization(.words)
                .submitLabel(.done)
                .padding(.horizontal, 14)
                .frame(minHeight: 44)
                .background(Capsule().fill(Theme.card))
                .overlay(Capsule().strokeBorder(Theme.line, lineWidth: 1))
                .accessibilityIdentifier("pairing.name")
        }
        .padding(.top, 6)
    }

    /// Saves the suggested/typed name and notifies `onPaired` at most once.
    private func finishPaired() {
        let outcome = completion.finish(stage: stage)
        if let rename = outcome.rename {
            model.renameComputer(rename.id, to: rename.name)
        }
        if outcome.shouldNotifyPaired {
            onPaired()
        }
    }

    // MARK: - Actions

    private func primary() {
        switch stage {
        case .primer:
            Task {
                _ = await AVCaptureDevice.requestAccess(for: .video)
                stage = PairingStage.start == .primer ? .denied : PairingStage.start
            }
        case .denied:
            if let url = URL(string: UIApplication.openSettingsURLString) { openURL(url) }
        case .noCamera:
            dismiss()
        case let .confirm(code):
            // Asked again: the computer may have been paired since the link came.
            stage = model.linkStage(code)
            if case .confirm = stage { run(code) }
        case .paired:
            finishPaired()
            dismiss()
        case .problem, .failed:
            stage = PairingStage.start
        case .scanning, .working:
            break
        }
    }

    private func use(_ text: String) {
        guard let code = PairingCode(text) else {
            stage = .failed(title: "That is not a pairing code", detail: "Open the setup page on your computer, or run `sheepdog pair`, and scan the code it shows.")
            return
        }
        run(code)
    }

    private func run(_ code: PairingCode) {
        pairingTask?.cancel()
        stage = .working(code.name)
        pairingTask = Task {
            let outcome = await model.pair(code)
            guard !Task.isCancelled else { return }
            switch outcome {
            case let .paired(computer):
                Haptics.connected()
                completion.begin(daemonID: computer.daemonID)
                stage = .paired(computer.name.isEmpty ? computer.addresses[0] : computer.name)
            case let .problem(problem):
                stage = .problem(problem)
            case let .failed(title, detail):
                stage = .failed(title: title, detail: detail)
            }
        }
    }
}

/// The capture session behind the scanner: the back camera with a QR
/// metadata output, stopped once a code is read.
struct QRScannerView: UIViewControllerRepresentable {
    let onCode: (String) -> Void

    func makeUIViewController(context: Context) -> ScannerController {
        let controller = ScannerController()
        controller.onCode = onCode
        return controller
    }

    func updateUIViewController(_ controller: ScannerController, context: Context) {}

    final class ScannerController: UIViewController, AVCaptureMetadataOutputObjectsDelegate {
        var onCode: ((String) -> Void)?
        private let session = AVCaptureSession()
        private var preview: AVCaptureVideoPreviewLayer?
        private var delivered = false

        override func viewDidLoad() {
            super.viewDidLoad()
            view.backgroundColor = .black
            guard let device = AVCaptureDevice.default(for: .video),
                  let input = try? AVCaptureDeviceInput(device: device),
                  session.canAddInput(input)
            else { return }
            session.addInput(input)
            let output = AVCaptureMetadataOutput()
            guard session.canAddOutput(output) else { return }
            session.addOutput(output)
            output.setMetadataObjectsDelegate(self, queue: .main)
            output.metadataObjectTypes = [.qr]
            let layer = AVCaptureVideoPreviewLayer(session: session)
            layer.videoGravity = .resizeAspectFill
            view.layer.addSublayer(layer)
            preview = layer
        }

        override func viewDidLayoutSubviews() {
            super.viewDidLayoutSubviews()
            preview?.frame = view.bounds
        }

        override func viewWillAppear(_ animated: Bool) {
            super.viewWillAppear(animated)
            let session = session
            DispatchQueue.global(qos: .userInitiated).async { session.startRunning() }
        }

        override func viewWillDisappear(_ animated: Bool) {
            super.viewWillDisappear(animated)
            let session = session
            DispatchQueue.global(qos: .userInitiated).async { session.stopRunning() }
        }

        func metadataOutput(_ output: AVCaptureMetadataOutput, didOutput objects: [AVMetadataObject], from connection: AVCaptureConnection) {
            guard !delivered,
                  let code = objects.compactMap({ ($0 as? AVMetadataMachineReadableCodeObject)?.stringValue }).first
            else { return }
            delivered = true
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            let session = session
            DispatchQueue.global(qos: .userInitiated).async { session.stopRunning() }
            onCode?(code)
        }
    }
}
