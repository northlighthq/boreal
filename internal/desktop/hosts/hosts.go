package hosts

import (
	"image"
	"sort"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	hostMime   = "application/x-windgate-host"
	folderMime = "application/x-windgate-folder"
)

const folderIndent = 16

const dragThreshold = 6

const (
	actionButton  = 26
	actionButtons = 3
	moreMenuWidth = 240
)

const (
	hostMenuConnect = iota
	hostMenuSplit
	hostMenuSFTP
	hostMenuSep1
	hostMenuEdit
	hostMenuDuplicate
	hostMenuMove
	hostMenuCopy
	hostMenuSep2
	hostMenuDelete
)

const (
	folderMenuNewHost = iota
	folderMenuNewFolder
	folderMenuRename
	folderMenuSep
	folderMenuDelete
)

const (
	moreNewHost = iota
	moreNewFolder
	moreImport
	moreImportBitvise
	moreQuick
)

type Panel struct {
	enter kit.Entrance
	app   base.Host

	sideList   kit.ScrollList
	add        widget.Clickable
	listHeight int
	addFolder  widget.Clickable
	more       widget.Clickable
	moreMenu   kit.Menu
	list       kit.ScrollList

	hosts   []vault.Host
	folders []string

	rows      map[string]*kit.Row
	drags     map[string]*widget.Draggable
	groups    map[string]*groupRow
	connect   map[string]*widget.Clickable
	collapsed map[string]bool
	folding   map[string]*kit.Anim
	foldShown map[string]float32
	folds     int
	selected  string

	menu       kit.Menu
	menuHost   vault.Host
	moveMenu   kit.Menu
	moveDest   []string
	folderMenu kit.Menu
	menuFolder string

	rootDrop bool
	dragging bool
	dragNow  bool
	over     map[*bool]bool
	moved    bool
	pressAt  map[*widget.Draggable]*f32.Point
	edit     folderEdit

	gen      int
	itemsKey itemsKey
	itemsOK  bool
	cached   []hostItem
}

type groupRow struct {
	row  kit.Row
	drag widget.Draggable
	drop bool
}

type itemsKey struct {
	gen    int
	edit   bool
	parent string
	path   string
	folds  int
}

type hostItem struct {
	folder string
	depth  int
	newDir bool
	full   bool
	fold   string
	host   *vault.Host
}

func (panel *Panel) Title() string     { return "Hosts" }
func (panel *Panel) Icon() *icons.Icon { return icons.FolderOutline }
func (panel *Panel) Side() base.Side   { return base.Left }
func (panel *Panel) Shortcut() string  { return "Alt+1" }

func (panel *Panel) Refresh() {
	app := panel.app
	data := app.Vault().Snapshot()
	panel.hosts = data.Hosts
	panel.folders = data.AllFolders()
	panel.gen++
	sort.Slice(panel.hosts, func(index, next int) bool {
		return strings.ToLower(panel.hosts[index].Title()) < strings.ToLower(panel.hosts[next].Title())
	})
}

func (panel *Panel) ensure() {
	if panel.rows != nil {
		return
	}

	panel.rows = map[string]*kit.Row{}
	panel.drags = map[string]*widget.Draggable{}
	panel.groups = map[string]*groupRow{}
	panel.connect = map[string]*widget.Clickable{}
	panel.collapsed = map[string]bool{}
	panel.folding = map[string]*kit.Anim{}
	panel.foldShown = map[string]float32{}
	panel.over = map[*bool]bool{}
	panel.pressAt = map[*widget.Draggable]*f32.Point{}
}

func (panel *Panel) Actions(gtx Context) Dimensions {
	app := panel.app
	ui := app.Kit()
	th := app.Kit().Th

	if panel.add.Clicked(gtx) {
		app.OpenDocked(base.Right, NewEditor(app, Defaults()))
	}

	if panel.addFolder.Clicked(gtx) {
		panel.newFolder(app, "")
	}

	if panel.more.Clicked(gtx) {
		panel.moreMenu.Width = moreMenuWidth
		panel.moreMenu.Open([]kit.MenuItem{
			moreNewHost:       {Label: "New host", Icon: icons.PlusOutline, Shortcut: "Ctrl+Shift+N"},
			moreNewFolder:     {Label: "New folder…", Icon: icons.FolderOutline},
			moreImport:        {Label: "Import ~/.ssh/config", Icon: icons.DownloadOutline},
			moreImportBitvise: {Label: "Import Bitvise profiles…", Icon: icons.DownloadOutline},
			moreQuick:         {Label: "Quick connect…", Icon: icons.ArrowRight},
		}, image.Pt(gtx.Dp(actionButton*actionButtons-moreMenuWidth), gtx.Dp(actionButton+4)))
	}

	if index, ok := panel.moreMenu.Chosen(); ok {
		switch index {
		case moreNewHost:
			app.OpenDocked(base.Right, NewEditor(app, Defaults()))
		case moreNewFolder:
			panel.newFolder(app, "")
		case moreImport:
			app.ImportSSHConfig()
		case moreImportBitvise:
			app.ImportBitvise()
		case moreQuick:
			app.ShowPalette()
		}
	}

	btn := func(clk *widget.Clickable, ic *icons.Icon) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return ui.IconButtonSized(gtx, clk, ic, false, actionButton, 16, th.TextMuted)
		})
	}
	dims := layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		btn(&panel.addFolder, icons.NewFolderOutline),
		btn(&panel.add, icons.PlusOutline),
		btn(&panel.more, icons.MoreH),
	)
	ui.Menu(gtx, &panel.moreMenu)
	return dims
}

