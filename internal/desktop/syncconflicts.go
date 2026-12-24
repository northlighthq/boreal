package desktop

import (
	"strings"

	"github.com/northlighthq/windgate/internal/desktop/conflicts"
)

func (app *App) watchConflicts() {
	if app.modal != nil {
		return
	}

	list := app.cloud.Status().Conflicts
	keys := make([]string, 0, len(list))

	for _, conflict := range list {
		keys = append(keys, conflict.Key())
	}

	signature := strings.Join(keys, ",")

	if signature == "" || signature == app.conflictsSeen {
		return
	}

	app.conflictsSeen = signature
	app.Open(conflicts.New(app, list))
}
