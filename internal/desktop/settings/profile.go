package settings

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/avatar"
	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/cloudsync"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/google"
	"github.com/northlighthq/windgate/internal/core/secure"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
	syncconflicts "github.com/northlighthq/windgate/internal/desktop/conflicts"
)

const (
	profileAvatarSize = unit.Dp(64)
	minSyncKey        = vault.MinPassword
	lastSyncLayout    = "Jan 2 at 15:04"
	signInTimeout     = 5 * time.Minute
	networkTimeout    = 60 * time.Second
)

type remoteProbe int

const (
	remoteUnknown remoteProbe = iota
	remoteChecking
	remoteMissing
	remoteFound
)

type accountOutcome struct {
	account   *vault.Account
	remote    []byte
	probed    bool
	result    *cloudsync.Result
	keyChosen bool
	err       error
}

type accountPanel struct {
	photo                    avatar.Photo
	signIn, cancel, signOut  widget.Clickable
	turnOn, syncNow, newSeed widget.Clickable
	review                   widget.Clickable
	syncKey, confirm         widget.Editor
	done                     chan accountOutcome
	stop                     context.CancelFunc
	probe                    remoteProbe
	remote                   []byte
	message                  string
	failed                   bool
}

func (p *accountPanel) init() {
	p.syncKey.SingleLine, p.syncKey.Mask = true, '•'
	p.confirm.SingleLine, p.confirm.Mask = true, '•'
}

func (p *accountPanel) busy() bool {
	return p.done != nil
}

func (p *accountPanel) report(err error, ok string) {
	p.failed = err != nil
	p.message = ok

	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		p.failed, p.message = false, ""
	case errors.Is(err, secure.ErrDecrypt):
		p.message = "That encryption key doesn't match the one used on your other computers."
	case errors.Is(err, google.ErrDenied):
		p.message = "Sign-in was cancelled."
	case errors.Is(err, cloudsync.ErrNewerVersion):
		p.message = "Another computer synced with a newer Windgate. Update this one to keep syncing."
	default:
		p.message = err.Error()
	}
}

func (p *accountPanel) start(a base.Host, timeout time.Duration, job func(ctx context.Context) accountOutcome) {
	ctx, stop := context.WithTimeout(context.Background(), timeout)
	done := make(chan accountOutcome, 1)
	p.done, p.stop = done, stop

	go func() {
		defer a.Invalidate()
		defer stop()
		done <- job(ctx)
	}()
}

func (d *Dialog) updateAccount(a base.Host, gtx C) {
	p := &d.account
	v := a.Vault()
	state := v.Sync()

	select {
	case outcome := <-p.done:
		p.done, p.stop = nil, nil
		d.finishAccount(a, outcome)
	default:
	}

	if state.SignedIn() && !state.Ready() && p.probe == remoteUnknown && !p.busy() {
		d.probeRemote(a, state.Account.Refresh)
	}

	if p.newSeed.Clicked(gtx) {
		d.avatarSeed = config.NewAvatarSeed()
	}

	if p.signIn.Clicked(gtx) && !p.busy() {
		p.report(nil, "")
		p.start(a, signInTimeout, func(ctx context.Context) accountOutcome {
			refresh, err := google.SignIn(ctx, a.OpenURL)

			if err != nil {
				return accountOutcome{err: err}
			}

			account, err := google.FetchAccount(ctx, refresh)

			if err != nil {
				return accountOutcome{err: err}
			}

			return accountOutcome{account: &account, err: v.SetSync(vault.SyncState{Account: &account})}
		})
	}

	if p.cancel.Clicked(gtx) && p.stop != nil {
		p.stop()
	}

	if p.signOut.Clicked(gtx) && !p.busy() {
		p.probe, p.remote = remoteUnknown, nil
		a.CloudSync().Reset()
		p.report(v.SetSync(vault.SyncState{}), "Signed out. Your hosts stay on this computer.")
	}

	if p.turnOn.Clicked(gtx) && !p.busy() {
		d.turnOnSync(a, state)
	}

	if p.syncNow.Clicked(gtx) && !p.busy() && state.Ready() {
		p.report(nil, "")
		d.runSync(a)
	}
}

