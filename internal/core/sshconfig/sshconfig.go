package sshconfig

import (
	"bufio"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const (
	maxIncludeDepth = 16
	defaultPort     = 22
	none            = "none"
)

const (
	keyHost           = "host"
	keyMatch          = "match"
	keyInclude        = "include"
	keyHostName       = "hostname"
	keyUser           = "user"
	keyPort           = "port"
	keyIdentityFile   = "identityfile"
	keyCertificate    = "certificatefile"
	keyIdentitiesOnly = "identitiesonly"
	keyForwardAgent   = "forwardagent"
	keyIdentityAgent  = "identityagent"
	keyProxyJump      = "proxyjump"
	keyProxyCommand   = "proxycommand"
)

var supported = map[string]struct{}{
	keyHostName:       {},
	keyUser:           {},
	keyPort:           {},
	keyIdentityFile:   {},
	keyCertificate:    {},
	keyIdentitiesOnly: {},
	keyForwardAgent:   {},
	keyIdentityAgent:  {},
	keyProxyJump:      {},
	keyProxyCommand:   {},
}

var directiveNames = map[string]string{
	"addkeystoagent":           "AddKeysToAgent",
	"canonicalizehostname":     "CanonicalizeHostname",
	"compression":              "Compression",
	"controlmaster":            "ControlMaster",
	"controlpath":              "ControlPath",
	"controlpersist":           "ControlPersist",
	"dynamicforward":           "DynamicForward",
	"loglevel":                 "LogLevel",
	"localforward":             "LocalForward",
	"pubkeyacceptedkeytypes":   "PubkeyAcceptedKeyTypes",
	"pubkeyacceptedalgorithms": "PubkeyAcceptedAlgorithms",
	"remoteforward":            "RemoteForward",
	"requesttty":               "RequestTTY",
	"sendenv":                  "SendEnv",
	"serveralivecountmax":      "ServerAliveCountMax",
	"serveraliveinterval":      "ServerAliveInterval",
	"setenv":                   "SetEnv",
	"stricthostkeychecking":    "StrictHostKeyChecking",
	"usekeychain":              "UseKeychain",
	"userknownhostsfile":       "UserKnownHostsFile",
}

type Entry struct {
	Alias          string
	HostName       string
	User           string
	Port           int
	Identity       string
	Certificate    string
	IdentitiesOnly bool
	ForwardAgent   bool
	Agent          string
	ProxyCommand   string
	Jump           []string
}

type Skipped struct {
	Name  string
	Count int
}

type Result struct {
	Entries []Entry
	Skipped []Skipped
}

type state struct {
	alias string
	entry Entry
	set   map[string]bool
}

type cond func(host *state) bool

type rule struct {
	conds []cond
	key   string
	args  []string
}

type parser struct {
	home    string
	rules   []rule
	aliases []string
	skipped map[string]int
	seen    map[string]bool
}

func Parse(path string) (Result, error) {
	home, _ := os.UserHomeDir()
	reading := &parser{home: home, skipped: map[string]int{}, seen: map[string]bool{}}

	if err := reading.file(path, nil, 0); err != nil {
		return Result{}, err
	}

	res := Result{}

	for _, alias := range reading.aliases {
		res.Entries = append(res.Entries, reading.resolve(alias))
	}

	for name, count := range reading.skipped {
		res.Skipped = append(res.Skipped, Skipped{Name: name, Count: count})
	}

	sort.Slice(res.Skipped, func(index, next int) bool { return res.Skipped[index].Name < res.Skipped[next].Name })
	return res, nil
}

func (parser *parser) file(path string, outer []cond, depth int) error {
	file, err := os.Open(path)

	if err != nil {
		return err
	}

	defer file.Close()

	cur := outer
	sc := bufio.NewScanner(file)

	for sc.Scan() {
		key, args := split(sc.Text())

		if key == "" {
			continue
		}

		switch key {
		case keyHost:
			cur = append(slices.Clip(outer), parser.hostCond(args))
		case keyMatch:
			cur = append(slices.Clip(outer), parser.matchCond(args))
		case keyInclude:
			parser.include(args, cur, depth)
		default:
			parser.directive(key, args, cur)
		}
	}

	return sc.Err()
}

func (parser *parser) directive(key string, args []string, conds []cond) {
	if len(args) == 0 {
		return
	}

	if _, ok := supported[key]; !ok {
		parser.skip(name(key))
		return
	}

	parser.rules = append(parser.rules, rule{conds: conds, key: key, args: args})
}

func (parser *parser) include(args []string, conds []cond, depth int) {
	if depth >= maxIncludeDepth {
		parser.skip("Include (nested too deep)")
		return
	}

	for _, pattern := range args {
		pattern = ExpandHome(pattern)

		if !filepath.IsAbs(pattern) {
			pattern = filepath.Join(parser.home, ".ssh", pattern)
		}

		matches, err := filepath.Glob(pattern)

		if err != nil {
			parser.skip("Include " + pattern)
			continue
		}

		sort.Strings(matches)

		for _, match := range matches {
			if err := parser.file(match, conds, depth+1); err != nil {
				parser.skip("Include " + match)
			}
		}
	}
}

func (parser *parser) hostCond(patterns []string) cond {
	for _, pat := range patterns {
		if strings.ContainsAny(pat, "*?!") || parser.seen[pat] {
			continue
		}

		parser.seen[pat] = true
		parser.aliases = append(parser.aliases, pat)
	}

	return func(state *state) bool { return matchList(state.alias, patterns) }
}

func (parser *parser) matchCond(args []string) cond {
	var conds []cond

	for index := 0; index < len(args); index++ {
		crit := strings.ToLower(args[index])
		negate := strings.HasPrefix(crit, "!")
		crit = strings.TrimPrefix(crit, "!")

		var condition cond

		switch crit {
		case "all":
			condition = func(*state) bool { return true }
		case "final":
			condition = func(*state) bool { return true }
		case "canonical":
			condition = func(*state) bool { return false }
		case "host", "originalhost", "user", "localuser":
			if index+1 >= len(args) {
				parser.skip("Match " + crit)
				return func(*state) bool { return false }
			}

			index++
			condition = criterion(crit, strings.Split(args[index], ","))
		default:
			parser.skip("Match " + crit)

			if index+1 < len(args) {
				index++
			}

			condition = func(*state) bool { return false }
		}

		if negate {
			inner := condition
			condition = func(state *state) bool { return !inner(state) }
		}

		conds = append(conds, condition)
	}

	return func(state *state) bool { return all(conds, state) }
}

func criterion(kind string, patterns []string) cond {
	return func(state *state) bool {
		switch kind {
		case "host":
			host := state.entry.HostName

			if host == "" {
				host = state.alias
			}

			return matchList(host, patterns)
		case "originalhost":
			return matchList(state.alias, patterns)
		case "user":
			return matchList(state.entry.User, patterns)
		default:
			return matchList(localUser(), patterns)
		}
	}
}

func (parser *parser) skip(name string) {
	parser.skipped[name]++
}

func (parser *parser) resolve(alias string) Entry {
	current := &state{alias: alias, entry: Entry{Alias: alias}, set: map[string]bool{}}

	for _, rule := range parser.rules {
		if !all(rule.conds, current) {
			continue
		}

		current.apply(rule.key, rule.args)
	}

	entry := current.entry

	if entry.Port == 0 {
		entry.Port = defaultPort
	}

	host := entry.HostName

	if host == "" {
		host = alias
	}

	entry.HostName = expand(entry.HostName, map[byte]string{'h': alias, 'n': alias})
	vars := tokens(alias, host, entry.User, entry.Port)
	entry.Identity = ExpandHome(expand(entry.Identity, vars))
	entry.Certificate = ExpandHome(expand(entry.Certificate, vars))
	return entry
}

func (state *state) apply(key string, args []string) {
	slot := key

	if key == keyProxyCommand {
		slot = keyProxyJump
	}

	if state.set[slot] {
		return
	}

	state.set[slot] = true
	val := args[0]

	switch key {
	case keyHostName:
		state.entry.HostName = val
	case keyUser:
		state.entry.User = val
	case keyPort:
		number, err := strconv.Atoi(val)

		if err != nil || number <= 0 || number > 65535 {
			state.set[slot] = false
			return
		}

		state.entry.Port = number
	case keyIdentityFile:
		if !strings.EqualFold(val, none) {
			state.entry.Identity = val
		}
	case keyCertificate:
		if !strings.EqualFold(val, none) {
			state.entry.Certificate = val
		}
	case keyIdentitiesOnly:
		state.entry.IdentitiesOnly = yes(val)
	case keyForwardAgent:
		state.entry.ForwardAgent = yes(val)
	case keyIdentityAgent:
		state.entry.Agent = val
	case keyProxyJump:
		if strings.EqualFold(val, none) {
			return
		}

		for hop := range strings.SplitSeq(val, ",") {
			if hop = strings.TrimSpace(hop); hop != "" {
				state.entry.Jump = append(state.entry.Jump, hop)
			}
		}
	case keyProxyCommand:
		if strings.EqualFold(val, none) {
			return
		}

		state.entry.ProxyCommand = strings.Join(args, " ")
	}
}

func all(conds []cond, state *state) bool {
	for _, cond := range conds {
		if !cond(state) {
			return false
		}
	}

	return true
}

func split(line string) (string, []string) {
	line = strings.TrimSpace(line)

	if line == "" || strings.HasPrefix(line, "#") {
		return "", nil
	}

	end := strings.IndexAny(line, " \t=")

	if end < 0 {
		return strings.ToLower(line), nil
	}

	key := strings.ToLower(line[:end])
	rest := strings.TrimLeft(line[end:], " \t")
	rest = strings.TrimLeft(strings.TrimPrefix(rest, "="), " \t")
	return key, fields(rest)
}

func fields(text string) []string {
	var out []string
	var second strings.Builder
	quoted, inWord := false, false

	for _, letter := range text {
		switch {
		case letter == '"':
			quoted = !quoted
			inWord = true
		case !quoted && (letter == ' ' || letter == '\t'):
			if inWord {
				out = append(out, second.String())
				second.Reset()
				inWord = false
			}
		case !quoted && letter == '#' && !inWord:
			return out
		default:
			second.WriteRune(letter)
			inWord = true
		}
	}

	if inWord {
		out = append(out, second.String())
	}

	return out
}

func matchList(value string, patterns []string) bool {
	value = strings.ToLower(value)
	matched := false

	for _, pat := range patterns {
		pat = strings.ToLower(pat)
		neg := strings.HasPrefix(pat, "!")
		pat = strings.TrimPrefix(pat, "!")

		if !glob(pat, value) {
			continue
		}

		if neg {
			return false
		}

		matched = true
	}

	return matched
}

func glob(pattern, text string) bool {
	position, index := 0, 0
	star, mark := -1, 0

	for index < len(text) {
		switch {
		case position < len(pattern) && (pattern[position] == '?' || pattern[position] == text[index]):
			position++
			index++
		case position < len(pattern) && pattern[position] == '*':
			star, mark = position, index
			position++
		case star >= 0:
			position = star + 1
			mark++
			index = mark
		default:
			return false
		}
	}

	for position < len(pattern) && pattern[position] == '*' {
		position++
	}

	return position == len(pattern)
}

func tokens(alias, host, remoteUser string, port int) map[byte]string {
	home, _ := os.UserHomeDir()
	local, _ := os.Hostname()

	return map[byte]string{
		'd': home,
		'h': host,
		'l': local,
		'n': alias,
		'p': strconv.Itoa(port),
		'r': remoteUser,
		'u': localUser(),
	}
}

func expand(text string, vars map[byte]string) string {
	if text == "" {
		return text
	}

	var second strings.Builder

	for index := 0; index < len(text); index++ {
		if text[index] != '%' || index+1 >= len(text) {
			second.WriteByte(text[index])
			continue
		}

		index++

		if text[index] == '%' {
			second.WriteByte('%')
			continue
		}

		if value, ok := vars[text[index]]; ok {
			second.WriteString(value)
			continue
		}

		second.WriteByte('%')
		second.WriteByte(text[index])
	}

	return second.String()
}

func localUser() string {
	account, err := user.Current()

	if err != nil {
		return ""
	}

	_, name, ok := strings.Cut(account.Username, `\`)

	if ok {
		return name
	}

	return account.Username
}

func yes(value string) bool {
	return strings.EqualFold(value, "yes") || strings.EqualFold(value, "true")
}

func name(key string) string {
	if name, ok := directiveNames[key]; ok {
		return name
	}

	return key
}

func ExpandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[1:])
	}

	return path
}

func Format(entries []Entry) string {
	var text strings.Builder

	for index, entry := range entries {
		if index > 0 {
			text.WriteString("\n")
		}

		text.WriteString("Host " + word(entry.Alias) + "\n")
		text.WriteString("    HostName " + word(entry.HostName) + "\n")

		if entry.User != "" {
			text.WriteString("    User " + word(entry.User) + "\n")
		}

		if entry.Port != 0 && entry.Port != defaultPort {
			text.WriteString("    Port " + strconv.Itoa(entry.Port) + "\n")
		}

		if entry.Identity != "" {
			text.WriteString("    IdentityFile " + quoted(entry.Identity) + "\n")
		}

		if entry.IdentitiesOnly {
			text.WriteString("    IdentitiesOnly yes\n")
		}

		if entry.ForwardAgent {
			text.WriteString("    ForwardAgent yes\n")
		}

		if entry.Agent != "" {
			text.WriteString("    IdentityAgent " + quoted(entry.Agent) + "\n")
		}

		if len(entry.Jump) > 0 {
			hops := make([]string, len(entry.Jump))

			for index, item := range entry.Jump {
				hops[index] = word(item)
			}

			text.WriteString("    ProxyJump " + strings.Join(hops, ",") + "\n")
		}

		if entry.ProxyCommand != "" && len(entry.Jump) == 0 {
			text.WriteString("    ProxyCommand " + line(entry.ProxyCommand) + "\n")
		}
	}

	return text.String()
}

func Alias(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(letter rune) bool {
		return !(letter >= 'a' && letter <= 'z' || letter >= '0' && letter <= '9' || letter == '.' || letter == '_' || letter == '-')
	})

	if len(words) == 0 {
		return "host"
	}

	return strings.Join(words, "-")
}

func word(text string) string {
	return strings.Map(func(letter rune) rune {
		if letter <= ' ' || letter == 0x7f || letter == '"' || letter == '\'' || letter == '#' || letter == ',' {
			return -1
		}

		return letter
	}, text)
}

func line(text string) string {
	return strings.Map(func(letter rune) rune {
		if letter < ' ' || letter == 0x7f {
			return -1
		}

		return letter
	}, text)
}

func quoted(text string) string {
	return `"` + strings.Map(func(letter rune) rune {
		if letter < ' ' || letter == 0x7f || letter == '"' {
			return -1
		}

		return letter
	}, text) + `"`
}
