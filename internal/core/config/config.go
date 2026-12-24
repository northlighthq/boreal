package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

var legacyDirs = []string{"Boreal"}

const (
	appDir        = "Windgate"
	previewDir    = "Windgate Mobile Preview"
	settingsFile  = "settings.json"
	schemesFolder = "themes"
	imagesFolder  = "backgrounds"
)

const (
	CursorBlock     = "block"
	CursorBar       = "bar"
	CursorUnderline = "underline"
)

const (
	ClipboardAsk   = "ask"
	ClipboardAllow = "allow"
	ClipboardBlock = "block"
)

const (
	HostIconsOS       = "os"
	HostIconsTerminal = "terminal"
)

const (
	BackdropNone    = "none"
	BackdropMica    = "mica"
	BackdropAcrylic = "acrylic"

	AppIconDark  = "dark"
	AppIconLight = "light"

	defaultOpacity  = 70
	defaultImageDim = 85
	MinOpacity      = 30
	MaxOpacity      = 100
)

const (
	HostIconTintColor = "color"
	HostIconTintMono  = "mono"
)

const (
	UploadGlow   = "glow"
	UploadDecode = "decode"
	UploadType   = "type"
	UploadWave   = "wave"
	UploadScan   = "scan"
	UploadBlocks = "blocks"
	UploadCount  = "count"
	UploadRing   = "ring"
	UploadLine   = "line"
	UploadNone   = "none"
)

type Settings struct {
	Theme            string  `json:"theme"`
	FontSize         float32 `json:"fontSize"`
	LineHeight       float32 `json:"lineHeight"`
	CursorStyle      string  `json:"cursorStyle"`
	CursorBlink      bool    `json:"cursorBlink"`
	Scrollback       int     `json:"scrollback"`
	CopyOnSelect     bool    `json:"copyOnSelect"`
	Shell            string  `json:"shell"`
	ConfirmClose     bool    `json:"confirmClose"`
	HideAddresses    bool    `json:"hideAddresses"`
	TerminalFont     string  `json:"terminalFont"`
	KeepAlive        int     `json:"keepAliveSeconds"`
	LockAfter        int     `json:"lockAfterMinutes"`
	SidebarWidth     float32 `json:"sidebarWidth"`
	SidebarOpen      string  `json:"sidebarOpen"`
	DesignVersion    int     `json:"designVersion"`
	Onboarded        bool    `json:"onboarded"`
	RestoreTabs      bool    `json:"restoreTabs"`
	Ligatures        bool    `json:"ligatures"`
	Highlight        bool    `json:"highlightOutput"`
	Clipboard        string  `json:"serverClipboard"`
	AutoUpdate       bool    `json:"autoUpdate"`
	BroadcastSkip    string  `json:"broadcastSkipTags"`
	Accent           string  `json:"accent"`
	Density          string  `json:"density"`
	Corners          string  `json:"corners"`
	TermScheme       string  `json:"terminalScheme"`
	TabStyle         string  `json:"tabStyle"`
	TabIcons         bool    `json:"tabIcons"`
	TabActivity      bool    `json:"tabActivity"`
	HostIcons        string  `json:"hostIcons"`
	HostIconTint     string  `json:"hostIconTint"`
	Backdrop         string  `json:"backdrop"`
	FrameOpacity     int     `json:"frameOpacity"`
	TermOpacity      int     `json:"terminalOpacity"`
	TermImage        string  `json:"terminalImage"`
	TermImageDim     int     `json:"terminalImageDim"`
	TermImageOpacity int     `json:"terminalImageOpacity"`
	AppIcon          string  `json:"appIcon"`

	SystemKnownHosts bool `json:"systemKnownHosts"`
	WriteKnownHosts  bool `json:"writeKnownHosts"`
	LockOnSystemLock bool `json:"lockOnSystemLock"`
	WindowsHello     bool `json:"windowsHello"`
	TaskbarHosts     bool `json:"taskbarHosts"`

	SFTPOnConnect  bool   `json:"sftpOnConnect"`
	SFTPSort       string `json:"sftpSort"`
	SFTPReverse    bool   `json:"sftpReverse"`
	SFTPHideHidden bool   `json:"sftpHideHidden"`
	SFTPFollow     bool   `json:"sftpFollowTerminal"`
	UploadEffect   string `json:"uploadAnimation"`
}

const (
	SFTPSortName     = ""
	SFTPSortSize     = "size"
	SFTPSortModified = "modified"
)

const designVersion = 3

var uploadEffects = map[string]struct{}{UploadGlow: {}, UploadDecode: {}, UploadType: {}, UploadWave: {}, UploadScan: {}, UploadBlocks: {}, UploadCount: {}, UploadRing: {}, UploadLine: {}, UploadNone: {}}

var themes = map[string]struct{}{"carbon": {}, "graphite": {}, "midnight": {}, "paper": {}, "catppuccin": {}, "rosepine": {}, "nord": {}, "everforest": {}, "gruvbox": {}, "tokyonight": {}, "latte": {}, "dawn": {}}

