package desktop

import (
	"os"
	"os/user"
	"strconv"
	"strings"
	"time"

	"github.com/northlighthq/windgate/internal/core/placeholder"
	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const (
	maxSnippetHosts = 12
	connectWait     = 2 * time.Minute
	connectPoll     = 100 * time.Millisecond
	promptSettle    = 400 * time.Millisecond
)

func (app *App) RunSnippet(snippet vault.Snippet, execute bool) {
	pane := app.ws.activePane()

	if pane == nil {
		app.toasts.Info("No active terminal", "Open a session to run the snippet.")
		return
	}

	app.withAnswers(snippet, func(answers map[string]string) {
		cmd := terminalText(placeholder.Fill(snippet.Command, app.paneValues(pane), answers))

		if execute {
			cmd = strings.TrimRight(cmd, "\r") + "\r"
		}

		pane.view.SendText(cmd)
		pane.view.Focus()
	})
}

func (app *App) RunSnippetOn(snippet vault.Snippet, hostIDs []string) {
	var hosts []vault.Host

	for _, id := range hostIDs {
		if host, ok := app.vault.Host(id); ok {
			hosts = append(hosts, host)
		}
	}

	if len(hosts) == 0 {
		return
	}

	if len(hosts) > maxSnippetHosts {
		app.toasts.Info("Too many hosts", "Run a snippet on up to "+strconv.Itoa(maxSnippetHosts)+" hosts at once.")
		return
	}

	app.withAnswers(snippet, func(answers map[string]string) {
		panes := make([]*Pane, len(hosts))

		for index, host := range hosts {
			panes[index] = app.newSSHPane(host)
			cmd := terminalText(placeholder.Fill(snippet.Command, hostValues(host), answers))
			app.sendWhenConnected(panes[index], strings.TrimRight(cmd, "\r")+"\r")
		}

		app.ws.addGrid(panes)
	})
}

func (app *App) withAnswers(snippet vault.Snippet, run func(map[string]string)) {
	asks := placeholder.Asks(snippet.Command)

	if len(asks) == 0 {
		run(nil)
		return
	}

	fields := make([]*dialogs.Field, len(asks))

	for index, ask := range asks {
		fields[index] = dialogs.NewField(ask, "", "")
	}

	form := dialogs.NewForm(app.kit, snippet.Label, "Run", fields...)
	form.Subtitle = "This snippet needs a few values before it runs."
	form.OnOK = func(values []string) bool {
		answers := make(map[string]string, len(asks))

		for index, ask := range asks {
			answers[ask] = values[index]
		}

		run(answers)
		return true
	}

	app.Open(form)
}

func (app *App) paneValues(pane *Pane) placeholder.Values {
	if pane.origin.HostID != "" {
		if host, ok := app.vault.Host(pane.origin.HostID); ok {
			return hostValues(host)
		}
	}

	if pane.origin.Host != nil {
		return hostValues(*pane.origin.Host)
	}

	name, _ := os.Hostname()
	values := placeholder.Values{Host: name, Label: name}

	if account, err := user.Current(); err == nil {
		_, short, found := strings.Cut(account.Username, `\`)
		values.User = account.Username

		if found {
			values.User = short
		}
	}

	return values
}

func hostValues(host vault.Host) placeholder.Values {
	port := host.Port

	if port == 0 {
		port = 22
	}

	return placeholder.Values{Host: host.Address, User: sshx.User(host), Port: strconv.Itoa(port), Label: host.Title()}
}

func (app *App) sendWhenConnected(pane *Pane, cmd string) {
	go func() {
		deadline := time.Now().Add(connectWait)

		for time.Now().Before(deadline) {
			st, _ := pane.sess.State()

			switch st {
			case session.Connected:
				time.Sleep(promptSettle)
				pane.sess.Send([]byte(cmd))
				return
			case session.Closed, session.Failed:
				return
			}

			time.Sleep(connectPoll)
		}
	}()
}

func terminalText(cmd string) string {
	cmd = strings.ReplaceAll(cmd, "\r\n", "\n")
	return strings.ReplaceAll(cmd, "\n", "\r")
}
