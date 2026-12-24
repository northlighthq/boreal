package mcp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/crypto/ssh"

	"github.com/northlighthq/windgate/internal/core/access"
	"github.com/northlighthq/windgate/internal/core/remotefs"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	secretPassword = "hunter2-very-secret"
	secretPrivate  = "-----BEGIN OPENSSH PRIVATE KEY-----SECRETDATA"
	secretProxy    = "nc proxy.internal 22 --token SECRETTOKEN"
)

type fakeFiles struct {
	content  []byte
	replaced int
}

func (fakeFiles *fakeFiles) Read() ([]byte, error) { return bytes.Clone(fakeFiles.content), nil }

func (fakeFiles *fakeFiles) Replace(old, next []byte) error {
	if !bytes.Equal(old, fakeFiles.content) {
		return access.ErrChanged
	}

	fakeFiles.content = bytes.Clone(next)
	fakeFiles.replaced++
	return nil
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

type fakeView struct {
	mu       sync.Mutex
	forwards []string
	open     []*fakeTunnel
	policy   vault.MCPPolicy
	data     vault.Data
	files    map[string]*fakeFiles
	dials    []string
	agent    []string
	runs     []fakeRun
	fs       remotefs.FS
	browse   []string
}

func (view *fakeView) Browse(_ context.Context, host vault.Host) (remotefs.FS, io.Closer, error) {
	view.browse = append(view.browse, host.ID)
	return view.fs, nopCloser{}, nil
}

func (view *fakeView) AgentKeys(vault.Host) []string { return view.agent }

type fakeRun struct {
	host    string
	cmd     string
	timeout time.Duration
}

func (view *fakeView) Run(_ context.Context, host vault.Host, cmd string, timeout time.Duration) (sshx.RunResult, error) {
	view.runs = append(view.runs, fakeRun{host: host.ID, cmd: cmd, timeout: timeout})
	return sshx.RunResult{ExitCode: 0, Stdout: "ran: " + cmd}, nil
}

func (view *fakeView) Policy() vault.MCPPolicy {
	view.mu.Lock()
	defer view.mu.Unlock()
	return view.policy
}

func (view *fakeView) setPolicy(policy vault.MCPPolicy) {
	view.mu.Lock()
	view.policy = policy
	view.mu.Unlock()
}
func (view *fakeView) Data() vault.Data { return view.data }

func (view *fakeView) Files(_ context.Context, host vault.Host) (access.Files, io.Closer, error) {
	view.dials = append(view.dials, host.ID)
	return view.files[host.ID], nopCloser{}, nil
}

type memLog struct{ records []Record }

func (memLog *memLog) Record(record Record) { memLog.records = append(memLog.records, record) }

func pubKey(t *testing.T) (ssh.PublicKey, string) {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)

	if err != nil {
		t.Fatal(err)
	}

	key, err := ssh.NewPublicKey(pub)

	if err != nil {
		t.Fatal(err)
	}

	return key, string(ssh.MarshalAuthorizedKey(key))
}

type fixture struct {
	view   *fakeView
	log    *memLog
	client *mcp.ClientSession
	srv    *Server
	own    ssh.PublicKey
	team   ssh.PublicKey
}

