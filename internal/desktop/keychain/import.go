package keychain

import (
	"io"
	"os"
	"path/filepath"

	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

func importKey(app base.Host) {
	reader, err := app.Explorer().ChooseFile()

	if err != nil {
		return
	}

	defer reader.Close()

	data, err := io.ReadAll(reader)

	if err != nil {
		app.Toasts().Error("Couldn't read the file", err.Error())
		return
	}

	label := "key"

	if named, ok := reader.(*os.File); ok {
		label = filepath.Base(named.Name())
	}

	key, err := sshx.ImportKey(label, data, "")
	pass, remember := "", false

	if sshx.IsPassphraseMissing(err) {
		msg := "The key “" + label + "” is encrypted. Enter its passphrase."

		for {
			var ok bool
			pass, remember, ok = app.AskKeyPassphrase(msg)

			if !ok {
				return
			}

			if key, err = sshx.ImportKey(label, data, pass); err == nil {
				break
			}

			msg = "That isn't the passphrase of “" + label + "”. Try again."
		}
	}

	if !remember {
		key.Passphrase = ""
	}

	if named, ok := reader.(*os.File); ok {
		if cert, err := os.ReadFile(named.Name() + "-cert.pub"); err == nil && sshx.CheckCertificate(key, string(cert)) == nil {
			key.Certificate = string(cert)
		}
	}

	if err != nil {
		app.Toasts().Error("Invalid key", err.Error())
		return
	}

	saved, err := app.Vault().SaveKey(key)

	if err != nil {
		app.Toasts().Error("Couldn't save the key", err.Error())
		return
	}

	if pass != "" && !remember {
		app.RememberPassphrase(saved.ID, pass)
	}

	app.Toasts().Success("Key imported", label)
}

func attachCertificate(app base.Host, key vault.Key) {
	reader, err := app.Explorer().ChooseFile(".pub")

	if err != nil {
		return
	}

	data, err := io.ReadAll(reader)
	reader.Close()

	if err != nil {
		app.Toasts().Error("Couldn't read the file", err.Error())
		return
	}

	if err := sshx.CheckCertificate(key, string(data)); err != nil {
		app.Toasts().Error("Invalid certificate", err.Error())
		return
	}

	key.Certificate = string(data)

	if _, err := app.Vault().SaveKey(key); err != nil {
		app.Toasts().Error("Couldn't save the certificate", err.Error())
		return
	}

	app.Toasts().Success("Certificate attached", key.Label)
}
