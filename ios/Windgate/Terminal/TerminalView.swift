import UIKit

@MainActor
final class TerminalView: UIScrollView, UIKeyInput {
    private static let blink: TimeInterval = 0.53

    var autocapitalizationType = UITextAutocapitalizationType.none
    var autocorrectionType = UITextAutocorrectionType.no
    var spellCheckingType = UITextSpellCheckingType.no
    var smartQuotesType = UITextSmartQuotesType.no
    var smartDashesType = UITextSmartDashesType.no
    var smartInsertDeleteType = UITextSmartInsertDeleteType.no
    var inlinePredictionType = UITextInlinePredictionType.no
    var keyboardType = UIKeyboardType.default
    var keyboardAppearance = UIKeyboardAppearance.default
    var returnKeyType = UIReturnKeyType.default

    private let controller: TerminalController
    private let canvas = TerminalCanvas(frame: .zero)
    private var cache: GlyphCache?
    private var fontSize: CGFloat = 0
    private var grid = (columns: 0, rows: 0)
    private var following = true
    private var laidOut = CGSize.zero
    private var pending = false
    private var blinks = false
    private var timer: Timer?
    private var anchor: ClosedRange<GridPoint>?
    private var wheelDistance: CGFloat = 0

    private lazy var menu = UIEditMenuInteraction(delegate: self)
    private lazy var wheel = UIPanGestureRecognizer(target: self, action: #selector(handleWheel))

    init(controller: TerminalController) {
        self.controller = controller
        super.init(frame: .zero)
        controller.view = self
        delegate = self
        alwaysBounceVertical = true
        contentInsetAdjustmentBehavior = .never
        keyboardDismissMode = .none
        addSubview(canvas)
        addInteraction(menu)
        addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(handleTap)))
        addGestureRecognizer(UILongPressGestureRecognizer(target: self, action: #selector(handlePress)))
        addGestureRecognizer(wheel)
        wheel.isEnabled = false
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) is not used")
    }

    override var canBecomeFirstResponder: Bool { true }

    var hasText: Bool { true }

    var visibleText: String { canvas.frameData?.text ?? "" }

    func configure(fontSize: CGFloat, cursor: CursorShape, blinks: Bool, dark: Bool) {
        canvas.cursorShape = cursor
        self.blinks = blinks
        restartBlink()

        if keyboardAppearance != (dark ? .dark : .light) {
            keyboardAppearance = dark ? .dark : .light
            reloadInputViews()
        }

        if self.fontSize != fontSize {
            self.fontSize = fontSize
            cache = nil
            setNeedsLayout()
        }

        refresh()
    }

    func refresh() {
        guard !pending else { return }
        pending = true

        DispatchQueue.main.async { [weak self] in
            self?.pending = false
            self?.update()
        }
    }

    func scrollToEnd() {
        following = true
        canvas.selection = nil
        refresh()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        canvas.frame = bounds
        measure()

        guard laidOut != bounds.size else { return }

        laidOut = bounds.size
        refresh()
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()

        guard window != nil else {
            timer?.invalidate()
            return
        }

        restartBlink()

        if controller.wantsKeyboard {
            controller.showKeyboard()
        }
    }

    override func becomeFirstResponder() -> Bool {
        let accepted = super.becomeFirstResponder()
        focusChanged()
        return accepted
    }

    override func resignFirstResponder() -> Bool {
        let accepted = super.resignFirstResponder()
        focusChanged()
        return accepted
    }

    func insertText(_ text: String) {
        controller.type(text)
        restartBlink()
    }

    func deleteBackward() {
        controller.press("backspace")
        restartBlink()
    }

    override func pressesBegan(_ presses: Set<UIPress>, with event: UIPressesEvent?) {
        let unhandled = presses.filter { press in
            guard let key = press.key else { return true }
            return !handle(key)
        }

        if !unhandled.isEmpty {
            super.pressesBegan(unhandled, with: event)
        }
    }

    override func canPerformAction(_ action: Selector, withSender sender: Any?) -> Bool {
        switch action {
        case #selector(copy(_:)): canvas.selection != nil
        case #selector(paste(_:)): UIPasteboard.general.hasStrings
        default: false
        }
    }

    override func copy(_ sender: Any?) {
        guard let selection = canvas.selection else { return }
        UIPasteboard.general.string = controller.text(from: selection.lowerBound, to: selection.upperBound)
        clearSelection()
    }

    override func paste(_ sender: Any?) {
        controller.paste()
    }

    private func measure() {
        guard fontSize > 0, bounds.width > 0, bounds.height > 0 else { return }

        let cache = self.cache ?? GlyphCache(size: fontSize, scale: max(traitCollection.displayScale, 1))
        self.cache = cache
        canvas.cache = cache

        let columns = max(Int((bounds.width - 2 * TerminalCanvas.padding.x) / cache.cell.width), 1)
        let rows = max(Int((bounds.height - 2 * TerminalCanvas.padding.y) / cache.cell.height), 1)

        guard grid != (columns, rows) else { return }

        grid = (columns, rows)
        controller.resize(columns: columns, rows: rows)
        refresh()
    }

    private func update() {
        guard let cache, let latest = Core.frame(session: controller.id, offset: 0) else { return }

        let size = CGSize(width: bounds.width, height: bounds.height + CGFloat(latest.scrollback) * cache.cell.height)

        if contentSize != size {
            contentSize = size
        }

        isScrollEnabled = !latest.handlesScrolling
        wheel.isEnabled = latest.handlesScrolling

        let end = contentSize.height - bounds.height

        if following, contentOffset.y != end {
            contentOffset.y = end
        }

        let distance = max(end - contentOffset.y, 0)
        let offset = following ? 0 : min(Int((distance / cache.cell.height).rounded()), latest.scrollback)
        let shown = offset == 0 ? latest : Core.frame(session: controller.id, offset: offset)

        backgroundColor = UIColor(packed: latest.background)
        canvas.frameData = shown
        canvas.frame = bounds
        canvas.setNeedsDisplay()
    }