func setup(t *testing.T, policy vault.MCPPolicy) *fixture {
	t.Helper()
	own, ownLine := pubKey(t)
	team, teamLine := pubKey(t)

	data := vault.Data{
		Hosts: []vault.Host{
			{ID: "web", Label: "web-01", Address: "10.0.0.1", Port: 22, Username: "deploy", Auth: vault.AuthKey, KeyID: "own", Group: "Production", Password: secretPassword, ProxyCommand: secretProxy},
			{ID: "db", Label: "db-01", Address: "10.0.0.2", Username: "root", Auth: vault.AuthPassword, Password: secretPassword, Group: "Private"},
		},
		Keys: []vault.Key{
			{ID: "own", Label: "Windgate key", Type: "ssh-ed25519", Public: ownLine, Private: secretPrivate, Passphrase: secretPassword},
			{ID: "team", Label: "Teammate", Type: "ssh-ed25519", Public: teamLine, Private: secretPrivate},
		},
		Snippets: []vault.Snippet{{ID: "s", Label: "Disk", Command: "df -h"}},
		Forwards: []vault.Forward{
			{ID: "pg", Label: "Postgres", HostID: "web", Kind: vault.ForwardLocal, BindPort: 15432, DestHost: "localhost", DestPort: 5432},
			{ID: "lan", Label: "Public web", HostID: "web", Kind: vault.ForwardLocal, BindAddr: "0.0.0.0", BindPort: 8080, DestHost: "localhost", DestPort: 80},
			{ID: "dbf", Label: "Private db", HostID: "db", Kind: vault.ForwardLocal, BindPort: 15433, DestHost: "localhost", DestPort: 5432},
			{ID: "rev", Label: "Reverse dev server", HostID: "web", Kind: vault.ForwardRemote, BindPort: 3000, DestHost: "localhost", DestPort: 3000},
		},
	}

	run := &fixture{
		view: &fakeView{policy: policy, data: data, files: map[string]*fakeFiles{
			"web": {content: []byte(ownLine)},
			"db":  {content: []byte(ownLine)},
		}},
		log:  &memLog{},
		own:  own,
		team: team,
	}

	srv := New(func() (View, error) { return run.view, nil }, run.log)
	srv.now = func() time.Time { return time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC) }
	run.srv = srv
	t.Cleanup(srv.Close)
	st, ct := mcp.NewInMemoryTransports()
	ctx := context.Background()

	if _, err := srv.MCP().Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { cs.Close() })
	run.client = cs
	return run
}

func (fixture *fixture) call(t *testing.T, tool string, args any) (string, bool) {
	t.Helper()
	res, err := fixture.client.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})

	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}

	var text strings.Builder

	for _, content := range res.Content {
		if tc, ok := content.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}

	return text.String(), res.IsError
}

var readOnly = vault.MCPPolicy{Enabled: true, Read: true, Folders: []string{"Production"}}
var withAccess = vault.MCPPolicy{Enabled: true, Read: true, Access: true, Folders: []string{"Production"}}

func TestEveryToolRefusesWhenOff(t *testing.T) {
	fixture := setup(t, vault.MCPPolicy{Read: true, Access: true, AllHosts: true})
	calls := map[string]any{
		toolListHosts:    map[string]any{},
		toolListKeys:     map[string]any{},
		toolPublicKey:    map[string]any{"key": "own"},
		toolListSnippets: map[string]any{},
		toolGetAccess:    map[string]any{"host": "web"},
		toolAuditAccess:  map[string]any{},
		toolGrantAccess:  map[string]any{"host": "web", "key": "team"},
		toolRevokeAccess: map[string]any{"host": "web", "key": "team"},
	}

	for tool, args := range calls {
		text, isErr := fixture.call(t, tool, args)

		if !isErr || !strings.Contains(text, "turned off") {
			t.Errorf("%s with MCP off: isError=%v text=%q", tool, isErr, text)
		}
	}

	if len(fixture.view.dials) != 0 {
		t.Fatalf("no host may be contacted while MCP is off, dialed %v", fixture.view.dials)
	}
}

func TestReadAndAccessNeedTheirOwnSwitch(t *testing.T) {
	fixture := setup(t, vault.MCPPolicy{Enabled: true, AllHosts: true})

	if text, isErr := fixture.call(t, toolListHosts, map[string]any{}); !isErr || !strings.Contains(text, "isn't allowed") {
		t.Fatalf("read without permission: %v %q", isErr, text)
	}

	fixture.view.policy = vault.MCPPolicy{Enabled: true, Read: true, AllHosts: true}

	if text, isErr := fixture.call(t, toolGrantAccess, map[string]any{"host": "web", "key": "team"}); !isErr || !strings.Contains(text, "changing which keys") {
		t.Fatalf("grant without permission: %v %q", isErr, text)
	}

	if fixture.view.files["web"].replaced != 0 {
		t.Fatal("authorized_keys was written without the access permission")
	}
}

