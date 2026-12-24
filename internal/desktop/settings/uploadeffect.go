package settings

import (
	"github.com/northlighthq/windgate/internal/common/effect"
	"github.com/northlighthq/windgate/internal/common/kit"
)

func effectLabels() []string {
	out := make([]string, len(effect.Styles))

	for i, style := range effect.Styles {
		out[i] = style.Label
	}

	return out
}

func (d *Dialog) effectPreview(k *kit.Kit, gtx C) D {
	if d.effectStart.IsZero() || d.effectShown != d.uploadEffect.Value {
		d.effectStart, d.effectShown = gtx.Now, d.uploadEffect.Value
	}

	return effect.Preview(k, gtx, effect.Styles[d.uploadEffect.Value].ID, gtx.Now.Sub(d.effectStart))
}
