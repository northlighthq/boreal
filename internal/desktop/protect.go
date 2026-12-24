package desktop

import (
	"fmt"

	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/dialogs"
)

const protectHint = "Windgate can't reach a system keyring on this computer, so it can't keep your hosts and keys safe on its own. Choose a master password: Windgate asks for it every time it opens."

func (app *App) requireProtection() {
	if app.protecting != nil || !app.vault.NeedsPassword() {
		return
	}

	pass := dialogs.NewField("Master password", fmt.Sprintf("At least %d characters", vault.MinPassword), "")
	pass.Secret = true
	again := dialogs.NewField("Repeat it", "", "")
	again.Secret = true

	form := dialogs.NewForm(app.kit, "Protect your vault", "Set password", pass, again)
	form.Subtitle = protectHint
	form.OnOK = func(values []string) bool {
		if err := vault.CheckPassword(values[0], values[1]); err != nil {
			form.Subtitle = err.Error()
			return false
		}

		if err := app.vault.SetPassword("", values[0]); err != nil {
			form.Subtitle = err.Error()
			return false
		}

		app.protecting = nil
		app.toasts.Success("Vault protected", "Windgate will ask for this password when it opens.")
		return true
	}

	app.protecting = form
	app.Open(form)
}
