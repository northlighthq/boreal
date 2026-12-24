package cloudsync

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type Choices map[string]bool

type FieldChange struct {
	Name   string
	Local  string
	Remote string
	Secret bool
}

var hiddenFields = map[string]struct{}{
	"id":       {},
	"created":  {},
	"lastUsed": {},
	"added":    {},
}

var secretFields = map[string]struct{}{
	"password":    {},
	"private":     {},
	"passphrase":  {},
	"certificate": {},
	"key":         {},
}

var fieldNames = map[string]string{
	"label":          "Name",
	"address":        "Address",
	"port":           "Port",
	"username":       "Username",
	"auth":           "Sign-in method",
	"password":       "Password",
	"keyId":          "Key",
	"jumpId":         "Jump host",
	"group":          "Folder",
	"tags":           "Tags",
	"color":          "Color",
	"notes":          "Notes",
	"startupCommand": "Startup command",
	"forwardAgent":   "Agent forwarding",
	"proxyCommand":   "Proxy command",
	"identitiesOnly": "Identities only",
	"agent":          "Agent",
	"agentKey":       "Agent key",
	"tmux":           "tmux",
	"os":             "System",
	"sftp":           "Open SFTP on connect",
	"sftpDir":        "SFTP folder",
	"type":           "Type",
	"private":        "Private key",
	"public":         "Public key",
	"passphrase":     "Passphrase",
	"certificate":    "Certificate",
	"hostId":         "Host",
	"kind":           "Kind",
	"bindAddr":       "Bind address",
	"bindPort":       "Bind port",
	"destHost":       "Destination",
	"destPort":       "Destination port",
	"profile":        "Profile",
	"startOnConnect": "Start on connect",
	"command":        "Command",
	"shortcut":       "Shortcut",
	"trigger":        "Trigger",
	"pattern":        "Pattern",
	"notify":         "Notify",
	"sound":          "Sound",
	"host":           "Host",
	"keyType":        "Key type",
	"fingerprint":    "Fingerprint",
}

func (conflict Conflict) Key() string {
	return conflict.Kind + "/" + conflict.ID
}

func (conflict Conflict) Fields() []FieldChange {
	local, remote := fieldsOf(conflict.Local), fieldsOf(conflict.Remote)
	names := make(map[string]struct{}, len(local)+len(remote))

	for name := range local {
		names[name] = struct{}{}
	}

	for name := range remote {
		names[name] = struct{}{}
	}

	var changes []FieldChange

	for name := range names {
		if _, hidden := hiddenFields[name]; hidden {
			continue
		}

		localValue, remoteValue := local[name], remote[name]

		if localValue == remoteValue {
			continue
		}

		_, secret := secretFields[name]
		changes = append(changes, FieldChange{Name: label(name), Local: localValue, Remote: remoteValue, Secret: secret})
	}

	sort.Slice(changes, func(left, right int) bool { return changes[left].Name < changes[right].Name })
	return changes
}

func fieldsOf(raw json.RawMessage) map[string]string {
	values := map[string]string{}

	if raw == nil {
		return values
	}

	var decoded map[string]any

	if err := json.Unmarshal(raw, &decoded); err != nil {
		return values
	}

	for name, value := range decoded {
		values[name] = display(value)
	}

	return values
}

func display(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case bool:
		if typed {
			return "On"
		}

		return ""
	case float64:
		if typed == 0 {
			return ""
		}

		return fmt.Sprint(typed)
	case []any:
		parts := make([]string, 0, len(typed))

		for _, part := range typed {
			parts = append(parts, display(part))
		}

		return strings.Join(parts, ", ")
	}

	return fmt.Sprint(value)
}

func label(name string) string {
	if friendly, found := fieldNames[name]; found {
		return friendly
	}

	return name
}
