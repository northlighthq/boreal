package hosts

import (
	"testing"

	"github.com/northlighthq/windgate/internal/core/vault"
)

func TestAuthFor(t *testing.T) {
	cases := []struct {
		name     string
		keep     bool
		choice   int
		wantAuth string
		wantKey  string
		wantPass string
	}{
		{name: "keeps the agent", keep: true, choice: authPassword, wantAuth: vault.AuthAgent},
		{name: "key", choice: authKey, wantAuth: vault.AuthKey, wantKey: "k1"},
		{name: "password", choice: authPassword, wantAuth: vault.AuthPassword, wantPass: "secret"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			auth, key, pass := authFor(test.keep, test.choice, "k1", "secret")

			if auth != test.wantAuth || key != test.wantKey || pass != test.wantPass {
				t.Fatalf("authFor = %q, %q, %q; want %q, %q, %q", auth, key, pass, test.wantAuth, test.wantKey, test.wantPass)
			}
		})
	}
}

func TestKeepsAgent(t *testing.T) {
	editor := NewEditor(nil, vault.Host{ID: "1", Auth: vault.AuthAgent, Agent: "~/.1password/agent.sock"})

	if !editor.keepsAgent() {
		t.Fatal("an untouched agent host should keep the agent")
	}

	editor.password.SetText("typed")

	if editor.keepsAgent() {
		t.Fatal("typing a password should switch the host to it")
	}

	editor.password.SetText("")
	editor.authSet = true

	if editor.keepsAgent() {
		t.Fatal("picking a method should switch the host to it")
	}

	if NewEditor(nil, vault.Host{ID: "2", Auth: vault.AuthPassword}).keepsAgent() {
		t.Fatal("only agent hosts keep the agent")
	}
}

func TestValidation(t *testing.T) {
	editor := NewEditor(nil, vault.Host{})
	editor.address.SetText("db.example.com")

	if editor.addressError() || editor.userError() {
		t.Fatal("a plain address and empty user are fine")
	}

	editor.address.SetText("db example.com")

	if !editor.addressError() {
		t.Fatal("an address with a space is invalid")
	}

	editor.user.SetText("ad user")

	if !editor.userError() {
		t.Fatal("a username with a space is invalid")
	}

	saved := []vault.Key{{ID: "k1"}}
	editor.auth.Value = authKey

	if !editor.keyError(saved) {
		t.Fatal("key sign-in needs a chosen key")
	}

	editor.keyID = "gone"

	if !editor.keyError(saved) {
		t.Fatal("a deleted key doesn't count as chosen")
	}

	editor.keyID = "k1"

	if editor.keyError(saved) {
		t.Fatal("a saved key is a valid choice")
	}

	editor.auth.Value = authPassword

	if editor.keyError(nil) {
		t.Fatal("password sign-in needs no key")
	}
}
