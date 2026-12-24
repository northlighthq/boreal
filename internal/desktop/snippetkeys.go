package desktop

import (
	"slices"

	"gioui.org/io/event"

	"github.com/northlighthq/windgate/internal/core/placeholder"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/snippets"
)

type snippetKeys struct {
	rev      uint64
	built    bool
	filters  []event.Filter
	bindings map[string]vault.Snippet
	triggers map[string]vault.Snippet
}

func (app *App) snippetKeys() *snippetKeys {
	snippetKeys := &app.snipKeys
	rev := app.vault.Revision()

	if snippetKeys.built && snippetKeys.rev == rev {
		return snippetKeys
	}

	snippetKeys.rev, snippetKeys.built = rev, true
	snippetKeys.filters = slices.Clone(shortcuts)
	snippetKeys.bindings = map[string]vault.Snippet{}
	snippetKeys.triggers = map[string]vault.Snippet{}

	if app.vault.Locked() {
		return snippetKeys
	}

	for _, snippet := range app.vault.Snapshot().Snippets {
		if snippet.Trigger != "" {
			snippetKeys.triggers[snippet.Trigger] = snippet
		}

		if snippet.Shortcut == "" {
			continue
		}

		binding, err := snippets.ParseShortcut(snippet.Shortcut)

		if err != nil {
			continue
		}

		snippetKeys.bindings[binding.String()] = snippet
		snippetKeys.filters = append(snippetKeys.filters, binding.Filter())
	}

	return snippetKeys
}

func (app *App) runSnippetKey(name string) bool {
	snippet, ok := app.snippetKeys().bindings[name]

	if ok {
		app.RunSnippet(snippet, false)
	}

	return ok
}

func (app *App) expandTrigger(pane *Pane, word string) (string, bool) {
	snippet, ok := app.snippetKeys().triggers[word]

	if !ok {
		return "", false
	}

	if len(placeholder.Asks(snippet.Command)) == 0 {
		return terminalText(placeholder.Fill(snippet.Command, app.paneValues(pane), nil)), true
	}

	app.withAnswers(snippet, func(answers map[string]string) {
		pane.view.SendText(terminalText(placeholder.Fill(snippet.Command, app.paneValues(pane), answers)))
		pane.view.Focus()
	})
	return "", true
}
