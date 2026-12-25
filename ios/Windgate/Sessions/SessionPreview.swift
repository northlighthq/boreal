import SwiftUI
import UIKit

struct SessionPreview: UIViewRepresentable {
    let id: String

    @Environment(AppStore.self) private var store

    func makeUIView(context: Context) -> PreviewView {
        PreviewView(id: id, store: store)
    }

    func updateUIView(_ view: PreviewView, context: Context) {
        view.refresh()
    }
}

final class PreviewView: UIView {
    private static let fontSize: CGFloat = 9
    private static let interval: TimeInterval = 0.15
    private static var shared: GlyphCache?

    private let id: String
    private let store: AppStore
    private let canvas = TerminalCanvas(frame: .zero)
    private var pending = false

    init(id: String, store: AppStore) {
        self.id = id
        self.store = store
        super.init(frame: .zero)
        isUserInteractionEnabled = false
        clipsToBounds = true
        canvas.drawsBackground = false
        canvas.hasFocus = true
        canvas.isAccessibilityElement = false
        addSubview(canvas)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) is not used")
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        canvas.frame = bounds
        update()
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()

        guard window != nil else {
            store.listen(to: id, in: .card, nil)
            return
        }

        store.listen(to: id, in: .card) { [weak self] in self?.refresh() }
        refresh()
    }

    func refresh() {
        guard !pending else { return }
        pending = true

        DispatchQueue.main.asyncAfter(deadline: .now() + Self.interval) { [weak self] in
            self?.pending = false
            self?.update()
        }
    }

    private func update() {
        guard window != nil, bounds.height > 0, let latest = Core.preview(session: id) else { return }

        let cache = Self.shared ?? GlyphCache(size: Self.fontSize, scale: max(traitCollection.displayScale, 1))
        Self.shared = cache

        let visible = max(Int((bounds.height - TerminalCanvas.padding.y) / cache.cell.height), 1)

        canvas.cache = cache
        canvas.frameData = latest
        canvas.firstRow = latest.handlesScrolling ? 0 : max(latest.lastUsedRow + 1 - visible, 0)
        canvas.setNeedsDisplay()
    }
}
