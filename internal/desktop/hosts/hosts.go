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
	h     base.Host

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

func (p *Panel) Title() string     { return "Hosts" }
func (p *Panel) Icon() *icons.Icon { return icons.FolderOutline }
func (p *Panel) Side() base.Side   { return base.Left }
func (p *Panel) Shortcut() string  { return "Alt+1" }

func (p *Panel) Refresh() {
	a := p.h
	d := a.Vault().Snapshot()
	p.hosts = d.Hosts
	p.folders = d.AllFolders()
	p.gen++
	sort.Slice(p.hosts, func(i, j int) bool {
		return strings.ToLower(p.hosts[i].Title()) < strings.ToLower(p.hosts[j].Title())
	})
}

func (p *Panel) ensure() {
	if p.rows != nil {
		return
	}

	p.rows = map[string]*kit.Row{}
	p.drags = map[string]*widget.Draggable{}
	p.groups = map[string]*groupRow{}
	p.connect = map[string]*widget.Clickable{}
	p.collapsed = map[string]bool{}
	p.folding = map[string]*kit.Anim{}
	p.foldShown = map[string]float32{}
	p.over = map[*bool]bool{}
	p.pressAt = map[*widget.Draggable]*f32.Point{}
}

func (p *Panel) Actions(gtx C) D {
	a := p.h
	k := a.Kit()
	th := a.Kit().Th

	if p.add.Clicked(gtx) {
		a.OpenDocked(base.Right, NewEditor(a, Defaults()))
	}

	if p.addFolder.Clicked(gtx) {
		p.newFolder(a, "")
	}

	if p.more.Clicked(gtx) {
		p.moreMenu.Width = moreMenuWidth
		p.moreMenu.Open([]kit.MenuItem{
			moreNewHost:       {Label: "New host", Icon: icons.PlusOutline, Shortcut: "Ctrl+Shift+N"},
			moreNewFolder:     {Label: "New folder…", Icon: icons.FolderOutline},
			moreImport:        {Label: "Import ~/.ssh/config", Icon: icons.DownloadOutline},
			moreImportBitvise: {Label: "Import Bitvise profiles…", Icon: icons.DownloadOutline},
			moreQuick:         {Label: "Quick connect…", Icon: icons.ArrowRight},
		}, image.Pt(gtx.Dp(actionButton*actionButtons-moreMenuWidth), gtx.Dp(actionButton+4)))
	}

	if i, ok := p.moreMenu.Chosen(); ok {
		switch i {
		case moreNewHost:
			a.OpenDocked(base.Right, NewEditor(a, Defaults()))
		case moreNewFolder:
			p.newFolder(a, "")
		case moreImport:
			a.ImportSSHConfig()
		case moreImportBitvise:
			a.ImportBitvise()
		case moreQuick:
			a.ShowPalette()
		}
	}

	btn := func(clk *widget.Clickable, ic *icons.Icon) layout.FlexChild {
		return layout.Rigid(func(gtx C) D { return k.IconButtonSized(gtx, clk, ic, false, actionButton, 16, th.TextMuted) })
	}
	dims := layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		btn(&p.addFolder, icons.NewFolderOutline),
		btn(&p.add, icons.PlusOutline),
		btn(&p.more, icons.MoreH),
	)
	k.Menu(gtx, &p.moreMenu)
	return dims
}

func (p *Panel) items() []hostItem {
	key := itemsKey{p.gen, p.edit.active, p.edit.parent, p.edit.path, p.folds}

	if p.itemsOK && key == p.itemsKey {
		return p.cached
	}

	p.cached, p.itemsKey, p.itemsOK = p.buildItems(), key, true
	return p.cached
}

func (p *Panel) buildItems() []hostItem {
	children := map[string][]string{}

	for _, f := range p.folders {
		parent := vault.FolderParent(f)
		children[parent] = append(children[parent], f)
	}

	hostsIn := map[string][]*vault.Host{}

	for i := range p.hosts {
		g := vault.CleanFolder(p.hosts[i].Group)
		hostsIn[g] = append(hostsIn[g], &p.hosts[i])
	}

	var out []hostItem
	var walk func(folder string, depth int, fold string)
	walk = func(folder string, depth int, fold string) {
		if p.edit.active && p.edit.path == "" && p.edit.parent == folder {
			out = append(out, hostItem{depth: depth, newDir: true})
		}

		for _, f := range children[folder] {
			out = append(out, hostItem{folder: f, depth: depth, full: len(children[f]) > 0 || len(hostsIn[f]) > 0, fold: fold})
			inner := fold
			_, folding := p.foldShown[f]

			if inner == "" && folding {
				inner = f
			}

			if !p.collapsed[f] || inner == f {
				walk(f, depth+1, inner)
			}
		}

		for _, h := range hostsIn[folder] {
			out = append(out, hostItem{depth: depth, host: h, fold: fold})
		}
	}
	walk("", 0, "")
	return out
}

