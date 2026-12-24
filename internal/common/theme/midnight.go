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

func refineMidnight(colors *Theme) {
	colors.Window = hex(0x0a0a0a)
	colors.Panel = hex(0x0a0a0a)
	colors.Editor = hex(0x000000)
	colors.Background = hex(0x000000)
	colors.Border = hex(0x232323)
	colors.Divider = hex(0x1c1c1c)
	colors.Field = hex(0x141414)
	colors.FieldLine = hex(0x2a2a2a)
	colors.Hover = hex(0x161616)
	colors.Pressed = hex(0x1d1d1d)
	colors.Selection = hex(0x1f1f1f)
	colors.Inactive = hex(0x1a1a1a)
	colors.TextFaint = hex(0x5e5e5e)
	colors.Popup = hex(0x161616)
	colors.Scrim = alpha(hex(0x000000), 0xb8)
	colors.Chrome = midnightChrome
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

func refineDocked(colors *Theme, sp spec) {
	frame, editor := hex(sp.surface), hex(sp.canvas)

	if !sp.dark {
		frame, editor = hex(sp.canvas), hex(sp.surface)
	}

	ink := colors.Text
	tone := func(share float32) color.NRGBA { return Mix(frame, ink, share) }

	colors.Window, colors.Panel, colors.Frame = frame, frame, frame
	colors.Editor, colors.Background, colors.CursorText = editor, editor, editor
	colors.Border = tone(dockedBorder)
	colors.Divider = tone(dockedDivider)
	colors.Field = tone(dockedField)
	colors.FieldLine = tone(dockedFieldLine)
	colors.Hover = tone(dockedHover)
	colors.Pressed = tone(dockedPressed)
	colors.Selection = tone(dockedSelection)
	colors.Inactive = tone(dockedInactive)
	colors.Popup = tone(dockedPopup)
	colors.FramePanel, colors.FrameHover, colors.FrameBorder = colors.Field, colors.Hover, colors.Border
	colors.TermSelect = Mix(editor, colors.Accent, dockedTermPick)

	if sp.dark {
		colors.OnAccent = editor
	}

	colors.Chrome = midnightChrome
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

func (colors *Theme) glassTones() glassTones {
	if colors.Name == Midnight {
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

	frame := colors.Window

	if !colors.Dark {
		white := hex(0xffffff)

		return glassTones{
			veil:        white,
			fieldLine:   Mix(frame, colors.Text, glassLightLineShare),
			divider:     Mix(frame, colors.Text, glassLightDividerShare),
			raised:      Mix(colors.Editor, white, glassLightRaisedShare),
			raisedHover: Mix(frame, colors.Text, glassLightHoverShare),
			muted:       colors.TextMuted,
			faint:       colors.TextFaint,
			content:     colors.Editor,
		}
	}

	veil := hex(0x000000)

	return glassTones{
		veil:        veil,
		fieldLine:   Mix(frame, colors.Text, glassLineShare),
		divider:     Mix(frame, colors.Text, glassDividerShare),
		raised:      Mix(frame, colors.Text, glassRaisedShare),
		raisedHover: Mix(frame, colors.Text, glassRaisedHoverShare),
		muted:       Mix(colors.TextMuted, colors.Text, glassTextLift),
		faint:       Mix(colors.TextFaint, colors.Text, glassTextLift),
		content:     Mix(frame, colors.Text, glassContentShare),
	}
}

func (colors *Theme) Translucent(frame, terminal float32) {
	tones := colors.glassTones()
	themeTerminal := colors.Background == colors.Editor
	colors.Window = scaleAlpha(colors.Window, frame)
	colors.Frame = scaleAlpha(colors.Frame, frame)
	colors.Panel = color.NRGBA{}
	colors.Field = alpha(tones.veil, glassFieldVeil)
	colors.FieldLine = tones.fieldLine
	colors.Hover = alpha(tones.veil, glassHoverVeil)
	colors.Pressed = alpha(tones.veil, glassPressedVeil)
	colors.Selection = alpha(tones.veil, glassSelectVeil)
	colors.Inactive = colors.Selection

	if !colors.Dark {
		shade := hex(0x000000)
		colors.Hover = alpha(shade, glassLightHoverVeil)
		colors.Pressed = alpha(shade, glassLightPressedVeil)
		colors.Selection = alpha(shade, glassLightSelectVeil)
		colors.Inactive = colors.Selection
	}

	colors.Divider = tones.divider
	colors.Chrome.Glass = true
	colors.GlassRaised = tones.raised
	colors.GlassRaisedHover = tones.raisedHover
	colors.TextMuted = tones.muted
	colors.TextFaint = tones.faint

	colors.Editor = tones.content

	if themeTerminal {
		colors.Background, colors.CursorText = colors.Editor, colors.Editor
		colors.buildPalette()
	}

	if terminal < 1 {
		colors.Editor = scaleAlpha(colors.Editor, terminal)
		colors.Background = scaleAlpha(colors.Background, terminal)
		colors.buildPalette()
	}
}

func (colors *Theme) TerminalVeil(opacity float32) {
	colors.Background = scaleAlpha(colors.Background, opacity)
	colors.buildPalette()
}

func scaleAlpha(tint color.NRGBA, opacity float32) color.NRGBA {
	tint.A = uint8(float32(tint.A) * min(max(opacity, 0), 1))
	return tint
}