    private func focusChanged() {
        canvas.hasFocus = isFirstResponder
        controller.keyboardShown = isFirstResponder
        restartBlink()
    }

    private func restartBlink() {
        timer?.invalidate()
        canvas.cursorHidden = false
        canvas.setNeedsDisplay()

        guard blinks, isFirstResponder, window != nil else { return }

        timer = Timer.scheduledTimer(withTimeInterval: Self.blink, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.canvas.cursorHidden.toggle()
                self?.canvas.setNeedsDisplay()
            }
        }
    }

    private func handle(_ key: UIKey) -> Bool {
        guard !key.modifierFlags.contains(.command) else { return false }

        var modifiers: KeyModifiers = []

        if key.modifierFlags.contains(.shift) { modifiers.insert(.shift) }
        if key.modifierFlags.contains(.control) { modifiers.insert(.control) }

        if let name = Self.keys[key.keyCode] {
            if key.modifierFlags.contains(.alternate) { modifiers.insert(.alt) }
            controller.press(name, modifiers)
            return true
        }

        guard modifiers.contains(.control), !key.charactersIgnoringModifiers.isEmpty else { return false }

        controller.type(key.charactersIgnoringModifiers, modifiers)
        return true
    }

    private func clearSelection() {
        canvas.selection = nil
        canvas.setNeedsDisplay()
    }

    private func point(at location: CGPoint) -> GridPoint? {
        guard let cache, let frame = canvas.frameData else { return nil }

        let column = Int((location.x - bounds.minX - TerminalCanvas.padding.x) / cache.cell.width)
        let row = Int((location.y - bounds.minY - TerminalCanvas.padding.y) / cache.cell.height)
        return GridPoint(line: frame.topLine + min(max(row, 0), frame.rows - 1), column: min(max(column, 0), frame.columns - 1))
    }

    @objc private func handleTap() {
        guard canvas.selection == nil else {
            clearSelection()
            return
        }

        _ = becomeFirstResponder()
    }

    @objc private func handlePress(_ gesture: UILongPressGestureRecognizer) {
        guard let point = point(at: gesture.location(in: self)), let frame = canvas.frameData else { return }

        switch gesture.state {
        case .began:
            let word = frame.word(row: point.line - frame.topLine, column: point.column)
            let range = GridPoint(line: point.line, column: word.lowerBound)...GridPoint(line: point.line, column: word.upperBound)
            anchor = range
            canvas.selection = range
            UISelectionFeedbackGenerator().selectionChanged()
        case .changed:
            guard let anchor else { return }
            canvas.selection = min(anchor.lowerBound, point)...max(anchor.upperBound, point)
        case .ended:
            anchor = nil
            menu.presentEditMenu(with: UIEditMenuConfiguration(identifier: nil, sourcePoint: gesture.location(in: self)))
        default:
            anchor = nil
        }

        canvas.setNeedsDisplay()
    }

    @objc private func handleWheel(_ gesture: UIPanGestureRecognizer) {
        guard let cache, let frame = canvas.frameData, let point = point(at: gesture.location(in: self)) else { return }

        if gesture.state == .began {
            wheelDistance = 0
        }

        wheelDistance -= gesture.translation(in: self).y
        gesture.setTranslation(.zero, in: self)

        let lines = Int(wheelDistance / cache.cell.height)

        guard lines != 0 else { return }

        wheelDistance -= CGFloat(lines) * cache.cell.height
        controller.scroll(lines: lines, column: point.column, row: point.line - frame.topLine)
    }

    private static let keys: [UIKeyboardHIDUsage: String] = [
        .keyboardUpArrow: "up", .keyboardDownArrow: "down", .keyboardLeftArrow: "left", .keyboardRightArrow: "right",
        .keyboardEscape: "escape", .keyboardTab: "tab", .keyboardDeleteOrBackspace: "backspace", .keyboardDeleteForward: "delete",
        .keyboardHome: "home", .keyboardEnd: "end", .keyboardPageUp: "pageUp", .keyboardPageDown: "pageDown", .keyboardInsert: "insert",
        .keyboardF1: "f1", .keyboardF2: "f2", .keyboardF3: "f3", .keyboardF4: "f4", .keyboardF5: "f5", .keyboardF6: "f6",
        .keyboardF7: "f7", .keyboardF8: "f8", .keyboardF9: "f9", .keyboardF10: "f10", .keyboardF11: "f11", .keyboardF12: "f12",
    ]
}

extension TerminalView: UIScrollViewDelegate {
    func scrollViewDidScroll(_ scrollView: UIScrollView) {
        guard isTracking || isDecelerating else { return }

        let end = contentSize.height - bounds.height
        following = contentOffset.y >= end - 1
        refresh()
    }
}

extension TerminalView: @MainActor UIEditMenuInteractionDelegate {
    func editMenuInteraction(_ interaction: UIEditMenuInteraction, menuFor configuration: UIEditMenuConfiguration, suggestedActions: [UIMenuElement]) -> UIMenu? {
        UIMenu(children: [
            UIAction(title: "Copy") { [weak self] _ in self?.copy(nil) },
            UIAction(title: "Paste") { [weak self] _ in self?.controller.paste() },
        ])
    }
}
