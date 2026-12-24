# iPhone app guidelines

Windgate on iPhone is a native SwiftUI app in `ios/`. The SSH layer, the vault and the terminal
engine are the same Go code as on the desktop, reached through a small C interface. It needs iOS 27
and Xcode 27.

> The app hasn't been built or run on an iPhone yet. The Go core and the Swift code that talks to it
> run together on Linux, and the interface was only type-checked. Expect to fix details on the first
> build.

## Layout of the code

| Folder | What goes there |
|---|---|
| `internal/bridge` | The app without its interface, in Go: state, vault, prompts, sessions and terminal frames. It has tests and runs on any system. |
| `cmd/windgate-ios` | The four C functions that expose the bridge. |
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
- Passwords, passphrases and private keys go into the bridge and never come back out.

## Navigation

- The tab bar, toolbars, sheets and menus are the system's, so they get Liquid Glass on their own.
  Never draw a background behind them.
- Glass is only for controls that float over content: the key bar, the connection messages and the
  lock screen. Lists and forms stay plain.
- Open sessions show above the tab bar, and next to it when it shrinks on scroll.
- The terminal hides the tab bar and stays inside the safe area.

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

After changing `ios/project.yml`, run `xcodegen generate` inside `ios/`. New Swift files are picked up
without it.

## Before a change is done

1. `go vet ./...` and `go test ./...` pass.
2. The app builds without warnings and runs on the simulator.
3. The screen is checked in light and dark mode, with large text, with VoiceOver and with the
   keyboard open.
