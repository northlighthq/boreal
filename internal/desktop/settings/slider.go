package settings

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	sliderWidth      = unit.Dp(200)
	sliderValueWidth = unit.Dp(84)
	sliderValueGap   = unit.Dp(12)
)

type sliderSpec struct {
	low, high, step float32
	decimals        int
	suffix          string
}

var (
	percentSlider    = sliderSpec{low: 30, high: 100, step: 1, suffix: " %"}
	fontSizeSlider   = sliderSpec{low: 8, high: 40, step: 1, suffix: " pt"}
	lineHeightSlider = sliderSpec{low: 1, high: 2, step: 0.05, decimals: 2}
	scrollbackSlider = sliderSpec{low: 1000, high: 100000, step: 1000, suffix: " lines"}
)

func (dialog *Dialog) slider(page page, ed *widget.Editor, spec sliderSpec) layout.Widget {
	if dialog.sliders == nil {
		dialog.sliders = map[*widget.Editor]*kit.Slider{}
	}

	state, ok := dialog.sliders[ed]

	if !ok {
		state = &kit.Slider{}
		dialog.sliders[ed] = state
	}

	return func(gtx Context) Dimensions {
		if state.Changed() {
			ed.SetText(strconv.FormatFloat(float64(state.Value), 'f', spec.decimals, 32))
		}

		if value, err := strconv.ParseFloat(ed.Text(), 32); err == nil {
			state.Value = float32(value)
		}

		ui := page.ui

		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Slider(gtx, state, kit.SliderOpts{Min: spec.low, Max: spec.high, Step: spec.step, Width: sliderWidth})
			}),
			layout.Rigid(kit.Gap(sliderValueGap)),
			layout.Rigid(func(gtx Context) Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(sliderValueWidth)
				return ui.Label(gtx, kit.TextStyle{Color: ui.Th.TextMuted, MaxLines: 1}, strconv.FormatFloat(float64(state.Value), 'f', spec.decimals, 32)+spec.suffix)
			}),
		)
	}
}
