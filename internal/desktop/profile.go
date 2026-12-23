package desktop

import (
	"image"

	"gioui.org/op"
	"gioui.org/unit"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/settings"
)

const (
	activityAvatarSize = unit.Dp(24)
	avatarRingSize     = unit.Dp(32)
	signedOutLabel     = "Sign in to sync"
)

func (c *chrome) avatarButton(a *App, gtx C) D {
	k := a.kit
	th := a.th()
	width := gtx.Dp(th.RailWidth)
	height := gtx.Dp(th.RailItemHeight)
	size := image.Pt(width, height)

	hovered := k.Hover(gtx, kit.Key(&c.profile, 9), c.profile.Hovered())
	row := gtx
	row.Constraints.Min, row.Constraints.Max = size, size
	k.Row(row, &c.profile, kit.RowOpts{Height: th.RailItemHeight, Plain: true}, func(gtx C) D { return D{} })

	if ring := kit.Fade(th.Selection, hovered); ring.A > 0 {
		box := gtx.Dp(avatarRingSize)
		x, y := (width-box)/2, (height-box)/2
		kit.RRect(gtx, image.Rect(x, y, x+box, y+box), box/2, ring)
	}

	px := gtx.Dp(activityAvatarSize)
	offset := op.Offset(image.Pt((width-px)/2, (height-px)/2)).Push(gtx.Ops)
	account, _ := a.vault.SyncAccount()
	c.photo.Layout(gtx, account.Picture, a.settings.AvatarSeed, px)
	offset.Pop()

	if !c.profile.Hovered() && c.tipOff == &c.profile {
		c.tipOff = nil
	}

	if c.profile.Hovered() && c.tipOff != &c.profile {
		c.tooltip(a, gtx, size, a.profileName(), "")
	}

	return D{Size: size}
}

func (a *App) profileName() string {
	account, signedIn := a.vault.SyncAccount()

	if !signedIn || account.Name == "" {
		return signedOutLabel
	}

	return account.Name
}

func (a *App) OpenProfile() {
	a.OpenSettings()
	a.settingsTab.page.SetPage(settings.ProfilePage)
}
