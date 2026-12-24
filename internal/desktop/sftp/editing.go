package sftp

import (
	"fmt"
	"os"
	"path"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/edits"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/transfer"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
	"github.com/northlighthq/windgate/internal/platform/open"
)

const editPoll = time.Second

const (
	editLater = iota
	editCopy
	editOverwrite
)

type draftRow struct {
	upload, edit, discard widget.Clickable
}

func (panel *Panel) RestoreEdits(dir string) {
	panel.drafts = edits.Open(dir)

	count := panel.adoptEdits(panel.app)

	if count == 0 {
		return
	}

	what := "1 edited file uploads when you open SFTP on its host."

	if count > 1 {
		what = fmt.Sprintf("%d edited files upload when you open SFTP on their hosts.", count)
	}

	panel.app.Toasts().Info("Changes not uploaded yet", what)
}

func (panel *Panel) Close() {
	if panel.drafts != nil {
		panel.drafts.Close()
	}
}

func (panel *Panel) adoptEdits(app base.Host) int {
	if panel.drafts == nil {
		return 0
	}

	found := panel.drafts.Adopt()

	for _, draft := range found {
		go panel.track(app, draft, nil)
	}

	return len(found)
}

func (panel *Panel) unsaved() []edits.Draft {
	if panel.drafts == nil {
		return nil
	}

	return panel.drafts.Unsaved()
}

func (panel *Panel) edit(app base.Host, conn *sftpConn, remote string) {
	client := conn.sftp()

	if panel.drafts == nil || client == nil {
		app.Toasts().Error("Couldn't edit", "SFTP isn't ready.")
		return
	}

	for _, draft := range panel.unsaved() {
		if draft.HostID == conn.hostID && draft.Remote == remote {
			panel.openDraft(app, draft)
			app.Toasts().Info("Editing "+draft.Name, "This is your copy, with changes that aren't on the server yet.")
			return
		}
	}

	name := transfer.SafeName(path.Base(remote))
	info, err := client.Stat(remote)

	if err != nil {
		app.Toasts().Error("Couldn't edit "+name, err.Error())
		return
	}

	draft, err := panel.drafts.New(conn.hostID, remote, name)

	if err != nil {
		app.Toasts().Error("Couldn't edit "+name, err.Error())
		return
	}

	draft.Base = edits.StampOf(info)
	local := panel.drafts.Path(draft)

	if !panel.wait(app, conn, &transfer.Job{Kind: transfer.Download, Name: name, Remote: remote, Local: local}, "Couldn't edit "+name) {
		panel.drafts.Discard(draft.ID)
		return
	}

	got, err := os.Stat(local)

	if err == nil {
		draft.Synced = edits.StampOf(got)
		err = panel.drafts.Save(draft)
	}

	if err != nil {
		panel.drafts.Discard(draft.ID)
		app.Toasts().Error("Couldn't edit "+name, err.Error())
		return
	}

	go panel.track(app, draft, conn.session)

	if panel.openDraft(app, draft) {
		app.Toasts().Info("Editing "+name, "Save it in your editor and Windgate uploads it back.")
	}
}

func (panel *Panel) openDraft(app base.Host, draft edits.Draft) bool {
	err := open.Edit(panel.drafts.Path(draft))

	if err != nil {
		app.Toasts().Error("Couldn't open "+draft.Name, err.Error())
	}

	return err == nil
}

func (panel *Panel) wait(app base.Host, conn *sftpConn, job *transfer.Job, failure string) bool {
	done := make(chan struct{})
	job.HostID, job.Transient = conn.hostID, true
	app.Transfers().Add(conn.sftp().Client, job, func(*transfer.Job) { close(done) })
	<-done

	if job.State() == transfer.Failed {
		app.Toasts().Error(failure, job.Err().Error())
	}

	return job.State() == transfer.Done
}

func (panel *Panel) track(app base.Host, draft edits.Draft, sess *session.Session) {
	local := panel.drafts.Path(draft)
	told := sess == nil
	var seen, refused edits.Stamp

	tick := time.NewTicker(editPoll)
	defer tick.Stop()

	for range tick.C {
		if !panel.drafts.Holds(draft.ID) {
			return
		}

		info, err := os.Stat(local)

		if err != nil {
			continue
		}

		now := edits.StampOf(info)

		if now.Same(draft.Synced) && !draft.Sending {
			continue
		}

		if !now.Same(seen) {
			seen = now
			app.Invalidate()
			continue
		}

		if panel.takeRetry(draft.ID) {
			refused = edits.Stamp{}
		}

		if now.Same(refused) {
			continue
		}

		conn := panel.connTo(app, draft, sess)

		if conn == nil {
			if !told {
				told = true
				app.Toasts().Info(draft.Name+" isn't uploaded yet", "Your changes are safe on this computer and upload when you reconnect.")
			}

			continue
		}

		if conn.sftp() == nil {
			continue
		}

		var saved bool
		draft, saved = panel.push(app, conn, draft, now)
		told = false

		if !saved && conn.live() {
			refused = now
		}
	}
}

