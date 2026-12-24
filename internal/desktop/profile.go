package desktop

import (
	"image"

	"gioui.org/op"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/kit"
)

const (
	activityAvatarSize = unit.Dp(24)
	avatarRingSize     = unit.Dp(32)
	signedOutLabel     = "Sign in to sync"
)

func (chrome *chrome) avatarButton(app *App, gtx Context) Dimensions {
	ui := app.kit
	th := app.th()
	width := gtx.Dp(th.RailWidth)
	height := gtx.Dp(th.RailItemHeight)
	size := image.Pt(width, height)

	hovered := ui.Hover(gtx, kit.Key(&chrome.settings, 9), chrome.settings.Hovered())
	row := gtx
	row.Constraints.Min, row.Constraints.Max = size, size
	ui.Row(row, &chrome.settings, kit.RowOpts{Height: th.RailItemHeight, Plain: true}, func(gtx Context) Dimensions { return Dimensions{} })

	if ring := kit.Fade(th.Selection, hovered); ring.A > 0 {
		box := gtx.Dp(avatarRingSize)
		x, y := (width-box)/2, (height-box)/2
		kit.RRect(gtx, image.Rect(x, y, x+box, y+box), box/2, ring)
	}

	px := gtx.Dp(activityAvatarSize)
	offset := op.Offset(image.Pt((width-px)/2, (height-px)/2)).Push(gtx.Ops)
	account, _ := app.vault.SyncAccount()
	chrome.photo.Layout(gtx, account.Picture, app.settings.AvatarSeed, px)
	offset.Pop()

	if !chrome.settings.Hovered() && chrome.tipOff == &chrome.settings {
		chrome.tipOff = nil
	}

	if chrome.settings.Hovered() && chrome.tipOff != &chrome.settings {
		chrome.tooltip(app, gtx, size, app.profileName()+" · Settings", settingsShortcut)
	}

	return Dimensions{Size: size}
}

func (app *App) profileName() string {
	account, signedIn := app.vault.SyncAccount()

	if !signedIn || account.Name == "" {
		return signedOutLabel
	}

	return account.Name
}