func (panel *Panel) items() []hostItem {
	key := itemsKey{panel.gen, panel.edit.active, panel.edit.parent, panel.edit.path, panel.folds}

	if panel.itemsOK && key == panel.itemsKey {
		return panel.cached
	}

	panel.cached, panel.itemsKey, panel.itemsOK = panel.buildItems(), key, true
	return panel.cached
}

func (panel *Panel) buildItems() []hostItem {
	children := map[string][]string{}

	for _, folder := range panel.folders {
		parent := vault.FolderParent(folder)
		children[parent] = append(children[parent], folder)
	}

	hostsIn := map[string][]*vault.Host{}

	for index := range panel.hosts {
		group := vault.CleanFolder(panel.hosts[index].Group)
		hostsIn[group] = append(hostsIn[group], &panel.hosts[index])
	}

	var out []hostItem
	var walk func(folder string, depth int, fold string)
	walk = func(folder string, depth int, fold string) {
		if panel.edit.active && panel.edit.path == "" && panel.edit.parent == folder {
			out = append(out, hostItem{depth: depth, newDir: true})
		}

		for _, file := range children[folder] {
			out = append(out, hostItem{folder: file, depth: depth, full: len(children[file]) > 0 || len(hostsIn[file]) > 0, fold: fold})
			inner := fold
			_, folding := panel.foldShown[file]

			if inner == "" && folding {
				inner = file
			}

			if !panel.collapsed[file] || inner == file {
				walk(file, depth+1, inner)
			}
		}

		for _, host := range hostsIn[folder] {
			out = append(out, hostItem{depth: depth, host: host, fold: fold})
		}
	}
	walk("", 0, "")
	return out
}

func (panel *Panel) Body(gtx Context) Dimensions {
	defer panel.enter.Ready()

	app := panel.app
	panel.ensure()
	panel.handleMenus(app, gtx)
	panel.stepFolds(gtx)

	items := kit.TrackGone(&panel.enter, panel.items(), hostItem.key, panel.removed)
	dims := app.Kit().List(gtx, &panel.list, len(items), func(gtx Context, index int) Dimensions {
		return panel.item(app, gtx, items[index])
	})
	panel.invalidateIfStale(gtx)
	return dims
}

func (panel *Panel) invalidateIfStale(gtx Context) {
	if (itemsKey{panel.gen, panel.edit.active, panel.edit.parent, panel.edit.path, panel.folds}) != panel.itemsKey {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (panel *Panel) stepFolds(gtx Context) {
	clear(panel.foldShown)

	for folder, anim := range panel.folding {
		shown := anim.Animate(gtx, 1, kit.Slow)

		if panel.collapsed[folder] {
			shown = anim.Leave(gtx, 0, kit.Normal)
		}

		if !anim.Running(gtx.Now) {
			delete(panel.folding, folder)
			continue
		}

		panel.foldShown[folder] = shown
	}

	panel.folds = len(panel.foldShown)
}

func (panel *Panel) toggleFolder(folder string) {
	if _, ok := panel.folding[folder]; !ok {
		anim := &kit.Anim{}
		anim.Set(kit.B2F(!panel.collapsed[folder]))
		panel.folding[folder] = anim
	}

	panel.collapsed[folder] = !panel.collapsed[folder]
	panel.gen++
}

func (panel *Panel) beginFrame() {
	panel.dragging = panel.dragNow
	panel.dragNow = false
}

type sideItem struct {
	header string
	host   hostItem
	empty  bool
}

func (panel *Panel) Sidebar(gtx Context) Dimensions {
	defer panel.enter.Ready()

	app := panel.app
	ui := app.Kit()
	panel.ensure()
	panel.beginFrame()
	panel.handleMenus(app, gtx)
	panel.stepFolds(gtx)

	var items []sideItem
	items = append(items, sideItem{header: "Hosts"})
	hosts := kit.TrackGone(&panel.enter, panel.items(), hostItem.key, panel.removed)

	for _, it := range hosts {
		items = append(items, sideItem{host: it})
	}

	if len(hosts) == 0 {
		items = append(items, sideItem{empty: true})
	}
	panel.listHeight = gtx.Constraints.Max.Y

	dims := layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.List(gtx, &panel.sideList, len(items), func(gtx Context, index int) Dimensions {
			it := items[index]

			switch {
			case it.header != "":
				return panel.sectionHeader(app, gtx, it.header, it.header == "Hosts")
			case it.empty:
				return panel.hostsEmpty(app, gtx)
			default:
				return panel.item(app, gtx, it.host)
			}
		})
	})
	panel.invalidateIfStale(gtx)
	return dims
}

func (panel *Panel) sectionHeader(app base.Host, gtx Context, title string, hosts bool) Dimensions {
	ui := app.Kit()

	if hosts {
		panel.acceptDrop(app, gtx, &panel.rootDrop, "")
	}

	dims := layout.Inset{Left: 12, Right: 4, Top: 18, Bottom: 4}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(26)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx Context) Dimensions {
				return ui.PanelTitle(gtx, title)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if !hosts {
					return Dimensions{}
				}

				return panel.Actions(gtx)
			}),
		)
	})

	if hosts {
		panel.dropArea(app, gtx, &panel.rootDrop, dims.Size)
	}

	return dims
}

func (panel *Panel) hostsEmpty(app base.Host, gtx Context) Dimensions {
	ui := app.Kit()
	th := app.Kit().Th

	return layout.Inset{Left: 12, Top: 4, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "No hosts yet")
	})
}

func New(app base.Host) *Panel {
	return &Panel{app: app}
}

type (
	Context    = base.Context
	Dimensions = base.Dimensions
)
