package settings

import (
	"github.com/northlighthq/windgate/internal/common/effect"
	"github.com/northlighthq/windgate/internal/common/kit"
)

func effectLabels() []string {
	out := make([]string, len(effect.Styles))

	for index, style := range effect.Styles {
		out[index] = style.Label
	}

	return out
}

func (dialog *Dialog) effectPreview(ui *kit.Kit, gtx Context) Dimensions {
	if dialog.effectStart.IsZero() || dialog.effectShown != dialog.uploadEffect.Value {
		dialog.effectStart, dialog.effectShown = gtx.Now, dialog.uploadEffect.Value
	}

	return effect.Preview(ui, gtx, effect.Styles[dialog.uploadEffect.Value].ID, gtx.Now.Sub(dialog.effectStart))
}
