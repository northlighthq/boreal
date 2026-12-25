# iPhone app guidelines

Windgate on iPhone is a native SwiftUI app in `ios/`. The SSH layer, the vault and the terminal
engine are the same Go code as on the desktop, reached through a small C interface. It needs iOS 27
and Xcode 27.

> The app connects to a server in the simulator. It hasn't been tested on an iPhone yet.

## Layout of the code

| Folder | What goes there |
|---|---|
| `internal/bridge` | The app without its interface, in Go: state, vault, prompts, sessions and terminal frames. It has tests and runs on any system. |
| `cmd/windgate-ios` | The five C functions that expose the bridge. |
| `ios/Core` | The header and module map of those functions. |
| `ios/Windgate/Core` | The Swift side of the bridge. It only uses Foundation. |
| `ios/Windgate/App` | The store, the tabs, the prompts and the window that covers the app. |
| `ios/Windgate/Terminal` | The terminal view (UIKit and Core Text) and its key bar. |
| `ios/Windgate/Hosts`, `Sessions`, `Keys`, `Settings`, `Lock` | One folder per feature. |
| `ios/project.yml` | The project, for XcodeGen. `Windgate.xcodeproj` is generated from it. |

## How the two halves talk

- `WindgateCall` takes a method name and JSON, and returns `{"result": …}` or `{"error": "…"}`. The
  methods are listed in `internal/bridge/bridge.go`.
- `WindgateStart` registers a callback for events: something changed, a session has output, or the
  core needs an answer such as whether to trust a server key.
- `WindgateFrame` returns the screen of a session as bytes, with the colors already resolved.
  `WindgatePreview` does the same for the cards, always in dark colors.
- Passwords, passphrases and private keys go into the bridge and never come back out.

## Navigation

- The tab bar, toolbars, sheets and menus are the system's, so they get Liquid Glass on their own.
  Never draw a background behind them.
- Glass is only for controls that float over content: the key bar, the connection messages and the
  lock screen. Lists and forms stay plain.
- Open sessions are cards at the top of Hosts, with their live screen. With two or more, the terminal
  has a switcher in its toolbar.
- The terminal hides the tab bar and stays inside the safe area.

## Look

- Black and white, like the logo. Green, orange and red only show the state of a session.
- Buttons that lead a screen use `mainAction()`, so their label stays readable in both appearances.
- Hosts and keys are plain lists, without boxes. Folders are a filter above the hosts.
- Session cards are dark in both appearances.
- A failed connection is explained once, in the card over the terminal.

## Differences with Android

- iOS suspends apps soon after they leave the screen. Windgate asks for the extra time iOS gives, and
  reconnects the sessions that dropped when it comes back. Use tmux to keep work running.
- The master password can be read with Face ID or Touch ID. It is stored in the keychain and is lost
  if the enrolled faces or fingers change.
- The app is covered in the app switcher and while it is locked.

## Building

```sh
brew install go
open ios/Windgate.xcodeproj
```

Choose your team under Signing & Capabilities and run. The "Build the Go core" phase compiles the
core for the device or the Apple silicon simulator.

Without a Mac, `codemagic.yaml` has three workflows: "iPhone app" makes an unsigned `.ipa`, "iPhone
screenshots" runs `ios/tour.sh` in the simulator, and "iPhone live" keeps the simulator open for 15 minutes to use it over VNC
(tick "Enable SSH/VNC access" when starting the build).

After changing `ios/project.yml`, run `xcodegen generate` inside `ios/`. New Swift files are picked up
without it.

## Before a change is done

1. `go vet ./...` and `go test ./...` pass.
2. The app builds without warnings and runs on the simulator.
3. The screen is checked in light and dark mode, with large text, with VoiceOver and with the
   keyboard open.
