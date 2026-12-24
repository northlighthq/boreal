<div align="center">
  <img src=".github/windgate.svg" alt="" width="72" />
  <h1>Windgate</h1>
  <p><b>A native SSH client and terminal for Windows, macOS and Linux.</b></p>
  <p>Hosts, keys, tunnels, file transfers and snippets in one fast window, drawn on the GPU, with everything you save kept in an encrypted vault that only you can open.</p>
  <p>
    <a href="https://github.com/windgatesh/windgate/releases"><img src="https://img.shields.io/github/v/release/windgatesh/windgate?include_prereleases&amp;label=Release&amp;labelColor=161616&amp;color=303030" alt="Release" /></a>
    <a href="https://github.com/windgatesh/windgate/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/windgatesh/windgate/ci.yml?branch=main&amp;label=CI&amp;logo=githubactions&amp;labelColor=161616&amp;logoColor=white" alt="CI" /></a>
    <img src="https://img.shields.io/badge/Go-1.26%2B-303030?logo=go&amp;labelColor=161616&amp;logoColor=white" alt="Go 1.26+" />
    <img src="https://img.shields.io/badge/Gio-0.10-303030?labelColor=161616" alt="Gio 0.10" />
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-303030?labelColor=161616" alt="MIT license" /></a>
  </p>
  <p>
    <a href="https://github.com/windgatesh/windgate/releases"><b>Download</b></a> ·
    <a href="CHANGELOG.md">Changelog</a> ·
    <a href="https://github.com/windgatesh/windgate/issues">Issues</a>
  </p>
  <img src=".github/screens/terminal.jpg" alt="Windgate with the host list beside a split terminal" />
</div>

## <img src=".github/icons/zap.svg" width="20" height="20" alt="" /> Why Windgate

- **Native and fast.** No browser engine. A full redraw at 1080p takes under 6 ms, and an idle screen costs 0.04 ms per frame.
- **Everything in one place.** Hosts, keys, tunnels, SFTP and snippets share the same window and the same search.
- **Private by default.** Hosts, keys and passwords live in an encrypted vault, unlocked by your system, a master password or Windows Hello, Touch ID and fingerprint readers.

## <img src=".github/icons/grid.svg" width="20" height="20" alt="" /> Features

### <img src=".github/icons/terminal.svg" width="16" height="16" alt="" /> Terminal
- Its own VT emulator: truecolor, alternate screen, scrollback and reflow on resize
- GPU glyph rasterizer with color emoji and ligatures
- Tabs you can drag to reorder, split panes, and both restored on launch
- Broadcast input, scrollback search, clickable links, mouse reporting, OSC 7, 8 and 52, session logs
- A background image behind the terminal, with its own dim and opacity

### <img src=".github/icons/server.svg" width="16" height="16" alt="" /> Hosts and connections
- Folders, tags and drag and drop, with the server's OS shown per host
- Import from `~/.ssh/config` and Bitvise profiles, and Search Everywhere with Ctrl+Shift+P
- Password, key, SSH agent and keyboard-interactive sign in, jump hosts, keep-alive and reconnect
- Host key verification, certificates, agent forwarding and FIDO keys, and a command to run on connect

### <img src=".github/icons/wrench.svg" width="16" height="16" alt="" /> Tools
- Keychain with ed25519 generation and import, and a detail panel with the fingerprint, public key and the hosts that use each key
- Local, remote and SOCKS5 port forwarding
- SFTP with a transfer queue, remote editing and drag and drop in both directions
- Snippets with placeholders, server metrics and output triggers
- An MCP server, off by default, so AI clients can use your hosts without ever seeing a secret

## <img src=".github/icons/image.svg" width="20" height="20" alt="" /> Screenshots

| Start screen | New host |
|---|---|
| ![Start screen](.github/screens/home.jpg) | ![New host](.github/screens/hosts.jpg) |

| Keychain | Search Everywhere |
|---|---|
| ![Keychain](.github/screens/keys.jpg) | ![Search Everywhere](.github/screens/palette.jpg) |

| Snippets | Settings |
|---|---|
| ![Snippets](.github/screens/snippets.jpg) | ![Settings](.github/screens/settings.jpg) |

<p align="center"><img src=".github/screens/lock.jpg" alt="Windgate locked" width="50%" /></p>

## <img src=".github/icons/shield.svg" width="20" height="20" alt="" /> Security

- The vault is sealed with XChaCha20-Poly1305.
- Its key is protected by the system (DPAPI, Keychain or Secret Service), by an Argon2id master password, or by both.
- Windgate locks on demand, when idle or with your session, and unlocks with Windows Hello, Touch ID or a fingerprint reader.
- Exports are encrypted `.windgate` files that leave secrets out unless you include them, and imports never delete data or replace trusted host keys.
- Option to hide IP addresses on screen, for streams and screenshots.

## <img src=".github/icons/layers.svg" width="20" height="20" alt="" /> Appearance

