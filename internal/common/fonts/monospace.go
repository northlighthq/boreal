package fonts

import (
	"encoding/binary"

	"github.com/go-text/typesetting/font/opentype"
)

const (
	fixedPitchAt    = 12
	metricsCountAt  = 34
	metricSize      = 4
	advanceVariance = 8
)

func maybeMonospace(loader *opentype.Loader) bool {
	post, err := loader.RawTable(opentype.MustNewTag("post"))

	if err == nil && len(post) >= fixedPitchAt+4 && binary.BigEndian.Uint32(post[fixedPitchAt:]) != 0 {
		return true
	}

	header, err := loader.RawTable(opentype.MustNewTag("hhea"))

	if err != nil || len(header) < metricsCountAt+2 {
		return false
	}

	metrics, err := loader.RawTable(opentype.MustNewTag("hmtx"))

	if err != nil {
		return false
	}

	count := min(int(binary.BigEndian.Uint16(header[metricsCountAt:])), len(metrics)/metricSize)
	narrowest, widest := 0, 0

	for glyph := 1; glyph < count; glyph++ {
		advance := int(binary.BigEndian.Uint16(metrics[glyph*metricSize:]))

		if advance == 0 {
			continue
		}

		if narrowest == 0 {
			narrowest, widest = advance, advance
		}

		narrowest, widest = min(narrowest, advance), max(widest, advance)

		if widest-narrowest > widest/advanceVariance {
			return false
		}
	}

	return true
}
