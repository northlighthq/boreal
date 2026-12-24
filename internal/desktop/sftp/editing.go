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

func (p *Panel) RestoreEdits(dir string) {
	p.drafts = edits.Open(dir)

	n := p.adoptEdits(p.h)

	if n == 0 {
		return
	}

	what := "1 edited file uploads when you open SFTP on its host."

	if n > 1 {
		what = fmt.Sprintf("%d edited files upload when you open SFTP on their hosts.", n)
	}

	p.h.Toasts().Info("Changes not uploaded yet", what)
}

func (p *Panel) Close() {
	if p.drafts != nil {
		p.drafts.Close()
	}
}

func (p *Panel) adoptEdits(a base.Host) int {
	if p.drafts == nil {
		return 0
	}

	found := p.drafts.Adopt()

	for _, d := range found {
		go p.track(a, d, nil)
	}

	return len(found)
}

func (p *Panel) unsaved() []edits.Draft {
	if p.drafts == nil {
		return nil
	}

	return p.drafts.Unsaved()
}

func (p *Panel) edit(a base.Host, c *sftpConn, remote string) {
	client := c.sftp()

	if p.drafts == nil || client == nil {
		a.Toasts().Error("Couldn't edit", "SFTP isn't ready.")
		return
	}

	for _, d := range p.unsaved() {
		if d.HostID == c.hostID && d.Remote == remote {
			p.openDraft(a, d)
			a.Toasts().Info("Editing "+d.Name, "This is your copy, with changes that aren't on the server yet.")
			return
		}
	}

	name := transfer.SafeName(path.Base(remote))
	info, err := client.Stat(remote)

	if err != nil {
		a.Toasts().Error("Couldn't edit "+name, err.Error())
		return
	}

	d, err := p.drafts.New(c.hostID, remote, name)

	if err != nil {
		a.Toasts().Error("Couldn't edit "+name, err.Error())
		return
	}

	d.Base = edits.StampOf(info)
	local := p.drafts.Path(d)

	if !p.wait(a, c, &transfer.Job{Kind: transfer.Download, Name: name, Remote: remote, Local: local}, "Couldn't edit "+name) {
		p.drafts.Discard(d.ID)
		return
	}

	got, err := os.Stat(local)

	if err == nil {
		d.Synced = edits.StampOf(got)
		err = p.drafts.Save(d)
	}

	if err != nil {
		p.drafts.Discard(d.ID)
		a.Toasts().Error("Couldn't edit "+name, err.Error())
		return
	}

	go p.track(a, d, c.session)

	if p.openDraft(a, d) {
		a.Toasts().Info("Editing "+name, "Save it in your editor and Windgate uploads it back.")
	}
}

func (p *Panel) openDraft(a base.Host, d edits.Draft) bool {
	err := open.Edit(p.drafts.Path(d))

	if err != nil {
		a.Toasts().Error("Couldn't open "+d.Name, err.Error())
	}

	return err == nil
}

func (p *Panel) wait(a base.Host, c *sftpConn, j *transfer.Job, failure string) bool {
	done := make(chan struct{})
	j.HostID, j.Transient = c.hostID, true
	a.Transfers().Add(c.sftp().Client, j, func(*transfer.Job) { close(done) })
	<-done

	if j.State() == transfer.Failed {
		a.Toasts().Error(failure, j.Err().Error())
	}

	return j.State() == transfer.Done
}

func (p *Panel) track(a base.Host, d edits.Draft, s *session.Session) {
	local := p.drafts.Path(d)
	told := s == nil
	var seen, refused edits.Stamp

	tick := time.NewTicker(editPoll)
	defer tick.Stop()

	for range tick.C {
		if !p.drafts.Holds(d.ID) {
			return
		}

		info, err := os.Stat(local)

		if err != nil {
			continue
		}

		now := edits.StampOf(info)

		if now.Same(d.Synced) && !d.Sending {
			continue
		}

		if !now.Same(seen) {
			seen = now
			a.Invalidate()
			continue
		}

		if p.takeRetry(d.ID) {
			refused = edits.Stamp{}
		}

		if now.Same(refused) {
			continue
		}

		c := p.connTo(a, d, s)

		if c == nil {
			if !told {
				told = true
				a.Toasts().Info(d.Name+" isn't uploaded yet", "Your changes are safe on this computer and upload when you reconnect.")
			}

			continue
		}

		if c.sftp() == nil {
			continue
		}

		var saved bool
		d, saved = p.push(a, c, d, now)
		told = false

		if !saved && c.live() {
			refused = now
		}
	}
}