func (p *Panel) Body(gtx C) D {
	defer p.enter.Ready()

	a := p.h
	p.ensure()
	p.handleMenus(a, gtx)
	p.stepFolds(gtx)

	items := kit.TrackGone(&p.enter, p.items(), hostItem.key, p.removed)
	dims := a.Kit().List(gtx, &p.list, len(items), func(gtx C, i int) D {
		return p.item(a, gtx, items[i])
	})
	p.invalidateIfStale(gtx)
	return dims
}

func (p *Panel) invalidateIfStale(gtx C) {
	if (itemsKey{p.gen, p.edit.active, p.edit.parent, p.edit.path, p.folds}) != p.itemsKey {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (p *Panel) stepFolds(gtx C) {
	clear(p.foldShown)

	for folder, anim := range p.folding {
		shown := anim.Animate(gtx, 1, kit.Slow)

		if p.collapsed[folder] {
			shown = anim.Leave(gtx, 0, kit.Normal)
		}

		if !anim.Running(gtx.Now) {
			delete(p.folding, folder)
			continue
		}

		p.foldShown[folder] = shown
	}

	p.folds = len(p.foldShown)
}

func (p *Panel) toggleFolder(folder string) {
	if _, ok := p.folding[folder]; !ok {
		anim := &kit.Anim{}
		anim.Set(kit.B2F(!p.collapsed[folder]))
		p.folding[folder] = anim
	}

	p.collapsed[folder] = !p.collapsed[folder]
	p.gen++
}

func (p *Panel) beginFrame() {
	p.dragging = p.dragNow
	p.dragNow = false
}

type sideItem struct {
	header string
	host   hostItem
	empty  bool
}

func (p *Panel) Sidebar(gtx C) D {
	defer p.enter.Ready()

	a := p.h
	k := a.Kit()
	p.ensure()
	p.beginFrame()
	p.handleMenus(a, gtx)
	p.stepFolds(gtx)

	var items []sideItem
	items = append(items, sideItem{header: "Hosts"})
	hosts := kit.TrackGone(&p.enter, p.items(), hostItem.key, p.removed)

	for _, it := range hosts {
		items = append(items, sideItem{host: it})
	}

	if len(hosts) == 0 {
		items = append(items, sideItem{empty: true})
	}
	p.listHeight = gtx.Constraints.Max.Y

	dims := layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx C) D {
		return k.List(gtx, &p.sideList, len(items), func(gtx C, i int) D {
			it := items[i]

			switch {
			case it.header != "":
				return p.sectionHeader(a, gtx, it.header, it.header == "Hosts")
			case it.empty:
				return p.hostsEmpty(a, gtx)
			default:
				return p.item(a, gtx, it.host)
			}
		})
	})
	p.invalidateIfStale(gtx)
	return dims
}

func (p *Panel) sectionHeader(a base.Host, gtx C, title string, hosts bool) D {
	k := a.Kit()

	if hosts {
		p.acceptDrop(a, gtx, &p.rootDrop, "")
	}

	dims := layout.Inset{Left: 12, Right: 4, Top: 18, Bottom: 4}.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = gtx.Dp(26)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return k.PanelTitle(gtx, title)
			}),
			layout.Rigid(func(gtx C) D {
				if !hosts {
					return D{}
				}

				return p.Actions(gtx)
			}),
		)
	})

	if hosts {
		p.dropArea(a, gtx, &p.rootDrop, dims.Size)
	}

	return dims
}

func (p *Panel) hostsEmpty(a base.Host, gtx C) D {
	k := a.Kit()
	th := a.Kit().Th

	return layout.Inset{Left: 12, Top: 4, Bottom: 8}.Layout(gtx, func(gtx C) D {
		return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint}, "No hosts yet")
	})
}

func New(h base.Host) *Panel {
	return &Panel{h: h}
}

type (
	C = base.C
	D = base.D
)
