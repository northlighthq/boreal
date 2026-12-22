package theme

import (
	"image/color"

	"gioui.org/font"
	"gioui.org/unit"
)

type Chrome struct {
	RailItemHeight unit.Dp
	RailIndicator  bool
	RailGroupGap   unit.Dp
	SearchOutlined bool
	RailWidth      unit.Dp
	Typeface       font.Typeface
	LogoSize       unit.Dp
	LogoGap        unit.Dp
	StrongTitles   bool
	CenteredEmpty  bool
	PlainIcons     bool
	Launcher       bool
	FlatButtons    bool
	TermPadding    unit.Dp
	OutlinedCards  bool
	Spotlight      bool
	Docked         bool
	Glass          bool
}

var defaultChrome = Chrome{
	RailItemHeight: 44,
	RailWidth:      52,
	LogoSize:       30,
	LogoGap:        40,
	TermPadding:    12,
}

var midnightChrome = Chrome{
	RailItemHeight: 46,
	RailIndicator:  true,
	RailGroupGap:   14,
	SearchOutlined: true,
	RailWidth:      60,
	Typeface:       "Geist",
	LogoSize:       30,
	LogoGap:        32,
	StrongTitles:   true,
	CenteredEmpty:  true,
	PlainIcons:     true,
	Launcher:       true,
	FlatButtons:    true,
	TermPadding:    18,
	OutlinedCards:  true,
	Spotlight:      true,
	Docked:         true,
}

func refineMidnight(t *Theme) {
	t.Window = hex(0x0a0a0a)
	t.Panel = hex(0x0a0a0a)
	t.Editor = hex(0x000000)
	t.Background = hex(0x000000)
	t.Border = hex(0x232323)
	t.Divider = hex(0x1c1c1c)
	t.Field = hex(0x141414)
	t.FieldLine = hex(0x2a2a2a)
	t.Hover = hex(0x161616)
	t.Pressed = hex(0x1d1d1d)
	t.Selection = hex(0x1f1f1f)
	t.Inactive = hex(0x1a1a1a)
	t.TextFaint = hex(0x5e5e5e)
	t.Popup = hex(0x0a0a0a)
	t.Scrim = alpha(hex(0x000000), 0xb8)
	t.Chrome = midnightChrome
}

const (
	glassFieldVeil    = 0x59
	glassHoverVeil    = 0x40
	glassPressedVeil  = 0x59
	glassSelectVeil   = 0x80
	glassFieldLine    = 0x3a3a3a
	glassDividerColor = 0x262626
	glassRaisedColor  = 0x2a2a2a
	glassRaisedHover  = 0x383838
	glassMutedText    = 0xb8b8b8
	glassContentColor = 0x1c1c1c
	glassFaintText    = 0x8e8e8e
)

func (t *Theme) Translucent(frame, terminal float32) {
	t.Window = scaleAlpha(t.Window, frame)
	t.Frame = scaleAlpha(t.Frame, frame)
	t.Panel = color.NRGBA{}
	t.Field = alpha(hex(0x000000), glassFieldVeil)
	t.FieldLine = hex(glassFieldLine)
	t.Hover = alpha(hex(0x000000), glassHoverVeil)
	t.Pressed = alpha(hex(0x000000), glassPressedVeil)
	t.Selection = alpha(hex(0x000000), glassSelectVeil)
	t.Inactive = t.Selection
	t.Divider = hex(glassDividerColor)
	t.Chrome.Glass = true
	t.GlassRaised = hex(glassRaisedColor)
	t.GlassRaisedHover = hex(glassRaisedHover)
	t.TextMuted = hex(glassMutedText)
	t.TextFaint = hex(glassFaintText)

	t.Editor = hex(glassContentColor)

	if t.Background == hex(0x000000) {
		t.Background, t.CursorText = t.Editor, t.Editor
		t.buildPalette()
	}

	if terminal < 1 {
		t.Editor = scaleAlpha(t.Editor, terminal)
		t.Background = scaleAlpha(t.Background, terminal)
		t.buildPalette()
	}
}

func (t *Theme) TerminalVeil(opacity float32) {
	t.Background = scaleAlpha(t.Background, opacity)
	t.buildPalette()
}

func scaleAlpha(c color.NRGBA, opacity float32) color.NRGBA {
	c.A = uint8(float32(c.A) * min(max(opacity, 0), 1))
	return c
}
