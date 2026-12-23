package desktop

import (
	"strings"

	"github.com/northlighthq/windgate/internal/desktop/conflicts"
)

func (a *App) watchConflicts() {
	if a.modal != nil {
		return
	}

	list := a.cloud.Status().Conflicts
	keys := make([]string, 0, len(list))

	for _, conflict := range list {
		keys = append(keys, conflict.Key())
	}

	signature := strings.Join(keys, ",")

	if signature == "" || signature == a.conflictsSeen {
		return
	}

	a.conflictsSeen = signature
	a.Open(conflicts.New(a, list))
}
