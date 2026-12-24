package backup

import (
	"encoding/base32"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/northlighthq/windgate/internal/core/secure"
	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	Extension   = ".windgate"
	MinPassword = 12

	fileFormat   = "windgate-export"
	fileVersion  = 3
	borealFormat = "boreal-export"

	kdfTime   = 4
	kdfMemory = 128 * 1024
)

var (
	ErrNotExport     = errors.New("this isn't a Windgate export file")
	ErrNewerVersion  = errors.New("this export was made by a newer version of Windgate")
	ErrWrongPassword = errors.New("wrong password, or the file is damaged")
	ErrShortPassword = errors.New("the password must be at least 12 characters long")

	LegacyExtensions = []string{".boreal"}

	formatAAD = map[string][]byte{
		fileFormat:   []byte("windgate-export-v3"),
		borealFormat: []byte("boreal-export-v3"),
	}
)

type Selection struct {
	Hosts      bool
	Keys       bool
	Secrets    bool
	Forwards   bool
	Snippets   bool
	KnownHosts bool
}

type file struct {
	Format  string     `json:"format"`
	Version int        `json:"version"`
	Created time.Time  `json:"created"`
	KDF     secure.KDF `json:"kdf"`
	Data    []byte     `json:"data"`
}

func (file file) aad() []byte {
	return formatAAD[file.Format]
}

func Filter(data vault.Data, selection Selection) vault.Data {
	out := vault.Data{Version: data.Version}

	if selection.Hosts {
		out.Hosts = data.Hosts
		out.Folders = data.Folders
	}

	if selection.Keys {
		out.Keys = data.Keys
	}

	if selection.Hosts && selection.Forwards {
		out.Forwards = data.Forwards
	}

	if selection.Snippets {
		out.Snippets = data.Snippets
	}

	if selection.KnownHosts {
		out.KnownHosts = data.KnownHosts
	}

	if selection.Secrets {
		return out
	}

	hosts := make([]vault.Host, len(out.Hosts))

	for index, host := range out.Hosts {
		host.Password = ""
		hosts[index] = host
	}

	keys := make([]vault.Key, len(out.Keys))

	for index, key := range out.Keys {
		key.Passphrase = ""
		keys[index] = key
	}

	out.Hosts, out.Keys = hosts, keys
	return out
}

func Export(data vault.Data, selection Selection, password string) ([]byte, error) {
	if len([]rune(password)) < MinPassword {
		return nil, ErrShortPassword
	}

	plain, err := json.Marshal(Filter(data, selection))

	if err != nil {
		return nil, err
	}

	defer secure.Wipe(plain)

	kdf := secure.NewKDF(kdfTime, kdfMemory)
	key, err := kdf.Key(password)

	if err != nil {
		return nil, err
	}

	defer secure.Wipe(key)

	sealed, err := secure.Seal(key, plain, formatAAD[fileFormat])

	if err != nil {
		return nil, err
	}

	return json.MarshalIndent(file{Format: fileFormat, Version: fileVersion, Created: time.Now().UTC(), KDF: kdf, Data: sealed}, "", "  ")
}

func Import(raw []byte, password string) (vault.Data, error) {
	file, err := parse(raw)

	if err != nil {
		return vault.Data{}, err
	}

	key, err := file.KDF.Key(password)

	if err != nil {
		return vault.Data{}, err
	}

	defer secure.Wipe(key)

	plain, err := secure.Open(key, file.Data, file.aad())

	if err != nil {
		return vault.Data{}, ErrWrongPassword
	}

	defer secure.Wipe(plain)

	return decode(plain)
}

func parse(raw []byte) (file, error) {
	var saved file

	if json.Unmarshal(raw, &saved) != nil {
		return file{}, ErrNotExport
	}

	if _, known := formatAAD[saved.Format]; !known {
		return file{}, ErrNotExport
	}

	if saved.Version > fileVersion {
		return file{}, ErrNewerVersion
	}

	return saved, nil
}

func decode(plain []byte) (vault.Data, error) {
	var data vault.Data

	if err := json.Unmarshal(plain, &data); err != nil {
		return vault.Data{}, ErrNotExport
	}

	return data, nil
}

func GeneratePassword() string {
	text := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secure.Random(15))
	text = strings.ToLower(text)

	var groups []string

	for len(text) > 0 {
		count := min(6, len(text))
		groups = append(groups, text[:count])
		text = text[count:]
	}

	return strings.Join(groups, "-")
}
