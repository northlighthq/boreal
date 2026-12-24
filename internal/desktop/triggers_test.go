package desktop

import (
	"testing"
	"time"

	"github.com/northlighthq/windgate/internal/core/session"
	"github.com/northlighthq/windgate/internal/core/vault"
)

func TestTriggerScope(t *testing.T) {
	local := &Pane{sess: &session.Session{Kind: session.Local}}
	web := &Pane{sess: &session.Session{Kind: session.SSH, HostID: "web"}}
	db := &Pane{sess: &session.Session{Kind: session.SSH, HostID: "db"}}

	cases := []struct {
		host string
		want []*Pane
	}{
		{"", []*Pane{local, web, db}},
		{vault.TriggerLocal, []*Pane{local}},
		{"web", []*Pane{web}},
	}

	for _, test := range cases {
		for _, pane := range []*Pane{local, web, db} {
			want := false

			for _, wanted := range test.want {
				want = want || wanted == pane
			}

			if got := triggerApplies(vault.Trigger{HostID: test.host}, pane); got != want {
				t.Fatalf("scope %q on %v/%q: got %v, want %v", test.host, pane.sess.Kind, pane.sess.HostID, got, want)
			}
		}
	}
}

func TestCompileTriggersSkipsBadPatterns(t *testing.T) {
	list := compileTriggers([]vault.Trigger{{ID: "a", Pattern: "error"}, {ID: "b", Pattern: "("}, {ID: "c", Pattern: "  "}})

	if len(list) != 1 || list[0].ID != "a" || !list[0].re.MatchString("ERROR: x") {
		t.Fatalf("only the valid pattern should stay and ignore case, got %+v", list)
	}
}

func TestTriggerCooldown(t *testing.T) {
	app := &App{triggers: compileTriggers([]vault.Trigger{{ID: "a", Pattern: "x", Notify: true}})}
	pane, other := &Pane{}, &Pane{}
	now := time.Unix(1000, 0)

	if _, ok := app.claimTrigger(pane, "a", now); !ok {
		t.Fatal("the first match should fire")
	}

	if _, ok := app.claimTrigger(pane, "a", now.Add(time.Second)); ok {
		t.Fatal("a match right after should wait for the cooldown")
	}

	if _, ok := app.claimTrigger(other, "a", now.Add(time.Second)); !ok {
		t.Fatal("another pane has its own cooldown")
	}

	if _, ok := app.claimTrigger(pane, "a", now.Add(triggerCooldown)); !ok {
		t.Fatal("after the cooldown it should fire again")
	}

	if _, ok := app.claimTrigger(pane, "gone", now.Add(time.Hour)); ok {
		t.Fatal("a removed trigger must not fire")
	}
}
