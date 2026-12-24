import XCTest

@MainActor
final class ScreenshotTests: XCTestCase {
    private let app = XCUIApplication()

    override func setUp() async throws {
        continueAfterFailure = true
        executionTimeAllowance = 600
    }

    func testTour() throws {
        XCUIDevice.shared.appearance = .light
        app.launch()

        XCTAssertTrue(tab("Hosts").waitForExistence(timeout: 30))
        capture("01-hosts-empty")

        addHost(name: "Production", folder: "Work")
        addHost(name: "Raspberry Pi", folder: "Home")
        capture("03-hosts")

        connect(to: "Production")
        browseSessions()
        addKey()
        browseSettings()
        search()
    }

    private func addHost(name: String, folder: String) {
        app.navigationBars["Hosts"].buttons["Add Host"].firstMatch.tap()
        fill(app.textFields["server.example.com"], "127.0.0.1")
        fill(app.textFields["Optional"], name)
        fill(app.textFields["root"], "demo")
        fill(app.secureTextFields.firstMatch, "demo")

        if folder == "Work" { capture("02-new-host") }

        app.swipeUp()
        fill(app.textFields["None"], folder)
        confirm("New Host")
        dismissPasswordOffer()
        XCTAssertTrue(app.staticTexts[name].waitForExistence(timeout: 10), app.debugDescription)
    }

    private func connect(to name: String) {
        app.staticTexts[name].firstMatch.tap()

        let trust = app.alerts.buttons["Trust and Connect"]
        XCTAssertTrue(trust.waitForExistence(timeout: 20))
        capture("04-trust")
        trust.tap()

        let escape = app.buttons["esc"].firstMatch
        XCTAssertTrue(escape.waitForExistence(timeout: 30), app.debugDescription)
        sleep(3)
        capture("05-terminal")

        for key in ["l", "s"] { app.keys[key].firstMatch.tap() }
        app.buttons["Return"].firstMatch.tap()
        sleep(1)
        capture("06-terminal-typed")

        app.buttons["Hide the Keyboard"].firstMatch.tap()
        sleep(1)
        capture("07-terminal-full")
    }

    private func browseSessions() {
        app.navigationBars.buttons.firstMatch.tap()
        sleep(1)
        capture("08-sessions")
        tab("Hosts").tap()
        sleep(1)
        capture("09-open-session-above-tabs")
    }

    private func addKey() {
        tab("Keys").tap()
        app.buttons["Generate a Key"].firstMatch.tap()
        fill(app.textFields["iPhone key"], "iPhone")
        confirm("New Key")
        sleep(2)
        capture("10-keys")
    }

    private func browseSettings() {
        tab("Settings").tap()
        sleep(1)
        capture("11-settings")
        app.staticTexts["Theme"].firstMatch.tap()
        sleep(1)
        capture("12-themes")
        app.navigationBars.buttons.firstMatch.tap()
    }

    private func search() {
        tab("Search").tap()
        sleep(1)
        capture("13-search")
    }

    private func tab(_ name: String) -> XCUIElement {
        app.tabBars.buttons[name].firstMatch
    }

    private func fill(_ field: XCUIElement, _ text: String) {
        let target = field.firstMatch
        XCTAssertTrue(target.waitForExistence(timeout: 10), app.debugDescription)
        target.tap()
        target.typeText(text)
    }

    private func confirm(_ title: String) {
        let buttons = app.navigationBars[title].buttons
        buttons.element(boundBy: buttons.count - 1).tap()
    }

    private func dismissPasswordOffer() {
        let later = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Not Now"]
        guard later.waitForExistence(timeout: 2) else { return }
        later.tap()
    }

    private func capture(_ name: String) {
        for (suffix, appearance) in [("light", XCUIDevice.Appearance.light), ("dark", .dark)] {
            XCUIDevice.shared.appearance = appearance
            sleep(1)

            let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
            shot.name = "\(name)-\(suffix)"
            shot.lifetime = .keepAlways
            add(shot)
        }

        XCUIDevice.shared.appearance = .light
    }
}
