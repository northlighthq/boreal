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
	t.Popup = hex(0x161616)
	t.Scrim = alpha(hex(0x000000), 0xb8)
	t.Chrome = midnightChrome
}

const (
	dockedBorder    = 0.10
	dockedDivider   = 0.07
	dockedField     = 0.045
	dockedFieldLine = 0.15
	dockedHover     = 0.05
	dockedPressed   = 0.08
	dockedSelection = 0.10
	dockedInactive  = 0.07
	dockedPopup     = 0.06
	dockedTermPick  = 0.30
)

func refineDocked(t *Theme, sp spec) {
	frame, editor := hex(sp.surface), hex(sp.canvas)

	if !sp.dark {
		frame, editor = hex(sp.canvas), hex(sp.surface)
	}

	ink := t.Text
	tone := func(share float32) color.NRGBA { return Mix(frame, ink, share) }

	t.Window, t.Panel, t.Frame = frame, frame, frame
	t.Editor, t.Background, t.CursorText = editor, editor, editor
	t.Border = tone(dockedBorder)
	t.Divider = tone(dockedDivider)
	t.Field = tone(dockedField)
	t.FieldLine = tone(dockedFieldLine)
	t.Hover = tone(dockedHover)
	t.Pressed = tone(dockedPressed)
	t.Selection = tone(dockedSelection)
	t.Inactive = tone(dockedInactive)
	t.Popup = tone(dockedPopup)
	t.FramePanel, t.FrameHover, t.FrameBorder = t.Field, t.Hover, t.Border
	t.TermSelect = Mix(editor, t.Accent, dockedTermPick)

	if sp.dark {
		t.OnAccent = editor
	}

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

	glassLineShare        = 0.20
	glassDividerShare     = 0.13
	glassRaisedShare      = 0.14
	glassRaisedHoverShare = 0.20
	glassTextLift         = 0.25
	glassContentShare     = 0.07

	glassLightLineShare    = 0.16
	glassLightDividerShare = 0.10
	glassLightRaisedShare  = 0.6
	glassLightHoverShare   = 0.06
	glassLightHoverVeil    = 0x0f
	glassLightPressedVeil  = 0x1a
	glassLightSelectVeil   = 0x16
)

type glassTones struct {
	veil         color.NRGBA
	fieldLine    color.NRGBA
	divider      color.NRGBA
	raised       color.NRGBA
	raisedHover  color.NRGBA
	muted, faint color.NRGBA
	content      color.NRGBA
}

func (t *Theme) glassTones() glassTones {
	if t.Name == Midnight {
		return glassTones{
			veil:        hex(0x000000),
			fieldLine:   hex(glassFieldLine),
			divider:     hex(glassDividerColor),
			raised:      hex(glassRaisedColor),
			raisedHover: hex(glassRaisedHover),
			muted:       hex(glassMutedText),
			faint:       hex(glassFaintText),
			content:     hex(glassContentColor),
		}
	}

	frame := t.Window

	if !t.Dark {
		white := hex(0xffffff)

		return glassTones{
			veil:        white,
			fieldLine:   Mix(frame, t.Text, glassLightLineShare),
			divider:     Mix(frame, t.Text, glassLightDividerShare),
			raised:      Mix(t.Editor, white, glassLightRaisedShare),
			raisedHover: Mix(frame, t.Text, glassLightHoverShare),
			muted:       t.TextMuted,
			faint:       t.TextFaint,
			content:     t.Editor,
		}
	}

	veil := hex(0x000000)

	return glassTones{
		veil:        veil,
		fieldLine:   Mix(frame, t.Text, glassLineShare),
		divider:     Mix(frame, t.Text, glassDividerShare),
		raised:      Mix(frame, t.Text, glassRaisedShare),
		raisedHover: Mix(frame, t.Text, glassRaisedHoverShare),
		muted:       Mix(t.TextMuted, t.Text, glassTextLift),
		faint:       Mix(t.TextFaint, t.Text, glassTextLift),
		content:     Mix(t.Editor, t.Text, glassContentShare),
	}
}

func (t *Theme) Translucent(frame, terminal float32) {
	tones := t.glassTones()
	themeTerminal := t.Background == t.Editor
	t.Window = scaleAlpha(t.Window, frame)
	t.Frame = scaleAlpha(t.Frame, frame)
	t.Panel = color.NRGBA{}
	t.Field = alpha(tones.veil, glassFieldVeil)
	t.FieldLine = tones.fieldLine
	t.Hover = alpha(tones.veil, glassHoverVeil)
	t.Pressed = alpha(tones.veil, glassPressedVeil)
	t.Selection = alpha(tones.veil, glassSelectVeil)
	t.Inactive = t.Selection

	if !t.Dark {
		shade := hex(0x000000)
		t.Hover = alpha(shade, glassLightHoverVeil)
		t.Pressed = alpha(shade, glassLightPressedVeil)
		t.Selection = alpha(shade, glassLightSelectVeil)
		t.Inactive = t.Selection
	}

	t.Divider = tones.divider
	t.Chrome.Glass = true
	t.GlassRaised = tones.raised
	t.GlassRaisedHover = tones.raisedHover
	t.TextMuted = tones.muted
	t.TextFaint = tones.faint

	t.Editor = tones.content

	if themeTerminal {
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
