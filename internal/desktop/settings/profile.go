package settings

import (
	"context"
	"errors"
	"fmt"
	"time"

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
	account *vault.Account
	remote  []byte
	probed  bool
	result  *cloudsync.Result
	err     error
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

func (accountPanel *accountPanel) init() {
	accountPanel.syncKey.SingleLine, accountPanel.syncKey.Mask = true, '•'
	accountPanel.confirm.SingleLine, accountPanel.confirm.Mask = true, '•'
}

func (accountPanel *accountPanel) busy() bool {
	return accountPanel.done != nil
}

func (accountPanel *accountPanel) report(err error, ok string) {
	accountPanel.failed = err != nil
	accountPanel.message = ok

	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		accountPanel.failed, accountPanel.message = false, ""
	case errors.Is(err, secure.ErrDecrypt):
		accountPanel.message = "That encryption key doesn't match the one used on your other computers."
	case errors.Is(err, google.ErrDenied):
		accountPanel.message = "Sign-in was cancelled."
	case errors.Is(err, cloudsync.ErrNewerVersion):
		accountPanel.message = "Another computer synced with a newer Windgate. Update this one to keep syncing."
	default:
		accountPanel.message = err.Error()
	}
}

func (accountPanel *accountPanel) start(app base.Host, timeout time.Duration, job func(ctx context.Context) accountOutcome) {
	ctx, stop := context.WithTimeout(context.Background(), timeout)
	done := make(chan accountOutcome, 1)
	accountPanel.done, accountPanel.stop = done, stop

	go func() {
		defer app.Invalidate()
		defer stop()
		done <- job(ctx)
	}()
}

func (dialog *Dialog) updateAccount(app base.Host, gtx Context) {
	accountPanel := &dialog.account
	store := app.Vault()
	state := store.Sync()

	select {
	case outcome := <-accountPanel.done:
		accountPanel.done, accountPanel.stop = nil, nil
		dialog.finishAccount(app, outcome)
	default:
	}

	if state.SignedIn() && !state.Ready() && accountPanel.probe == remoteUnknown && !accountPanel.busy() {
		dialog.probeRemote(app, state.Account.Refresh)
	}

	if accountPanel.newSeed.Clicked(gtx) {
		dialog.avatarSeed = config.NewAvatarSeed()
	}

	if accountPanel.signIn.Clicked(gtx) && !accountPanel.busy() {
		accountPanel.report(nil, "")
		accountPanel.start(app, signInTimeout, func(ctx context.Context) accountOutcome {
			refresh, err := google.SignIn(ctx, app.OpenURL)

			if err != nil {
				return accountOutcome{err: err}
			}

			account, err := google.FetchAccount(ctx, refresh)

			if err != nil {
				return accountOutcome{err: err}
			}

			return accountOutcome{account: &account, err: store.SetSync(vault.SyncState{Account: &account})}
		})
	}

	if accountPanel.cancel.Clicked(gtx) && accountPanel.stop != nil {
		accountPanel.stop()
	}

	if accountPanel.signOut.Clicked(gtx) && !accountPanel.busy() {
		accountPanel.probe, accountPanel.remote = remoteUnknown, nil
		app.CloudSync().Reset()
		accountPanel.report(store.SetSync(vault.SyncState{}), "Signed out. Your hosts stay on this computer.")
	}

	if accountPanel.turnOn.Clicked(gtx) && !accountPanel.busy() {
		dialog.turnOnSync(app, state)
	}

	if accountPanel.syncNow.Clicked(gtx) && !accountPanel.busy() && state.Ready() {
		accountPanel.report(nil, "")
		dialog.runSync(app)
	}
}

func (dialog *Dialog) finishAccount(app base.Host, outcome accountOutcome) {
	accountPanel := &dialog.account
	accountPanel.report(outcome.err, "")

	if outcome.probed && outcome.err == nil {
		accountPanel.remote = outcome.remote
		accountPanel.probe = remoteMissing

		if outcome.remote != nil {
			accountPanel.probe = remoteFound
		}
	}

	if outcome.probed && outcome.err != nil {
		accountPanel.probe = remoteUnknown
	}

	if outcome.account != nil && outcome.err == nil {
		accountPanel.probe = remoteUnknown
	}

	if outcome.result == nil || outcome.err != nil {
		return
	}

	accountPanel.syncKey.SetText("")
	accountPanel.confirm.SetText("")

	if len(outcome.result.Conflicts) == 0 {
		accountPanel.message = "Everything is in sync."
	}
}

