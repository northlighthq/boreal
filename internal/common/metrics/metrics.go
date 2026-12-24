package metrics

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/format"
	"github.com/northlighthq/windgate/internal/core/sshx"
)

type (
	Context    = layout.Context
	Dimensions = layout.Dimensions
)

const Height = unit.Dp(30)

type Bar struct {
	Lead  layout.Widget
	Tail  layout.Widget
	hover []widget.Clickable
}

func (bar *Bar) Items() int {
	return len(bar.hover)
}

func (bar *Bar) Layout(gtx Context, ui *kit.Kit, stats sshx.Stats, hist History, have bool, err error) Dimensions {
	th := ui.Th
	height := gtx.Dp(Height)
	size := image.Pt(gtx.Constraints.Max.X, height)
	kit.Rect(gtx, image.Rectangle{Max: size}, kit.Lerp(th.Editor, th.Window, 0.45))
	muted := kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}

	var children []layout.FlexChild

	if bar.Lead != nil {
		children = append(children, layout.Rigid(bar.Lead), layout.Rigid(kit.Gap(12)))
	}

	switch {
	case have:
		ms := serverMetrics(th, stats, hist)

		if len(bar.hover) < len(ms) {
			bar.hover = make([]widget.Clickable, len(ms))
		}

		for index, metric := range ms {
			children = append(children, layout.Rigid(func(gtx Context) Dimensions { return bar.item(gtx, ui, &bar.hover[index], metric) }))
		}
	case err == sshx.ErrNoStats:
		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, muted, "No metrics (not a Linux server)") }))
	default:
		children = append(children, layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, muted, "Reading metrics…") }))
	}

	if bar.Tail != nil {
		children = append(children, layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)} }), layout.Rigid(bar.Tail))
	}

	gtx.Constraints = layout.Exact(size)
	layout.Inset{Left: 10, Right: 14}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min.Y = height
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})

	return Dimensions{Size: size}
}

type metric struct {
	icon   *icons.Icon
	frac   float64
	value  string
	title  string
	detail []string
	chart  []series
	top    float64
}

func serverMetrics(th *theme.Theme, stats sshx.Stats, hist History) []metric {
	pct := func(fraction float64) string { return fmt.Sprintf("%.0f%%", fraction*100) }
	size := func(count uint64) string { return format.Size(int64(count)) }

	cpu := metric{icon: icons.CPU, frac: max(stats.CPU, 0), value: "…", title: "CPU"}

	if stats.CPU >= 0 {
		cpu.value = pct(stats.CPU)
	}

	cpu.chart, cpu.top = []series{{values: hist.CPU, color: level(th, cpu.frac), fill: true}}, 1

	cpu.detail = []string{
		fmt.Sprintf("%s in use · %d cores", cpu.value, stats.Cores),
		fmt.Sprintf("Load %.2f / %.2f / %.2f (1, 5, 15 min)", stats.Load1, stats.Load5, stats.Load15),
	}

	memFrac := ratio(stats.MemUsed, stats.MemTotal)
	mem := metric{icon: icons.Memory, frac: memFrac, value: size(stats.MemUsed) + " / " + size(stats.MemTotal), title: "Memory",
		detail: []string{
			fmt.Sprintf("%s used of %s (%s)", size(stats.MemUsed), size(stats.MemTotal), pct(memFrac)),
			size(stats.MemTotal-stats.MemUsed) + " available",
		}}

	mem.chart, mem.top = []series{{values: hist.Mem, color: level(th, memFrac), fill: true}}, 1

	if stats.SwapTotal > 0 {
		mem.detail = append(mem.detail, fmt.Sprintf("Swap %s / %s", size(stats.SwapUsed), size(stats.SwapTotal)))
	}

	diskFrac := ratio(stats.DiskUsed, stats.DiskTotal)
	disk := metric{icon: icons.Disk, frac: diskFrac, value: pct(diskFrac), title: "Disk (/)",
		detail: []string{
			fmt.Sprintf("%s used of %s", size(stats.DiskUsed), size(stats.DiskTotal)),
			size(stats.DiskAvail) + " free",
		}}

	disk.chart, disk.top = []series{{values: hist.Disk, color: level(th, diskFrac), fill: true}}, 1

	out := []metric{cpu, mem, disk}

	if stats.RxRate >= 0 {
		out = append(out, metric{icon: icons.TransferOutline, frac: -1, title: "Network",
			value: "↓ " + format.Size(int64(stats.RxRate)) + "/s  ↑ " + format.Size(int64(stats.TxRate)) + "/s",
			detail: []string{
				"Received " + size(stats.RxTotal) + " since boot",
				"Sent " + size(stats.TxTotal) + " since boot",
			},
			chart: []series{
				{values: hist.Rx, color: netColor(th), fill: true},
				{values: hist.Tx, color: kit.Fade(th.TextMuted, 0.9)},
			},
			top: max(peak(hist.Rx, hist.Tx)*1.15, 1024),
		})
	}

	out = append(out,
		metric{icon: icons.Gauge, frac: -1, value: fmt.Sprintf("%.2f", stats.Load1), title: "Load average",
			detail: []string{
				fmt.Sprintf("%.2f · %.2f · %.2f", stats.Load1, stats.Load5, stats.Load15),
				"Last 1, 5 and 15 minutes",
			}},
		metric{icon: icons.Clock, frac: -1, value: format.Uptime(stats.Uptime), title: "Uptime",
			detail: osLines(stats)},
	)
	return out
}