func (panel *Panel) push(app base.Host, conn *sftpConn, draft edits.Draft, now edits.Stamp) (edits.Draft, bool) {
	client := conn.sftp()
	local := panel.drafts.Path(draft)
	failure := "Couldn't save " + draft.Name
	changed, err := edits.Changed(client.Client, draft, local)

	if err != nil {
		app.Toasts().Error(failure, err.Error())
		return draft, false
	}

	if changed {
		action, _, ok := app.AskChoice(base.Choice{
			Title:   "“" + draft.Name + "” changed on the server",
			Message: "It was saved there after you opened it. Overwriting it discards that version. If you decide later, your changes stay on this computer.",
			Actions: []base.ChoiceAction{
				editLater:     {Label: "Decide later"},
				editCopy:      {Label: "Save as a copy"},
				editOverwrite: {Label: "Overwrite", Danger: true},
			},
		})

		if !ok || action == editLater {
			return draft, false
		}

		if action == editCopy {
			remote, err := freeName(client.Client, draft.Remote, nil)

			if err != nil {
				app.Toasts().Error(failure, err.Error())
				return draft, false
			}

			draft.Remote = remote
		}
	}

	draft.Sending = true

	if err := panel.drafts.Save(draft); err != nil {
		app.Toasts().Error(failure, err.Error())
		return draft, false
	}

	if !panel.wait(app, conn, &transfer.Job{Kind: transfer.Upload, Name: path.Base(draft.Remote), Local: local, Remote: draft.Remote, Replace: true}, failure) {
		return draft, false
	}

	info, err := client.Stat(draft.Remote)

	if err != nil {
		app.Toasts().Error(failure, err.Error())
		return draft, false
	}

	draft.Base, draft.Synced, draft.Sending = edits.StampOf(info), now, false
	panel.drafts.Save(draft)
	panel.refresh(app, conn, path.Dir(draft.Remote))
	app.Toasts().Success("Saved "+path.Base(draft.Remote), "Uploaded your changes to the server.")
	return draft, true
}

func (panel *Panel) connTo(app base.Host, draft edits.Draft, sess *session.Session) *sftpConn {
	if sess != nil {
		if conn := panel.connect(app, sess); conn != nil {
			return conn
		}
	}

	return panel.connFrom(draft.HostID)
}

func (panel *Panel) connFrom(hostID string) *sftpConn {
	if hostID == "" {
		return nil
	}

	panel.connsMu.Lock()
	defer panel.connsMu.Unlock()

	for _, conn := range panel.conns {
		if conn.hostID == hostID && conn.live() {
			return conn
		}
	}

	return nil
}

func (conn *sftpConn) live() bool {
	return conn.session != nil && conn.session.Client() == conn.owner
}

func (panel *Panel) retry(id string) {
	panel.retryMu.Lock()
	defer panel.retryMu.Unlock()

	if panel.retries == nil {
		panel.retries = map[string]struct{}{}
	}

	panel.retries[id] = struct{}{}
}

func (panel *Panel) takeRetry(id string) bool {
	panel.retryMu.Lock()
	defer panel.retryMu.Unlock()

	_, ok := panel.retries[id]
	delete(panel.retries, id)
	return ok
}

func (panel *Panel) draftRow(app base.Host, gtx Context, draft edits.Draft) Dimensions {
	ui := app.Kit()
	th := ui.Th

	if panel.draftRows == nil {
		panel.draftRows = map[string]*draftRow{}
	}

	row := panel.draftRows[draft.ID]

	if row == nil {
		row = &draftRow{}
		panel.draftRows[draft.ID] = row
	}

	if row.upload.Clicked(gtx) {
		panel.retry(draft.ID)
	}

	if row.edit.Clicked(gtx) {
		panel.openDraft(app, draft)
	}

	if row.discard.Clicked(gtx) {
		app.Open(dialogs.NewConfirm(ui, "Discard your changes?", "Your edited copy of “"+draft.Name+"” will be deleted from this computer. The file on the server stays as it is.", "Discard", func() {
			panel.drafts.Discard(draft.ID)
		}))
	}

	host := "its host"

	if candidate, ok := app.Vault().Host(draft.HostID); ok {
		host = candidate.Title()
	}

	button := func(clk *widget.Clickable, icon *icons.Icon, label string) layout.FlexChild {
		return layout.Rigid(func(gtx Context) Dimensions {
			return tipped(ui, gtx, clk, label, "", kit.TipAbove, func(gtx Context) Dimensions { return ui.IconButtonSized(gtx, clk, icon, false, 24, 14, th.TextMuted) })
		})
	}

	return layout.Inset{Left: 4, Right: 4, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions { return icons.Edit.Layout(gtx, 16, th.TextFaint) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx Context) Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, draft.Name)
					}),
					layout.Rigid(kit.Gap(4)),
					layout.Rigid(func(gtx Context) Dimensions {
						return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextMuted, MaxLines: 2}, "Edited, not uploaded to "+host)
					}),
				)
			}),
			button(&row.upload, icons.Upload, "Upload now"),
			button(&row.edit, icons.Edit, "Open your copy"),
			button(&row.discard, icons.Close, "Discard your changes"),
		)
	})
}