func (p *Panel) push(a base.Host, c *sftpConn, d edits.Draft, now edits.Stamp) (edits.Draft, bool) {
	client := c.sftp()
	local := p.drafts.Path(d)
	failure := "Couldn't save " + d.Name
	changed, err := edits.Changed(client.Client, d, local)

	if err != nil {
		a.Toasts().Error(failure, err.Error())
		return d, false
	}

	if changed {
		action, _, ok := a.AskChoice(base.Choice{
			Title:   "“" + d.Name + "” changed on the server",
			Message: "It was saved there after you opened it. Overwriting it discards that version. If you decide later, your changes stay on this computer.",
			Actions: []base.ChoiceAction{
				editLater:     {Label: "Decide later"},
				editCopy:      {Label: "Save as a copy"},
				editOverwrite: {Label: "Overwrite", Danger: true},
			},
		})

		if !ok || action == editLater {
			return d, false
		}

		if action == editCopy {
			remote, err := freeName(client.Client, d.Remote, nil)

			if err != nil {
				a.Toasts().Error(failure, err.Error())
				return d, false
			}

			d.Remote = remote
		}
	}

	d.Sending = true

	if err := p.drafts.Save(d); err != nil {
		a.Toasts().Error(failure, err.Error())
		return d, false
	}

	if !p.wait(a, c, &transfer.Job{Kind: transfer.Upload, Name: path.Base(d.Remote), Local: local, Remote: d.Remote, Replace: true}, failure) {
		return d, false
	}

	info, err := client.Stat(d.Remote)

	if err != nil {
		a.Toasts().Error(failure, err.Error())
		return d, false
	}

	d.Base, d.Synced, d.Sending = edits.StampOf(info), now, false
	p.drafts.Save(d)
	p.refresh(a, c, path.Dir(d.Remote))
	a.Toasts().Success("Saved "+path.Base(d.Remote), "Uploaded your changes to the server.")
	return d, true
}

func (p *Panel) connTo(a base.Host, d edits.Draft, s *session.Session) *sftpConn {
	if s != nil {
		if c := p.connect(a, s); c != nil {
			return c
		}
	}

	return p.connFrom(d.HostID)
}

func (p *Panel) connFrom(hostID string) *sftpConn {
	if hostID == "" {
		return nil
	}

	p.connsMu.Lock()
	defer p.connsMu.Unlock()

	for _, c := range p.conns {
		if c.hostID == hostID && c.live() {
			return c
		}
	}

	return nil
}

func (c *sftpConn) live() bool {
	return c.session != nil && c.session.Client() == c.owner
}

func (p *Panel) retry(id string) {
	p.retryMu.Lock()
	defer p.retryMu.Unlock()

	if p.retries == nil {
		p.retries = map[string]struct{}{}
	}

	p.retries[id] = struct{}{}
}

func (p *Panel) takeRetry(id string) bool {
	p.retryMu.Lock()
	defer p.retryMu.Unlock()

	_, ok := p.retries[id]
	delete(p.retries, id)
	return ok
}

func (p *Panel) draftRow(a base.Host, gtx C, d edits.Draft) D {
	k := a.Kit()
	th := k.Th

	if p.draftRows == nil {
		p.draftRows = map[string]*draftRow{}
	}

	r := p.draftRows[d.ID]

	if r == nil {
		r = &draftRow{}
		p.draftRows[d.ID] = r
	}

	if r.upload.Clicked(gtx) {
		p.retry(d.ID)
	}

	if r.edit.Clicked(gtx) {
		p.openDraft(a, d)
	}

	if r.discard.Clicked(gtx) {
		a.Open(dialogs.NewConfirm(k, "Discard your changes?", "Your edited copy of “"+d.Name+"” will be deleted from this computer. The file on the server stays as it is.", "Discard", func() {
			p.drafts.Discard(d.ID)
		}))
	}

	host := "its host"

	if h, ok := a.Vault().Host(d.HostID); ok {
		host = h.Title()
	}

	button := func(clk *widget.Clickable, icon *icons.Icon, label string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			return tipped(k, gtx, clk, label, "", kit.TipAbove, func(gtx C) D { return k.IconButtonSized(gtx, clk, icon, false, 24, 14, th.TextMuted) })
		})
	}

	return layout.Inset{Left: 4, Right: 4, Bottom: 8}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return icons.Edit.Layout(gtx, 16, th.TextFaint) }),
			layout.Rigid(kit.Gap(10)),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return k.Label(gtx, kit.TextStyle{Weight: font.Medium, MaxLines: 1}, d.Name) }),
					layout.Rigid(kit.Gap(4)),
					layout.Rigid(func(gtx C) D {
						return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall - 1, Color: th.TextMuted, MaxLines: 2}, "Edited, not uploaded to "+host)
					}),
				)
			}),
			button(&r.upload, icons.Upload, "Upload now"),
			button(&r.edit, icons.Edit, "Open your copy"),
			button(&r.discard, icons.Close, "Discard your changes"),
		)
	})
}
