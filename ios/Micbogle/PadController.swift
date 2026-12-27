import UIKit

/// The phone as a gamepad for mGBA on the PC. Connected for as long as it is on the screen.
final class PadController: UIViewController {
    private let address: String
    private let onClose: () -> Void
    private let pad = PadView()
    private let status = UILabel()
    private var connection: PadConnection?
    private var attempt = 0 // so that an old connection has no say
    private var observers: [NSObjectProtocol] = []

    init(address: String, onClose: @escaping () -> Void) {
        self.address = address
        self.onClose = onClose
        super.init(nibName: nil, bundle: nil)
        modalPresentationStyle = .fullScreen
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    override var supportedInterfaceOrientations: UIInterfaceOrientationMask { .landscape }
    override var prefersStatusBarHidden: Bool { true }
    // A thumb sliding off the buttons should not leave the app.
    override var preferredScreenEdgesDeferringSystemGestures: UIRectEdge { .all }

    override func viewDidLoad() {
        super.viewDidLoad()
        overrideUserInterfaceStyle = .dark
        view.backgroundColor = UIColor(red: 0.06, green: 0.09, blue: 0.08, alpha: 1)

        pad.accessibilityIdentifier = "pad"
        pad.onButtons = { [weak self] in self?.connection?.set($0) }

        let close = UIButton(type: .system, primaryAction: UIAction(title: "Disconnect") { [weak self] _ in
            self?.dismiss(animated: true)
        })
        close.tintColor = PadView.heldColor // the accent colour is too dark here
        close.accessibilityIdentifier = "padClose"
        status.accessibilityIdentifier = "padStatus"
        status.font = .preferredFont(forTextStyle: .callout)
        status.textAlignment = .center
        status.numberOfLines = 0

        let top = UIStackView(arrangedSubviews: [close, status])
        top.axis = .vertical
        for (child, constraints) in [
            (pad, [
                pad.leadingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.leadingAnchor),
                pad.trailingAnchor.constraint(equalTo: view.safeAreaLayoutGuide.trailingAnchor),
                pad.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
                pad.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor),
            ]),
            (top, [
                top.centerXAnchor.constraint(equalTo: view.safeAreaLayoutGuide.centerXAnchor),
                top.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: 8),
                top.widthAnchor.constraint(equalToConstant: 240),
                close.heightAnchor.constraint(equalToConstant: 44),
            ]),
        ] as [(UIView, [NSLayoutConstraint])] {
            child.translatesAutoresizingMaskIntoConstraints = false
            view.addSubview(child)
            NSLayoutConstraint.activate(constraints)
        }
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        UIApplication.shared.isIdleTimerDisabled = true // keeps the screen on
        connect()
        // With the microphone on, the app would keep running in the background.
        observers = [
            NotificationCenter.default.addObserver(
                forName: UIApplication.didEnterBackgroundNotification, object: nil, queue: .main
            ) { [weak self] _ in self?.disconnect() },
            NotificationCenter.default.addObserver(
                forName: UIApplication.willEnterForegroundNotification, object: nil, queue: .main
            ) { [weak self] _ in self?.connect() },
        ]
    }

    override func viewDidDisappear(_ animated: Bool) {
        super.viewDidDisappear(animated)
        UIApplication.shared.isIdleTimerDisabled = false
        observers.forEach(NotificationCenter.default.removeObserver)
        observers = []
        disconnect()
        onClose()
    }

    private func connect() {
        if connection != nil { return }
        status.text = Message.connecting
        attempt += 1
        let mine = attempt
        connection = PadConnection(address: address, phoneName: UIDevice.current.name) { [weak self] problem in
            guard let self, self.attempt == mine else { return }
            self.status.text = problem
        }
        connection?.start()
    }

    private func disconnect() {
        connection?.cancel()
        connection = nil
        pad.releaseAll()
    }
}
