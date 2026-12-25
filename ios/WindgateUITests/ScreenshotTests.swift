import XCTest

@MainActor
final class ScreenshotTests: XCTestCase {
    private let app = XCUIApplication()

    override func setUp() async throws {
        continueAfterFailure = true
        executionTimeAllowance = 600
    }

    func testTour() throws {
        app.launch()

        XCTAssertTrue(tab("Hosts").waitForExistence(timeout: 30))
        capture("01-hosts-empty")

        addHost(name: "Production", folder: "Work")
        addHost(name: "Raspberry Pi", folder: "Home")
        capture("03-hosts")

        connect(to: "Production")

        app.terminate()
        app.launch()
        addKey()
        browseSettings()
        search()
    }

    private func addHost(name: String, folder: String) {
        press(app.buttons["Add Host"])
        fill(app.textFields["server.example.com"], "127.0.0.1")
        fill(app.textFields["Optional"], name)
        fill(app.textFields["22"], "2222")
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
        press(app.staticTexts[name])

        let trust = app.alerts.buttons["Trust and Connect"]

        guard trust.waitForExistence(timeout: 20) else {
            XCTFail(app.debugDescription)
            return
        }

        capture("04-trust")
        trust.tap()

        let escape = app.buttons["esc"].firstMatch

        guard escape.waitForExistence(timeout: 30) else {
            XCTFail(app.debugDescription)
            return
        }

        sleep(3)
        capture("05-terminal")

        for key in ["l", "s"] { press(app.keys[key]) }
        press(app.keyboards.buttons.matching(NSPredicate(format: "label ==[c] 'return'")).firstMatch)
        sleep(1)
        capture("06-terminal-typed")

        press(app.buttons["Hide the Keyboard"])
        sleep(1)
        capture("07-terminal-full")
        browseSessions()
    }

    private func browseSessions() {
        press(app.navigationBars.buttons.firstMatch)
        sleep(1)
        capture("08-open-session")

        press(app.staticTexts["Raspberry Pi"])
        XCTAssertTrue(app.buttons["esc"].firstMatch.waitForExistence(timeout: 30))
        sleep(2)
        capture("09-two-sessions")

        press(app.buttons["Production, Connected"])
        sleep(2)
        XCTAssertTrue(app.keyboards.firstMatch.exists)
        capture("15-changed-session")

        press(app.navigationBars.buttons.firstMatch)
        sleep(1)
        capture("16-session-cards")
        press(app.buttons["Work"])
        sleep(1)
        capture("17-folder")
    }

    private func addKey() {
        press(tab("Keys"))
        press(app.buttons["Generate a Key"])
        fill(app.textFields["iPhone key"], "iPhone")
        confirm("New Key")
        sleep(2)
        capture("10-keys")
    }

    private func browseSettings() {
        press(tab("Settings"))
        sleep(1)
        capture("11-settings")
        press(app.staticTexts["Theme"])
        sleep(1)
        capture("12-themes")
        press(app.navigationBars.buttons.firstMatch)
    }

    private func search() {
        press(tab("Search"))
        sleep(1)
        capture("13-search")
        fill(app.searchFields["Name, address or folder"], "rasp")
        XCTAssertTrue(app.staticTexts["Raspberry Pi"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["Production"].exists)
        capture("14-search-typed")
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

    private func press(_ element: XCUIElement) {
        guard element.firstMatch.waitForExistence(timeout: 10) else {
            XCTFail("Not on screen: \(element)")
            return
        }

        element.firstMatch.tap()
    }

    private func capture(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = "\(name)-\(ProcessInfo.processInfo.environment["APPEARANCE"] ?? "light")"
        shot.lifetime = .keepAlways
        add(shot)
    }
}