func (d *Dialog) finishAccount(a base.Host, outcome accountOutcome) {
	p := &d.account
	p.report(outcome.err, "")

	if outcome.probed && outcome.err == nil {
		p.remote = outcome.remote
		p.probe = remoteMissing

		if outcome.remote != nil {
			p.probe = remoteFound
		}
	}

	if outcome.probed && outcome.err != nil {
		p.probe = remoteUnknown
	}

	if outcome.account != nil && outcome.err == nil {
		p.probe = remoteUnknown
	}

	if outcome.result == nil || outcome.err != nil {
		return
	}

	p.syncKey.SetText("")
	p.confirm.SetText("")

	if len(outcome.result.Conflicts) == 0 {
		p.message = "Everything is in sync."
	}
}

func (d *Dialog) probeRemote(a base.Host, refresh string) {
	p := &d.account
	p.probe = remoteChecking
	p.start(a, networkTimeout, func(ctx context.Context) accountOutcome {
		raw, err := google.NewDrive(ctx, refresh).Load(ctx)

		if errors.Is(err, cloudsync.ErrNoFile) {
			return accountOutcome{probed: true}
		}

		return accountOutcome{probed: true, remote: raw, err: err}
	})
}

func (d *Dialog) turnOnSync(a base.Host, state vault.SyncState) {
	p := &d.account
	secret := p.syncKey.Text()
	joining := p.probe == remoteFound

	switch {
	case len([]rune(secret)) < minSyncKey:
		p.report(fmt.Errorf("the encryption key must be at least %d characters long", minSyncKey), "")
		return
	case !joining && secret != p.confirm.Text():
		p.report(errors.New("the keys don't match"), "")
		return
	}

	p.report(nil, "")
	remote := p.remote
	p.start(a, networkTimeout, func(ctx context.Context) accountOutcome {
		key, err := chooseKey(remote, secret, joining)

		if err != nil {
			return accountOutcome{err: err}
		}

		state.KDF, state.Secret = key.KDF, key.Secret

		if err := a.Vault().SetSync(state); err != nil {
			return accountOutcome{err: err}
		}

		result, err := a.CloudSync().Now(ctx)
		return accountOutcome{result: &result, err: err}
	})
}

func chooseKey(remote []byte, secret string, joining bool) (cloudsync.Key, error) {
	if joining {
		return cloudsync.KeyFor(remote, secret)
	}

	return cloudsync.NewKey(secret)
}

func (d *Dialog) runSync(a base.Host) {
	d.account.start(a, networkTimeout, func(ctx context.Context) accountOutcome {
		result, err := a.CloudSync().Now(ctx)
		return accountOutcome{result: &result, err: err}
	})
}

func (d *Dialog) profilePage(a base.Host, p page) []layout.FlexChild {
	state := a.Vault().Sync()
	children := []layout.FlexChild{
		p.header(settingsPages[pageProfile].title),
		p.group("", p.block(func(gtx C) D { return d.accountCard(a, state, gtx) })),
	}

	switch {
	case state.Ready():
		children = append(children, p.group("Sync", d.syncRows(a, state, p)...))
	case state.SignedIn():
		children = append(children, p.group("Encryption key", d.keyRows(p)...))
	}

	return children
}

func (d *Dialog) accountCard(a base.Host, state vault.SyncState, gtx C) D {
	k := a.Kit()
	th := k.Th
	panel := &d.account
	title, subtitle := "Sign in to sync", "Keep your hosts, keys and snippets on every computer. End-to-end encrypted: only you can read them."
	var picture []byte

	if state.SignedIn() {
		title, subtitle, picture = state.Account.Name, state.Account.Email, state.Account.Picture
	}

	text := layout.Flexed(1, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Size: th.TextSizeLarge, Weight: font.SemiBold, MaxLines: 1}, title)
			}),
			layout.Rigid(kit.Gap(4)),
			layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Color: th.TextMuted, MaxLines: 2}, subtitle) }),
		)
	})

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return d.accountAvatar(gtx, picture, state.SignedIn()) }),
				layout.Rigid(kit.Gap(16)),
				text,
				layout.Rigid(kit.Gap(16)),
				layout.Rigid(func(gtx C) D { return d.accountAction(k, state, gtx) }),
			)
		}),
		layout.Rigid(func(gtx C) D { return d.accountMessage(k, gtx, panel) }),
	)
}

func (d *Dialog) accountAvatar(gtx C, picture []byte, signedIn bool) D {
	panel := &d.account
	size := gtx.Dp(profileAvatarSize)

	if signedIn {
		return panel.photo.Layout(gtx, picture, d.avatarSeed, size)
	}

	return panel.newSeed.Layout(gtx, func(gtx C) D { return avatar.Layout(gtx, d.avatarSeed, size) })
}