var renamedThemes = map[string]string{"ember": "gruvbox", "tide": "tokyonight", "moss": "everforest", "dusk": "catppuccin", "bloom": "latte"}

func Defaults() Settings {
	return Settings{
		Theme:        "midnight",
		FontSize:     13,
		LineHeight:   1.2,
		CursorStyle:  CursorBlock,
		CursorBlink:  true,
		Scrollback:   10_000,
		CopyOnSelect: false,
		ConfirmClose: true,
		KeepAlive:    30,
		LockAfter:    15,
		RestoreTabs:  true,

		SystemKnownHosts: true,
		LockOnSystemLock: true,
		WindowsHello:     true,
		TaskbarHosts:     true,
		Clipboard:        ClipboardAsk,
		AutoUpdate:       true,
		Ligatures:        true,
		Highlight:        true,
		BroadcastSkip:    "prod, production",
		SidebarWidth:     280,
		SidebarOpen:      "hosts",
		Density:          "normal",
		Corners:          "normal",
		TabStyle:         "classic",
		TabIcons:         true,
		TabActivity:      true,
		HostIcons:        HostIconsOS,
		HostIconTint:     HostIconTintColor,
		Backdrop:         BackdropNone,
		AppIcon:          AppIconDark,
		FrameOpacity:     defaultOpacity,
		TermOpacity:      MaxOpacity,
		TermImageDim:     defaultImageDim,
		TermImageOpacity: MaxOpacity,
		DesignVersion:    designVersion,
		UploadEffect:     UploadGlow,
	}
}

var preview bool

func UsePreview() {
	preview = true
}

func Dir() (string, error) {
	base, err := os.UserConfigDir()

	if err != nil {
		return "", err
	}

	if preview {
		dir := filepath.Join(base, previewDir)
		return dir, os.MkdirAll(dir, 0o700)
	}

	dir := filepath.Join(base, appDir)

	if private, ok := privateDir(); ok {
		dir = movePrivate(dir, private)
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	return dir, nil
}

func movePrivate(dir, private string) string {
	_, err := os.Stat(private)

	switch {
	case err == nil:
		return private
	case !errors.Is(err, fs.ErrNotExist):
		return dir
	case !exists(dir):
		return private
	}

	if os.MkdirAll(filepath.Dir(private), 0o700) != nil || os.Rename(dir, private) != nil {
		return dir
	}

	return private
}

func ImagesDir() (string, error) {
	dir, err := Dir()

	if err != nil {
		return "", err
	}

	return filepath.Join(dir, imagesFolder), nil
}

func SchemesDir() (string, error) {
	dir, err := Dir()

	if err != nil {
		return "", err
	}

	return filepath.Join(dir, schemesFolder), nil
}

func Load() Settings {
	settings := Defaults()
	dir, err := Dir()

	if err != nil {
		return settings
	}

	data, err := os.ReadFile(filepath.Join(dir, settingsFile))

	if err != nil {
		return settings
	}

	json.Unmarshal(data, &settings)
	return settings.sanitized()
}

func Save(settings Settings) error {
	dir, err := Dir()

	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(settings, "", "  ")

	if err != nil {
		return err
	}

	return writeAtomic(filepath.Join(dir, settingsFile), data)
}

func (settings Settings) sanitized() Settings {
	preferences := Defaults()

	if settings.DesignVersion < designVersion {
		if settings.Theme == "light" {
			settings.Theme = "paper"
		} else {
			settings.Theme = preferences.Theme
		}

		settings.DesignVersion = designVersion
	}

	if name, ok := renamedThemes[settings.Theme]; ok {
		settings.Theme = name
	}

	if _, ok := themes[settings.Theme]; !ok {
		settings.Theme = preferences.Theme
	}

	if settings.FontSize < 8 || settings.FontSize > 40 {
		settings.FontSize = preferences.FontSize
	}

	if settings.LineHeight < 1 || settings.LineHeight > 2 {
		settings.LineHeight = preferences.LineHeight
	}

	if settings.Scrollback < 0 {
		settings.Scrollback = preferences.Scrollback
	}

	if settings.SidebarWidth < 200 {
		settings.SidebarWidth = preferences.SidebarWidth
	}

	if settings.Clipboard != ClipboardAllow && settings.Clipboard != ClipboardBlock {
		settings.Clipboard = ClipboardAsk
	}

	if settings.HostIcons != HostIconsTerminal {
		settings.HostIcons = HostIconsOS
	}

	if settings.HostIconTint != HostIconTintMono {
		settings.HostIconTint = HostIconTintColor
	}

	if _, ok := uploadEffects[settings.UploadEffect]; !ok {
		settings.UploadEffect = preferences.UploadEffect
	}

	return settings
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)

	if err != nil {
		return err
	}

	_, err = file.Write(data)

	if err == nil {
		err = file.Sync()
	}

	if cerr := file.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		os.Remove(tmp)
		return err
	}

	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}

	return nil
}

func WriteAtomic(path string, data []byte) error {
	return writeAtomic(path, data)
}
