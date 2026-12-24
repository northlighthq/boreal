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
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

type Side int

const (
	Left Side = iota
	Right
)

type Modal interface {
	Layout(gtx Context) bool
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
	Actions(gtx Context) Dimensions
	Body(gtx Context) Dimensions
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
	TitleBar(gtx Context) Dimensions

	Settings() config.Settings
	UpdateSettings(settings config.Settings)
	PreviewTheme(settings config.Settings) *theme.Theme
	SetTheme(name string)
	Profiles() []shell.Profile
	DefaultProfile() shell.Profile

	Open(modal Modal)
	OpenDocked(side Side, modal Modal)
	OpenIn(tool Tool, modal Modal)
	CloseDocked(side Side)
	ShowTool(tool Tool)
	ShowPalette()
	AskPassword(title, message string) (string, bool)
	AskTrustHosts(hosts []vault.KnownHost) bool
	AskChoice(choice Choice) (action int, all, ok bool)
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

	Connect(host vault.Host)
	ConnectSplit(host vault.Host)
	OpenSFTP(host vault.Host)
	QuickConnect(target string) bool
	NewLocalTab(profile shell.Profile)
	ImportSSHConfig()
	ImportBitvise()
	RunSnippet(snippet vault.Snippet, execute bool)
	RunSnippetOn(snippet vault.Snippet, hostIDs []string)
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

func (updateInfo UpdateInfo) Label() string {
	switch updateInfo.State {
	case UpdateChecking:
		return "Checking for updates…"
	case UpdateCurrent:
		return "Windgate is up to date."
	case UpdateAvailable:
		return "Version " + updateInfo.Version + " is available."
	case UpdateDownloading:
		return "Downloading version " + updateInfo.Version + "… " + strconv.Itoa(int(updateInfo.Progress*100)) + "%"
	case UpdateReady:
		return "Version " + updateInfo.Version + " is ready. It installs when Windgate closes."
	case UpdateFailed:
		return "Couldn't update. " + updateInfo.Err
	}

	return ""
}
