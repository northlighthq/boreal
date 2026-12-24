package urlhandler

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	Supported    = true
	Hint         = "If another app keeps opening them, choose Windgate in Windows Settings › Default apps."
	appName      = "Windgate"
	classesKey   = `Software\Classes\`
	capabilities = `Software\Northlight\Windgate\Capabilities`
	registered   = `Software\RegisteredApplications`
	commandPath  = `\shell\open\command`
	progPrefix   = "Windgate."
)

var schemes = []string{"ssh", "sftp"}

func command() (string, string, error) {
	exe, err := os.Executable()

	if err != nil {
		return "", "", err
	}

	exe, err = filepath.Abs(exe)

	if err != nil {
		return "", "", err
	}

	return exe, `"` + exe + `" "%1"`, nil
}

func Registered() bool {
	exe, _, err := command()

	if err != nil {
		return false
	}

	for _, scheme := range schemes {
		if !ours(classesKey+scheme+commandPath, exe) {
			return false
		}
	}

	return true
}

func Set(enabled bool) error {
	if !enabled {
		return unregister()
	}

	exe, cmd, err := command()

	if err != nil {
		return err
	}

	for _, scheme := range schemes {
		if err := writeClass(classesKey+scheme, "URL:"+strings.ToUpper(scheme)+" Protocol", exe, cmd, true); err != nil {
			return err
		}

		if err := writeClass(classesKey+progPrefix+scheme, appName+" "+strings.ToUpper(scheme)+" link", exe, cmd, false); err != nil {
			return err
		}
	}

	return writeCapabilities()
}

func writeClass(path, name, exe, cmd string, protocol bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)

	if err != nil {
		return err
	}

	key.SetStringValue("", name)

	if protocol {
		key.SetStringValue("URL Protocol", "")
	}

	key.Close()

	if err := setDefault(path+`\DefaultIcon`, exe+",0"); err != nil {
		return err
	}

	return setDefault(path+commandPath, cmd)
}

func writeCapabilities() error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, capabilities, registry.SET_VALUE)

	if err != nil {
		return err
	}

	key.SetStringValue("ApplicationName", appName)
	key.SetStringValue("ApplicationDescription", "SSH and SFTP client")
	key.Close()

	urls, _, err := registry.CreateKey(registry.CURRENT_USER, capabilities+`\URLAssociations`, registry.SET_VALUE)

	if err != nil {
		return err
	}

	for _, scheme := range schemes {
		urls.SetStringValue(scheme, progPrefix+scheme)
	}

	urls.Close()

	apps, _, err := registry.CreateKey(registry.CURRENT_USER, registered, registry.SET_VALUE)

	if err != nil {
		return err
	}

	defer apps.Close()

	return apps.SetStringValue(appName, capabilities)
}

func setDefault(path, value string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)

	if err != nil {
		return err
	}

	defer key.Close()

	return key.SetStringValue("", value)
}

func unregister() error {
	exe, _, err := command()

	if err != nil {
		return err
	}

	for _, scheme := range schemes {
		if ours(classesKey+scheme+commandPath, exe) {
			deleteTree(classesKey + scheme)
		}

		deleteTree(classesKey + progPrefix + scheme)
	}

	deleteTree(capabilities)

	if apps, err := registry.OpenKey(registry.CURRENT_USER, registered, registry.SET_VALUE); err == nil {
		apps.DeleteValue(appName)
		apps.Close()
	}

	return nil
}

func ours(path, exe string) bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)

	if err != nil {
		return false
	}

	defer key.Close()

	value, _, err := key.GetStringValue("")
	return err == nil && strings.Contains(strings.ToLower(value), strings.ToLower(exe))
}

func deleteTree(path string) {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.ENUMERATE_SUB_KEYS)

	if err != nil {
		return
	}

	subs, _ := key.ReadSubKeyNames(-1)
	key.Close()

	for _, sub := range subs {
		deleteTree(path + `\` + sub)
	}

	registry.DeleteKey(registry.CURRENT_USER, path)
}
