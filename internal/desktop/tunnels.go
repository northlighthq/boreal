package desktop

import (
	"slices"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/format"
	"github.com/northlighthq/windgate/internal/core/sshx"
)

const trafficEvery = time.Second

type trafficRate struct {
	hostID string
	at     time.Time
	last   sshx.Traffic
	up     int64
	down   int64
}

func (app *App) autoTunnels(hostID string, client *sshx.Client) {
	if hostID == "" {
		return
	}

	dropped := app.tunnels.TakeDropped(hostID)

	for _, forward := range app.vault.Snapshot().Forwards {
		switch {
		case forward.HostID != hostID:
		case forward.OnStart:
			app.tunnels.StartOn(forward, client)
		case slices.Contains(dropped, forward.ID):
			app.tunnels.Start(forward)
		}
	}
}

func (app *App) tunnelTail(gtx Context, hostID string) layout.Widget {
	count, traffic := app.tunnels.Traffic(hostID)

	if count == 0 {
		return nil
	}

	rate := &app.rate

	if rate.hostID != hostID || gtx.Now.Sub(rate.at) > 3*trafficEvery {
		*rate = trafficRate{hostID: hostID, at: gtx.Now, last: traffic}
	}

	if dt := gtx.Now.Sub(rate.at); dt >= trafficEvery {
		rate.up = int64(float64(max(traffic.Up-rate.last.Up, 0)) / dt.Seconds())
		rate.down = int64(float64(max(traffic.Down-rate.last.Down, 0)) / dt.Seconds())
		rate.at, rate.last = gtx.Now, traffic
	}

	gtx.Execute(op.InvalidateCmd{At: rate.at.Add(trafficEvery)})
	ui := app.kit
	th := app.th()
	label := plural(count, "tunnel") + " · " + plural(traffic.Conns, "connection") + " · ↑ " + format.Size(rate.up) + "/s ↓ " + format.Size(rate.down) + "/s"

	return func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return icons.ArrowsOutline.Layout(gtx, 14, th.TextMuted) }),
			layout.Rigid(kit.Gap(6)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextMuted, MaxLines: 1}, label)
			}),
		)
	}
}

func plural(count int, word string) string {
	if count == 1 {
		return "1 " + word
	}

	return strconv.Itoa(count) + " " + word + "s"
}