Thirteen themes built on the same layout: Midnight, the default, plus Northlight, Carbon, Graphite, Paper, Catppuccin, Rosé Pine, Nord, Everforest, Gruvbox, Tokyo Night, Latte and Rosé Pine Dawn. Each one works with a solid background, Mica or Acrylic, and density, corners, tab style, accent color and a dark or light app icon can be changed in Settings with a live preview.

## <img src=".github/icons/monitor.svg" width="20" height="20" alt="" /> Platforms

| System | Status | Download |
|---|---|---|
| Windows 10 (1809+) and 11, x64 | Supported | Installer or portable `.zip` |
| Windows 11 on ARM64 | Native builds, not yet tested on hardware | `arm64` installer or `.zip` |
| macOS 12+ (Apple Silicon and Intel) | Experimental, see [#1](https://github.com/windgatesh/windgate/issues/1) | `.dmg` |
| Linux x86_64 (X11 and Wayland) | Experimental, see [#2](https://github.com/windgatesh/windgate/issues/2) | `.AppImage` |

| Feature | Windows | macOS | Linux |
|---|---|---|---|
| Vault key in the system keyring | DPAPI | Keychain | Secret Service |
| Unlock without the password | Windows Hello | Touch ID | Fingerprint (fprintd) |
| Lock with the session | ✓ | ✓ | logind (`LockedHint`) |
| Open `ssh://` and `sftp://` links | ✓ | ✓ | ✓ (xdg-mime) |
| Quick actions from the app icon | Recent hosts, SFTP and tasks | | Tasks |
| Updates from inside Windgate | ✓ | Opens the release page | AppImage |
| Drag files in and out of SFTP | ✓ | ✓ | ✓ (Wayland and X11) |
| FIDO keys | Windows WebAuthn | Through an SSH agent | Through an SSH agent |

## <img src=".github/icons/download.svg" width="20" height="20" alt="" /> Getting started

### Download

Grab your build from [Releases](https://github.com/windgatesh/windgate/releases). Builds aren't code-signed yet, so your system may ask you to confirm before running them. Boreal installs update to Windgate on their own, keeping your settings and vault.

### Build from source

Requires **Go 1.26+**. Linux also needs the Gio libraries (Wayland, X11, Vulkan and xkbcommon headers).

```sh
# Windows
go build -ldflags "-H windowsgui" -o bin/windgate.exe ./cmd/windgate

# macOS and Linux
go build -o bin/windgate ./cmd/windgate
```

```sh
./packaging/build.ps1 -Version 1.1.0   # Windows portable zip in dist/, add -Installer for the setup
```

Settings, the vault and the crash log live in `%AppData%\Windgate`, `~/Library/Application Support/Windgate` or `~/.config/Windgate`.

Run with `WINDGATE_DIAG=<folder>` to write the frame rate, memory stats and CPU and heap profiles to that folder every few seconds.

## <img src=".github/icons/layers.svg" width="20" height="20" alt="" /> Architecture

| Layer | Technology |
|---|---|
| Language | Go 1.26, no cgo on Windows |
| UI | Gio 0.10 (Direct3D 11, Metal, Vulkan), Lucide and Phosphor icons, Geist and JetBrains Mono |
| Terminal | `libs/vt` emulator, `libs/pty` (ConPTY, `/dev/ptmx`), `libs/glyphs` rasterizer |
| SSH | `golang.org/x/crypto/ssh`, `pkg/sftp` |
| Storage | XChaCha20-Poly1305 vault, key wrapped with DPAPI, Keychain or Secret Service, and/or Argon2id |

```
windgate/
├── cmd/windgate/          # entry point
├── ios/                   # the native iPhone app (SwiftUI)
├── internal/
│   ├── core/              # no UI: sessions, SSH, vault, tunnels, transfers, backup, updates
│   ├── common/            # shared UI: kit, terminal view, themes, icons, fonts
│   ├── desktop/           # the desktop app: sidebar, tabs, split panes and every panel
│   ├── mobile/            # the Android app: screens, navigation and touch controls
│   ├── bridge/            # the core behind the iPhone app, see docs/ios.md
│   ├── mcp/               # the Model Context Protocol server
│   └── platform/          # OS integration: shells, file drop, keyring, Hello, app icon
├── libs/                  # reusable libraries, each with its own go.mod
│   ├── vt/                # terminal emulator
│   ├── pty/               # pseudo terminals (ConPTY, Unix)
│   ├── glyphs/            # glyph rasterizer
│   └── gio/               # vendored Gio
└── packaging/             # release scripts, installer and icons
```

## <img src=".github/icons/info.svg" width="20" height="20" alt="" /> License

Released under the [MIT license](LICENSE). The embedded fonts (JetBrains Mono, Fira Code, Geist and Geist Mono) are under the SIL Open Font License 1.1, and the icons come from Lucide (ISC) and Phosphor (MIT).
