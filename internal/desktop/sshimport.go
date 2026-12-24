package desktop

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/northlighthq/windgate/internal/core/sshconfig"
	"github.com/northlighthq/windgate/internal/core/sshx"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	sshImportFolder = "ssh config"
	maxSkippedShown = 6
)

type sshImport struct {
	app     *App
	byLabel map[string]string
	keys    map[string]string
	skipped map[string]int
	added   int
}

func (app *App) ImportSSHConfig() {
	home, _ := os.UserHomeDir()
	res, err := sshconfig.Parse(filepath.Join(home, ".ssh", "config"))

	if err != nil {
		app.toasts.Error("Couldn't read ~/.ssh/config", err.Error())
		return
	}

	imp := &sshImport{app: app, byLabel: map[string]string{}, keys: map[string]string{}, skipped: map[string]int{}}

	for _, skipped := range res.Skipped {
		imp.skipped[skipped.Name] += skipped.Count
	}

	for _, host := range app.vault.Snapshot().Hosts {
		imp.byLabel[host.Label] = host.ID
	}

	for _, entry := range res.Entries {
		imp.host(entry)
	}

	for _, entry := range res.Entries {
		imp.chain(entry)
	}

	app.toasts.Success("Import complete", imp.summary())
}

func (imp *sshImport) host(entry sshconfig.Entry) {
	if _, ok := imp.byLabel[entry.Alias]; ok {
		return
	}

	host := vault.Host{
		Label:          entry.Alias,
		Address:        entry.HostName,
		Username:       entry.User,
		Port:           entry.Port,
		Auth:           vault.AuthAgent,
		Group:          sshImportFolder,
		ForwardAgent:   entry.ForwardAgent,
		IdentitiesOnly: entry.IdentitiesOnly,
	}

	if len(entry.Jump) == 0 {
		host.ProxyCommand = entry.ProxyCommand
	}

	if sshx.LocalAgentPath(entry.Agent) {
		host.Agent = entry.Agent
	}

	if host.Address == "" {
		host.Address = entry.Alias
	}

	if id := imp.key(entry.Identity, entry.Certificate); id != "" {
		host.Auth, host.KeyID = vault.AuthKey, id
	}

	saved, err := imp.app.vault.SaveHost(host)

	if err != nil {
		return
	}

	imp.byLabel[entry.Alias] = saved.ID
	imp.added++
}

func (imp *sshImport) key(path, certPath string) string {
	if path == "" {
		return ""
	}

	ref := path + "\x00" + certPath

	if id, ok := imp.keys[ref]; ok {
		return id
	}

	id := imp.importKey(path, certPath)
	imp.keys[ref] = id
	return id
}

func (imp *sshImport) importKey(path, certPath string) string {
	data, err := os.ReadFile(path)

	if err != nil {
		imp.skipped["IdentityFile (unreadable)"]++
		return ""
	}

	key, err := sshx.ImportKey(filepath.Base(path), data, "")

	if err != nil {
		imp.skipped["IdentityFile (unsupported key)"]++
		return ""
	}

	if certPath == "" && fileExists(path+"-cert.pub") {
		certPath = path + "-cert.pub"
	}

	if certPath != "" {
		imp.certificate(&key, certPath)
	}

	saved, err := imp.app.vault.SaveKey(key)

	if err != nil {
		return ""
	}

	return saved.ID
}

func (imp *sshImport) certificate(key *vault.Key, path string) {
	raw, err := os.ReadFile(path)

	if err != nil {
		imp.skipped["CertificateFile (unreadable)"]++
		return
	}

	text := strings.TrimSpace(string(raw))

	if err := sshx.CheckCertificate(*key, text); err != nil {
		imp.skipped["CertificateFile (doesn't match the key)"]++
		return
	}

	key.Certificate = text
}

func (imp *sshImport) chain(entry sshconfig.Entry) {
	if len(entry.Jump) == 0 {
		return
	}

	next, ok := imp.byLabel[entry.Alias]

	if !ok {
		return
	}

	for index := len(entry.Jump) - 1; index >= 0; index-- {
		hop := imp.hop(entry.Jump[index])

		if hop == "" || hop == next {
			imp.skipped["ProxyJump "+entry.Jump[index]]++
			return
		}

		if !imp.link(next, hop) {
			return
		}

		next = hop
	}
}

func (imp *sshImport) link(id, jumpID string) bool {
	host, ok := imp.app.vault.Host(id)

	if !ok {
		return false
	}

	if host.JumpID == jumpID {
		return true
	}

	if host.JumpID != "" {
		imp.skipped["ProxyJump (host already uses another jump host)"]++
		return false
	}

	host.JumpID = jumpID
	host.ProxyCommand = ""
	_, err := imp.app.vault.SaveHost(host)
	return err == nil
}

func (imp *sshImport) hop(spec string) string {
	if id, ok := imp.byLabel[spec]; ok {
		return id
	}

	user, addr, hasUser := strings.Cut(spec, "@")

	if !hasUser {
		user, addr = "", spec
	}

	host, portText, err := net.SplitHostPort(addr)
	port := 22

	if err == nil {
		port, err = strconv.Atoi(portText)
	}

	if err != nil {
		host, port = strings.Trim(addr, "[]"), 22
	}

	if id, ok := imp.byLabel[host]; ok && user == "" {
		return id
	}

	if host == "" {
		return ""
	}

	saved, err := imp.app.vault.SaveHost(vault.Host{
		Label:    spec,
		Address:  host,
		Port:     port,
		Username: user,
		Auth:     vault.AuthAgent,
		Group:    sshImportFolder,
	})

	if err != nil {
		return ""
	}

	imp.byLabel[spec] = saved.ID
	imp.added++
	return saved.ID
}

func (imp *sshImport) summary() string {
	msg := fmt.Sprintf("%d hosts imported from ~/.ssh/config.", imp.added)

	if len(imp.skipped) == 0 {
		return msg
	}

	names := make([]string, 0, len(imp.skipped))

	for name, count := range imp.skipped {
		if count > 1 {
			name += " ×" + strconv.Itoa(count)
		}

		names = append(names, name)
	}

	slices.Sort(names)

	if len(names) > maxSkippedShown {
		names = append(names[:maxSkippedShown], fmt.Sprintf("%d more", len(names)-maxSkippedShown))
	}

	return msg + " Not imported: " + strings.Join(names, ", ") + "."
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
