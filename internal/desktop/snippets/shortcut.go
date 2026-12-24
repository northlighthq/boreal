package snippets

import (
	"errors"
	"strconv"
	"strings"

	"gioui.org/io/key"

	"github.com/northlighthq/windgate/internal/common/keys"
)

var (
	errNoKey      = errors.New("Add a key, like Ctrl+Alt+F or F23.")
	errBadKey     = errors.New("Use a letter, a digit or a function key from F1 to F24.")
	errNeedMod    = errors.New("Letters and digits need Alt or Cmd, so they don't steal terminal keys.")
	errReserved   = errors.New("Windgate or the terminal already uses this shortcut.")
	errBadTrigger = errors.New("A trigger needs at least 2 characters and no spaces, like ;;firewall.")
)

type Binding struct {
	Name key.Name
	Mods key.Modifiers
}

var modNames = []struct {
	mod  key.Modifiers
	name string
}{
	{key.ModCtrl, "Ctrl"},
	{key.ModAlt, "Alt"},
	{key.ModShift, "Shift"},
	{key.ModCommand, "Cmd"},
	{key.ModSuper, "Super"},
}

var modAliases = map[string]key.Modifiers{
	"ctrl": key.ModCtrl, "control": key.ModCtrl,
	"alt": key.ModAlt, "option": key.ModAlt, "opt": key.ModAlt,
	"shift": key.ModShift,
	"cmd":   key.ModCommand, "command": key.ModCommand,
	"super": key.ModSuper, "win": key.ModSuper, "meta": key.ModSuper,
}

func ParseShortcut(text string) (Binding, error) {
	var binding Binding

	for _, part := range strings.Split(text, "+") {
		part = strings.TrimSpace(part)

		if part == "" {
			continue
		}

		if modifier, ok := modAliases[strings.ToLower(part)]; ok {
			binding.Mods |= modifier
			continue
		}

		if binding.Name != "" {
			return Binding{}, errBadKey
		}

		name, ok := keyName(part)

		if !ok {
			return Binding{}, errBadKey
		}

		binding.Name = name
	}

	if binding.Name == "" {
		return Binding{}, errNoKey
	}

	if !binding.function() && !binding.Mods.Contain(key.ModAlt) && !binding.Mods.Contain(key.ModCommand) {
		return Binding{}, errNeedMod
	}

	if binding.reserved() {
		return Binding{}, errReserved
	}

	return binding, nil
}

func keyName(text string) (key.Name, bool) {
	up := strings.ToUpper(text)

	if len(up) == 1 && (up[0] >= 'A' && up[0] <= 'Z' || up[0] >= '0' && up[0] <= '9') {
		return key.Name(up), true
	}

	if number, err := strconv.Atoi(strings.TrimPrefix(up, "F")); err == nil && strings.HasPrefix(up, "F") && number >= 1 && number <= 24 {
		return key.Name("F" + strconv.Itoa(number)), true
	}

	return "", false
}

func (binding Binding) function() bool {
	return len(binding.Name) > 1 && binding.Name[0] == 'F'
}

func (binding Binding) reserved() bool {
	switch {
	case keys.IsApp(binding.Mods):
		return true
	case binding.Mods == key.ModAlt && len(binding.Name) == 1 && binding.Name[0] >= '1' && binding.Name[0] <= '6':
		return true
	case binding.Mods == key.ModCtrl|key.ModAlt && binding.Name == "S":
		return true
	}

	return false
}

func (binding Binding) String() string {
	var parts []string

	for _, modName := range modNames {
		if binding.Mods.Contain(modName.mod) {
			parts = append(parts, modName.name)
		}
	}

	return strings.Join(append(parts, string(binding.Name)), "+")
}

func (binding Binding) Filter() key.Filter {
	return key.Filter{Name: binding.Name, Required: binding.Mods}
}

func ValidTrigger(text string) bool {
	return len([]rune(text)) >= 2 && !strings.ContainsAny(text, " \t\r\n")
}