func (dialog *Dialog) probeRemote(app base.Host, refresh string) {
	accountPanel := &dialog.account
	accountPanel.probe = remoteChecking
	accountPanel.start(app, networkTimeout, func(ctx context.Context) accountOutcome {
		raw, err := google.NewDrive(ctx, refresh).Load(ctx)

		if errors.Is(err, cloudsync.ErrNoFile) {
			return accountOutcome{probed: true}
		}

		return accountOutcome{probed: true, remote: raw, err: err}
	})
}

func (dialog *Dialog) turnOnSync(app base.Host, state vault.SyncState) {
	accountPanel := &dialog.account
	secret := accountPanel.syncKey.Text()
	joining := accountPanel.probe == remoteFound

	switch {
	case len([]rune(secret)) < minSyncKey:
		accountPanel.report(fmt.Errorf("the encryption key must be at least %d characters long", minSyncKey), "")
		return
	case !joining && secret != accountPanel.confirm.Text():
		accountPanel.report(errors.New("the keys don't match"), "")
		return
	}

	accountPanel.report(nil, "")
	remote := accountPanel.remote
	accountPanel.start(app, networkTimeout, func(ctx context.Context) accountOutcome {
		key, err := chooseKey(remote, secret, joining)

		if err != nil {
			return accountOutcome{err: err}
		}

		state.KDF, state.Secret = key.KDF, key.Secret

		if err := app.Vault().SetSync(state); err != nil {
			return accountOutcome{err: err}
		}

		result, err := app.CloudSync().Now(ctx)
		return accountOutcome{result: &result, err: err}
	})
}

func chooseKey(remote []byte, secret string, joining bool) (cloudsync.Key, error) {
	if joining {
		return cloudsync.KeyFor(remote, secret)
	}

	return cloudsync.NewKey(secret)
}

func (dialog *Dialog) runSync(app base.Host) {
	dialog.account.start(app, networkTimeout, func(ctx context.Context) accountOutcome {
		result, err := app.CloudSync().Now(ctx)
		return accountOutcome{result: &result, err: err}
	})
}

func (dialog *Dialog) profilePage(app base.Host, page page) []layout.FlexChild {
	state := app.Vault().Sync()
	children := []layout.FlexChild{
		page.header(settingsPages[pageProfile].title),
		layout.Rigid(func(gtx Context) Dimensions { return dialog.accountCard(app, state, gtx) }),
	}

	switch {
	case state.Ready():
		children = append(children, page.group("Sync", dialog.syncRows(app, state, page)...))
	case state.SignedIn():
		children = append(children, page.group("Encryption key", dialog.keyRows(page)...))
	}

	return children
}

func (dialog *Dialog) accountCard(app base.Host, state vault.SyncState, gtx Context) Dimensions {
	ui := app.Kit()
	panel := &dialog.account
	card := hero{
		title:    "Sign in to sync",
		subtitle: "Keep your hosts, keys and snippets on every computer. End-to-end encrypted: only you can read them.",
	}
	var picture []byte

	if state.SignedIn() {
		card.title, card.subtitle, picture = state.Account.Name, state.Account.Email, state.Account.Picture
	}

	switch {
	case state.SignedIn():
	case panel.busy():
		card.pill = "Waiting for your browser…"
	case !google.Configured():
		card.pill = "Sign-in isn't available in this build"
	}

	card.art = func(gtx Context) Dimensions { return dialog.accountAvatar(gtx, picture, state.SignedIn()) }
	card.action = dialog.accountAction(ui, state)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx Context) Dimensions { return heroCard(ui, gtx, card) }),
		layout.Rigid(func(gtx Context) Dimensions { return dialog.accountMessage(ui, gtx, panel) }),
	)
}

func (dialog *Dialog) accountAvatar(gtx Context, picture []byte, signedIn bool) Dimensions {
	panel := &dialog.account
	size := gtx.Dp(profileAvatarSize)

	if signedIn {
		return panel.photo.Layout(gtx, picture, dialog.avatarSeed, size)
	}

	return panel.newSeed.Layout(gtx, func(gtx Context) Dimensions { return avatar.Layout(gtx, dialog.avatarSeed, size) })
}

