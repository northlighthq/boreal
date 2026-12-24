package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
	"github.com/windgatesh/windgate/internal/core/config"
	"github.com/windgatesh/windgate/internal/core/vault"
	"github.com/windgatesh/windgate/internal/mobile/nav"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
	Widget     = layout.Widget
)

const (
	TextBody    = unit.Sp(15)
	TextSub     = unit.Sp(13)
	TextCaption = unit.Sp(12)
	TextBar     = unit.Sp(17)
	TextLarge   = unit.Sp(24)

	Gutter        = unit.Dp(16)
	MinTouch      = unit.Dp(48)
	RowHeight     = unit.Dp(60)
	FieldHeight   = unit.Dp(46)
	ButtonHeight  = unit.Dp(46)
	LeadSize      = unit.Dp(18)
	LeadWidth     = unit.Dp(22)
	SectionGap    = unit.Dp(24)
	EmptyMaxWidth = unit.Dp(300)
)

type Host interface {
	Kit() *kit.Kit
	Vault() *vault.Vault
	Data() vault.Data
	Settings() config.Settings
	UpdateSettings(settings config.Settings)
	Push(screen nav.Screen)
	Pop()
	ShowSheet(sheet *Sheet)
	Ask(dialog *Dialog)
	Notify(title, message string)
	Invalidate()
	Connect(host vault.Host)
}

type Action struct {
	Name    string
	Icon    *icons.Icon
	Click   *widget.Clickable
	Do      func()
	Primary bool
}

type Actionable interface {
	Actions() []Action
}

type FullScreen interface {
	FullScreen() bool
}

type Immersive interface {
	Immersive() bool
}

type Focusable interface {
	Refocus()
}

type Subtitled interface {
	Subtitle() string
}