func (d *Dialog) accountAction(k *kit.Kit, state vault.SyncState, gtx C) D {
	panel := &d.account

	switch {
	case state.SignedIn():
		return k.Button(gtx, &panel.signOut, kit.Secondary, nil, "Sign out")
	case panel.busy():
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return k.Label(gtx, kit.TextStyle{Color: k.Th.TextMuted}, "Waiting for your browser…")
			}),
			layout.Rigid(kit.Gap(12)),
			layout.Rigid(func(gtx C) D { return k.Button(gtx, &panel.cancel, kit.Secondary, nil, "Cancel") }),
		)
	case !google.Configured():
		return k.Label(gtx, kit.TextStyle{Color: k.Th.TextMuted}, "Sign-in isn't available in this build.")
	default:
		return k.Button(gtx, &panel.signIn, kit.Primary, icons.Google, "Continue with Google")
	}
}

func (d *Dialog) accountMessage(k *kit.Kit, gtx C, panel *accountPanel) D {
	if panel.message == "" {
		return D{}
	}

	color := k.Th.TextMuted

	if panel.failed {
		color = k.Th.Danger
	}

	return layout.Inset{Top: unit.Dp(12)}.Layout(gtx, func(gtx C) D {
		return k.Label(gtx, kit.TextStyle{Color: color}, panel.message)
	})
}

func (d *Dialog) keyRows(p page) []layout.Widget {
	k := p.k
	panel := &d.account

	field := func(editor *widget.Editor, hint string) layout.Widget {
		return p.width(wideField, func(gtx C) D { return k.Field(gtx, editor, kit.FieldOpts{Icon: icons.Lock, Hint: hint}) })
	}

	switch panel.probe {
	case remoteUnknown, remoteChecking:
		return []layout.Widget{p.note("Checking your account…", k.Th.TextMuted)}
	case remoteFound:
		return []layout.Widget{
			p.item("Encryption key", "Enter the key you chose on your other computer.", field(&panel.syncKey, "Encryption key")),
			d.keyButton(p, "Unlock and sync"),
		}
	}

	return []layout.Widget{
		p.note("Everything is encrypted on this computer before it's uploaded, so Google only ever stores sealed data. Pick a key only you know: Windgate can't recover it.", k.Th.TextMuted),
		p.item("Encryption key", fmt.Sprintf("At least %d characters. You'll enter it once on each computer.", minSyncKey), field(&panel.syncKey, "Encryption key")),
		p.item("Repeat it", "", field(&panel.confirm, "Encryption key again")),
		d.keyButton(p, "Turn on sync"),
	}
}

func (d *Dialog) keyButton(p page, label string) layout.Widget {
	panel := &d.account

	if panel.busy() {
		label = "Encrypting…"
	}

	return p.block(func(gtx C) D { return p.k.Button(gtx, &panel.turnOn, kit.Primary, icons.Lock, label) })
}

func (d *Dialog) syncRows(a base.Host, state vault.SyncState, p page) []layout.Widget {
	k := p.k
	panel := &d.account
	cloud := a.CloudSync().Status()
	status := "Not synced yet."

	if !state.LastSync.IsZero() {
		status = "Last synced " + state.LastSync.Local().Format(lastSyncLayout) + "."
	}

	if panel.busy() || cloud.Running {
		status = "Syncing…"
	}

	conflicts := cloud.Conflicts

	rows := []layout.Widget{
		p.item("Google Drive", status+" Syncs on its own when something changes. Stored end-to-end encrypted in a private app folder.", func(gtx C) D {
			return k.Button(gtx, &panel.syncNow, kit.Secondary, icons.Refresh, "Sync now")
		}),
	}

	if cloud.Err != nil && !panel.busy() {
		rows = append(rows, p.note("The last automatic sync failed: "+cloud.Err.Error(), k.Th.Danger))
	}

	if len(conflicts) > 0 {
		summary := fmt.Sprintf("%d items changed both here and on %s. Nothing is uploaded until you pick which version to keep.", len(conflicts), conflicts[0].Device)
		rows = append(rows, p.itemColor("Needs your review", summary, k.Th.Warning, func(gtx C) D {
			if panel.review.Clicked(gtx) {
				a.Open(syncconflicts.New(a, conflicts))
			}

			return k.Button(gtx, &panel.review, kit.Primary, nil, "Review")
		}))
	}

	return rows
}