func (dialog *Dialog) accountAction(ui *kit.Kit, state vault.SyncState) layout.Widget {
	panel := &dialog.account

	switch {
	case state.SignedIn():
		return func(gtx Context) Dimensions { return ui.Button(gtx, &panel.signOut, kit.Secondary, nil, "Sign out") }
	case panel.busy():
		return func(gtx Context) Dimensions { return ui.Button(gtx, &panel.cancel, kit.Secondary, nil, "Cancel") }
	case !google.Configured():
		return nil
	}

	return func(gtx Context) Dimensions {
		return ui.Button(gtx, &panel.signIn, kit.Primary, icons.Google, "Continue with Google")
	}
}

func (dialog *Dialog) accountMessage(ui *kit.Kit, gtx Context, panel *accountPanel) Dimensions {
	if panel.message == "" {
		return Dimensions{}
	}

	color := ui.Th.TextMuted

	if panel.failed {
		color = ui.Th.Danger
	}

	return layout.Inset{Bottom: groupGap}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Color: color, MaxLines: 3}, panel.message)
	})
}

func (dialog *Dialog) keyRows(page page) []layout.Widget {
	ui := page.ui
	panel := &dialog.account

	field := func(editor *widget.Editor, hint string) layout.Widget {
		return page.width(wideField, func(gtx Context) Dimensions {
			return ui.Field(gtx, editor, kit.FieldOpts{Icon: icons.Lock, Hint: hint})
		})
	}

	switch panel.probe {
	case remoteUnknown, remoteChecking:
		return []layout.Widget{page.note("Checking your account…", ui.Th.TextMuted)}
	case remoteFound:
		return []layout.Widget{
			page.item("Encryption key", "Enter the key you chose on your other computer.", field(&panel.syncKey, "Encryption key")),
			dialog.keyButton(page, "Unlock and sync"),
		}
	}

	return []layout.Widget{
		page.note("Everything is encrypted on this computer before it's uploaded, so Google only ever stores sealed data. Pick a key only you know: Windgate can't recover it.", ui.Th.TextMuted),
		page.item("Encryption key", fmt.Sprintf("At least %d characters. You'll enter it once on each computer.", minSyncKey), field(&panel.syncKey, "Encryption key")),
		page.item("Repeat it", "", field(&panel.confirm, "Encryption key again")),
		dialog.keyButton(page, "Turn on sync"),
	}
}

func (dialog *Dialog) keyButton(page page, label string) layout.Widget {
	panel := &dialog.account

	if panel.busy() {
		label = "Encrypting…"
	}

	return page.block(func(gtx Context) Dimensions {
		return page.ui.Button(gtx, &panel.turnOn, kit.Primary, icons.Lock, label)
	})
}

func (dialog *Dialog) syncRows(app base.Host, state vault.SyncState, page page) []layout.Widget {
	ui := page.ui
	panel := &dialog.account
	cloud := app.CloudSync().Status()
	status := "Not synced yet."

	if !state.LastSync.IsZero() {
		status = "Last synced " + state.LastSync.Local().Format(lastSyncLayout) + "."
	}

	if panel.busy() || cloud.Running {
		status = "Syncing…"
	}

	conflicts := cloud.Conflicts

	rows := []layout.Widget{
		page.item("Google Drive", status+" Syncs on its own when something changes. Stored end-to-end encrypted in a private app folder.", func(gtx Context) Dimensions {
			return ui.Button(gtx, &panel.syncNow, kit.Secondary, icons.Refresh, "Sync now")
		}),
	}

	if cloud.Err != nil && !panel.busy() {
		rows = append(rows, page.note("The last automatic sync failed: "+cloud.Err.Error(), ui.Th.Danger))
	}

	if len(conflicts) > 0 {
		summary := fmt.Sprintf("%d items changed both here and on %s. Nothing is uploaded until you pick which version to keep.", len(conflicts), conflicts[0].Device)
		rows = append(rows, page.itemColor("Needs your review", summary, ui.Th.Warning, func(gtx Context) Dimensions {
			if panel.review.Clicked(gtx) {
				app.Open(syncconflicts.New(app, conflicts))
			}

			return ui.Button(gtx, &panel.review, kit.Primary, nil, "Review")
		}))
	}

	return rows
}