func TestOnlySharedHostsAreVisible(t *testing.T) {
	fixture := setup(t, readOnly)
	text, isErr := fixture.call(t, toolListHosts, map[string]any{})

	if isErr || !strings.Contains(text, "web-01") || strings.Contains(text, "db-01") {
		t.Fatalf("list_hosts = %q", text)
	}

	if text, isErr := fixture.call(t, toolGetAccess, map[string]any{"host": "db-01"}); !isErr || !strings.Contains(text, "no host") {
		t.Fatalf("a host outside the scope must look missing: %v %q", isErr, text)
	}

	for _, id := range fixture.view.dials {
		if id == "db" {
			t.Fatal("a host outside the scope was contacted")
		}
	}
}

func TestSecretsNeverLeave(t *testing.T) {
	fixture := setup(t, vault.MCPPolicy{Enabled: true, Read: true, Access: true, AllHosts: true})
	var all strings.Builder

	for _, tool := range []string{toolListHosts, toolListKeys, toolListSnippets} {
		text, _ := fixture.call(t, tool, map[string]any{})
		all.WriteString(text)
	}

	text, _ := fixture.call(t, toolPublicKey, map[string]any{"key": "own"})
	all.WriteString(text)

	for _, secret := range []string{secretPassword, "SECRETDATA", "SECRETTOKEN"} {
		if strings.Contains(all.String(), secret) {
			t.Fatalf("a secret leaked through MCP: %q", secret)
		}
	}

	logged, _ := json.Marshal(fixture.log.records)

	for _, secret := range []string{secretPassword, "SECRETDATA", "SECRETTOKEN"} {
		if bytes.Contains(logged, []byte(secret)) {
			t.Fatalf("a secret leaked into the audit log: %q", secret)
		}
	}
}

func TestGrantAndRevoke(t *testing.T) {
	fixture := setup(t, withAccess)
	teamFP := ssh.FingerprintSHA256(fixture.team)

	text, isErr := fixture.call(t, toolGrantAccess, map[string]any{
		"host":         "web-01",
		"key":          "Teammate",
		"restrictions": map[string]any{"from": []string{"10.0.0.0/8"}, "noPty": true},
	})

	if isErr || !strings.Contains(text, `"changed":true`) {
		t.Fatalf("grant = %v %q", isErr, text)
	}

	file := fixture.view.files["web"]

	if !strings.Contains(string(file.content), `from="10.0.0.0/8",no-pty `) || !strings.Contains(string(file.content), "Teammate (windgate)") {
		t.Fatalf("authorized_keys = %q", file.content)
	}

	if _, isErr := fixture.call(t, toolGrantAccess, map[string]any{"host": "web-01", "key": "team", "restrictions": map[string]any{"from": []string{"10.0.0.0/8"}, "noPty": true}}); isErr || file.replaced != 1 {
		t.Fatalf("granting the same thing again must not rewrite the file, replaced=%d", file.replaced)
	}

	text, isErr = fixture.call(t, toolGetAccess, map[string]any{"host": "web"})

	if isErr || !strings.Contains(text, `"keyLabel":"Teammate"`) || !strings.Contains(text, `"keyLabel":"Windgate key"`) {
		t.Fatalf("get_access = %v %q", isErr, text)
	}

	text, isErr = fixture.call(t, toolRevokeAccess, map[string]any{"host": "web", "fingerprint": teamFP})

	if isErr || !strings.Contains(text, `"removed":1`) || strings.Contains(string(file.content), "Teammate") {
		t.Fatalf("revoke = %v %q, file %q", isErr, text, file.content)
	}
}

func TestRevokeRefusesTheKeyWindgateSignsInWith(t *testing.T) {
	fixture := setup(t, withAccess)
	before := string(fixture.view.files["web"].content)

	text, isErr := fixture.call(t, toolRevokeAccess, map[string]any{"host": "web", "key": "own"})

	if !isErr || !strings.Contains(text, "lock Windgate out") {
		t.Fatalf("revoke own key = %v %q", isErr, text)
	}

	if string(fixture.view.files["web"].content) != before || len(fixture.view.dials) != 0 {
		t.Fatal("the host was touched while refusing")
	}
}

