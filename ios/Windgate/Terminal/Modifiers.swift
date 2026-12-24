struct KeyModifiers: OptionSet, Sendable {
    let rawValue: Int

    static let alt = KeyModifiers(rawValue: 1)
    static let control = KeyModifiers(rawValue: 2)
    static let shift = KeyModifiers(rawValue: 4)
}

struct BarKey: Identifiable {
    enum Action {
        case key(String)
        case text(String)
        case latch(KeyModifiers)
    }

    let name: String
    var symbol: String?
    let action: Action

    var id: String { name }

    static let all: [BarKey] = [
        BarKey(name: "Esc", action: .key("escape")),
        BarKey(name: "Tab", action: .key("tab")),
        BarKey(name: "Ctrl", action: .latch(.control)),
        BarKey(name: "Alt", action: .latch(.alt)),
        BarKey(name: "Left", symbol: "arrow.left", action: .key("left")),
        BarKey(name: "Up", symbol: "arrow.up", action: .key("up")),
        BarKey(name: "Down", symbol: "arrow.down", action: .key("down")),
        BarKey(name: "Right", symbol: "arrow.right", action: .key("right")),
        BarKey(name: "|", action: .text("|")),
        BarKey(name: "/", action: .text("/")),
        BarKey(name: "-", action: .text("-")),
        BarKey(name: "~", action: .text("~")),
        BarKey(name: "Home", action: .key("home")),
        BarKey(name: "End", action: .key("end")),
        BarKey(name: "PgUp", action: .key("pageUp")),
        BarKey(name: "PgDn", action: .key("pageDown")),
        BarKey(name: "Ins", action: .key("insert")),
        BarKey(name: "Del", action: .key("delete")),
    ] + (1...12).map { BarKey(name: "F\($0)", action: .key("f\($0)")) }
}
