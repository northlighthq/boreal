package base

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/x/explorer"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/common/toast"
	"github.com/northlighthq/windgate/internal/core/accountsync"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/core/tunnel"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/platform/dragdrop"
	"github.com/northlighthq/windgate/internal/platform/shell"
)

type (
	C = layout.Context
	D = layout.Dimensions
)

type Side int

const (
	Left Side = iota
	Right
)

type Modal interface {
	Layout(gtx C) bool
}

type Choice struct {
	Title   string
	Message string
	Actions []ChoiceAction
	All     string
}

type ChoiceAction struct {
	Label  string
	Danger bool
}

type Docker interface {
	Dialog() *kit.Dialog
}

type Tool interface {
	Title() string
	Icon() *icons.Icon
	Side() Side
	Shortcut() string
	Actions(gtx C) D
	Body(gtx C) D
	Refresh()
}

type Host interface {
	Kit() *kit.Kit
	Vault() *vault.Vault
	Toasts() *toast.Stack
	Explorer() *explorer.Explorer
	Tunnels() *tunnel.Manager
	Transfers() *transfer.Queue
	CloudSync() *accountsync.Syncer
	Invalidate()
	TitleBar(gtx C) D

	Settings() config.Settings
	UpdateSettings(s config.Settings)
	PreviewTheme(s config.Settings) *theme.Theme
	SetTheme(name string)
	Profiles() []shell.Profile
	DefaultProfile() shell.Profile

	Open(m Modal)
	OpenDocked(s Side, m Modal)
	OpenIn(t Tool, m Modal)
	CloseDocked(s Side)
	ShowTool(t Tool)
	ShowPalette()
	AskPassword(title, message string) (string, bool)
	AskTrustHosts(hosts []vault.KnownHost) bool
	AskChoice(c Choice) (action int, all, ok bool)
	AskKeyPassphrase(message string) (pass string, remember bool, ok bool)
	RememberPassphrase(keyID, pass string)
	LockVault()
	CanLock() bool
	HelloAvailable() bool
	ExportData()
	ImportData()
	ExportSSHConfig()
	DragOut(files []dragdrop.VirtualFile)
	OpenURL(url string)

	Connect(h vault.Host)
	ConnectSplit(h vault.Host)
	OpenSFTP(h vault.Host)
	QuickConnect(target string) bool
	NewLocalTab(p shell.Profile)
	ImportSSHConfig()
	ImportBitvise()
	RunSnippet(s vault.Snippet, execute bool)
	RunSnippetOn(s vault.Snippet, hostIDs []string)
	ActiveSession() *session.Session

	Update() UpdateInfo
	CheckForUpdates()
	DownloadUpdate()
	RestartToUpdate()
}

type UpdateState uint8

const (
	UpdateIdle UpdateState = iota
	UpdateChecking
	UpdateCurrent
	UpdateAvailable
	UpdateDownloading
	UpdateReady
	UpdateFailed
)

type UpdateInfo struct {
	State    UpdateState
	Version  string
	Progress float32
	Err      string
}

func (i UpdateInfo) Label() string {
	switch i.State {
	case UpdateChecking:
		return "Checking for updates…"
	case UpdateCurrent:
		return "Windgate is up to date."
	case UpdateAvailable:
		return "Version " + i.Version + " is available."
	case UpdateDownloading:
		return "Downloading version " + i.Version + "… " + strconv.Itoa(int(i.Progress*100)) + "%"
	case UpdateReady:
		return "Version " + i.Version + " is ready. It installs when Windgate closes."
	case UpdateFailed:
		return "Couldn't update. " + i.Err
	}

	return ""
}