func TestGrantRejectsInjectionBeforeConnecting(t *testing.T) {
	fixture := setup(t, withAccess)
	attacks := []map[string]any{
		{"command": "true\nssh-ed25519 AAAA attacker"},
		{"command": `x",command="sh`},
		{"from": []string{`*",command="sh`}},
		{"from": []string{"0.0.0.0/0,10.0.0.1"}},
		{"expiry": "20200101"},
	}

	for _, attack := range attacks {
		text, isErr := fixture.call(t, toolGrantAccess, map[string]any{"host": "web", "key": "team", "restrictions": attack})

		if !isErr {
			t.Fatalf("restrictions %v were accepted: %q", attack, text)
		}
	}

	if len(fixture.view.dials) != 0 || fixture.view.files["web"].replaced != 0 {
		t.Fatal("an invalid grant reached the server")
	}

	_, line := pubKey(t)

	if text, isErr := fixture.call(t, toolGrantAccess, map[string]any{"host": "web", "publicKey": line}); !isErr || !strings.Contains(text, "label") {
		t.Fatalf("a bare public key needs a label: %v %q", isErr, text)
	}

	if text, isErr := fixture.call(t, toolGrantAccess, map[string]any{"host": "web", "publicKey": "not a key", "label": "x"}); !isErr {
		t.Fatalf("garbage public key accepted: %q", text)
	}
}

func TestEveryCallIsLogged(t *testing.T) {
	fixture := setup(t, withAccess)
	fixture.call(t, toolListHosts, map[string]any{})
	fixture.call(t, toolRevokeAccess, map[string]any{"host": "web", "key": "own"})

	if len(fixture.log.records) != 2 {
		t.Fatalf("records = %+v", fixture.log.records)
	}

	last := fixture.log.records[1]

	if last.Tool != toolRevokeAccess || last.Outcome != OutcomeFail || last.Host != "web" || last.Key == "" {
		t.Fatalf("last record = %+v", last)
	}
}

func TestGrantRefusesToRestrictTheKeyWindgateSignsInWith(t *testing.T) {
	fixture := setup(t, withAccess)
	text, isErr := fixture.call(t, toolGrantAccess, map[string]any{"host": "web", "key": "own", "restrictions": map[string]any{"command": "true"}})

	if !isErr || !strings.Contains(text, "Changing its restrictions") {
		t.Fatalf("grant on the sign-in key = %v %q", isErr, text)
	}

	if len(fixture.view.dials) != 0 {
		t.Fatal("the host was contacted while refusing")
	}
}

func TestAgentKeysOfAnAgentHostAreProtected(t *testing.T) {
	fixture := setup(t, vault.MCPPolicy{Enabled: true, Read: true, Access: true, AllHosts: true})
	fixture.view.data.Hosts[1].Auth = vault.AuthAgent
	fixture.view.agent = []string{ssh.FingerprintSHA256(fixture.team)}

	text, isErr := fixture.call(t, toolRevokeAccess, map[string]any{"host": "db", "key": "team"})

	if !isErr || !strings.Contains(text, "lock Windgate out") {
		t.Fatalf("revoke of an agent key on an agent host = %v %q", isErr, text)
	}
}

func TestKeysOfOtherHostsWithTheSameLoginAreProtected(t *testing.T) {
	fixture := setup(t, withAccess)
	twin := vault.Host{ID: "twin", Label: "web-01 as deploy", Address: "10.0.0.1", Port: 22, Username: "deploy", Auth: vault.AuthKey, KeyID: "team", Group: "Other"}
	fixture.view.data.Hosts = append(fixture.view.data.Hosts, twin)

	text, isErr := fixture.call(t, toolRevokeAccess, map[string]any{"host": "web", "key": "team"})

	if !isErr || !strings.Contains(text, "lock Windgate out") {
		t.Fatalf("revoke of a key another saved host signs in with = %v %q", isErr, text)
	}
}

func TestUnsharedJumpHostsStayHidden(t *testing.T) {
	fixture := setup(t, readOnly)
	fixture.view.data.Hosts[0].JumpID = "db"

	text, isErr := fixture.call(t, toolListHosts, map[string]any{})

	if isErr || strings.Contains(text, "db-01") || strings.Contains(text, `"jump"`) {
		t.Fatalf("an unshared jump host leaked: %q", text)
	}
}