func osLines(stats sshx.Stats) []string {
	var labels []string
	since := time.Now().Add(-stats.Uptime)
	labels = append(labels, "Up since "+since.Format("Jan 2, 15:04"))

	if stats.OS != "" {
		labels = append(labels, stats.OS)
	}

	if stats.Kernel != "" {
		labels = append(labels, stats.Kernel)
	}

	if stats.Hostname != "" {
		labels = append(labels, "Host "+stats.Hostname)
	}

	return labels
}

func (bar *Bar) item(gtx Context, ui *kit.Kit, hover *widget.Clickable, metric metric) Dimensions {
	th := ui.Th
	value := kit.TextStyle{Size: th.TextSizeSmall, Color: th.Text}

	dims := hover.Layout(gtx, func(gtx Context) Dimensions {
		hv := ui.Hover(gtx, kit.Key(hover, 0), hover.Hovered())
		return layout.Inset{Left: 6, Right: 10}.Layout(gtx, func(gtx Context) Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(Height)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					return metric.icon.Layout(gtx, 14, kit.Lerp(iconColor(th, metric), th.Text, hv))
				}),
				layout.Rigid(kit.Gap(6)),
				layout.Rigid(func(gtx Context) Dimensions {
					if metric.frac < 0 {
						return Dimensions{}
					}

					return layout.Inset{Right: 6}.Layout(gtx, func(gtx Context) Dimensions { return miniBar(gtx, ui, metric.frac) })
				}),
				layout.Rigid(func(gtx Context) Dimensions { return ui.Label(gtx, value, metric.value) }),
			)
		})
	})

	if hover.Hovered() {
		rec := op.Record(gtx.Ops)
		card := op.Record(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(320), gtx.Dp(400))}
		cd := layout.UniformInset(10).Layout(cg, func(gtx Context) Dimensions {
			gtx.Constraints.Min = image.Point{}
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Weight: font.SemiBold}, metric.title)
				}),
				layout.Rigid(kit.Gap(4)),
			}

			if len(metric.chart) > 0 && len(metric.chart[0].values) >= 2 {
				rows = append(rows,
					layout.Rigid(kit.Gap(4)),
					layout.Rigid(func(gtx Context) Dimensions {
						size := image.Pt(gtx.Dp(260), gtx.Dp(64))
						kit.RRect(gtx, image.Rectangle{Max: size}, gtx.Dp(th.RadiusSmall), kit.Fade(th.Text, 0.04))
						return chart(gtx, size, metric.top, metric.chart...)
					}),
					layout.Rigid(kit.Gap(8)),
				)
			}

			for _, line := range metric.detail {
				rows = append(rows, layout.Rigid(func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted}, line)
				}))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
		body := card.Stop()
		off := op.Offset(image.Pt(0, -cd.Size.Y-gtx.Dp(6))).Push(gtx.Ops)
		ui.SurfaceRect(gtx, image.Rectangle{Max: cd.Size}, gtx.Dp(th.RadiusSmall), th.Popup, true)
		body.Add(gtx.Ops)
		off.Pop()
		op.Defer(gtx.Ops, rec.Stop())
	}

	return dims
}

func miniBar(gtx Context, ui *kit.Kit, frac float64) Dimensions {
	th := ui.Th
	width, height := gtx.Dp(38), gtx.Dp(5)
	area := image.Rect(0, 0, width, height)
	kit.RRect(gtx, area, height/2, kit.Fade(th.Text, 0.12))
	fill := level(th, frac)

	if fw := int(float64(width) * min(max(frac, 0), 1)); fw > 0 {
		kit.RRect(gtx, image.Rect(0, 0, max(fw, height), height), height/2, color.NRGBA(fill))
	}

	return Dimensions{Size: image.Pt(width, height)}
}

func ratio(first, second uint64) float64 {
	if second == 0 {
		return 0
	}

	return float64(first) / float64(second)
}
