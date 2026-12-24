//go:build linux && !android

package keyring

import (
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	busName       = "org.freedesktop.secrets"
	servicePath   = "/org/freedesktop/secrets"
	serviceIface  = "org.freedesktop.Secret.Service"
	collectIface  = "org.freedesktop.Secret.Collection"
	itemIface     = "org.freedesktop.Secret.Item"
	promptIface   = "org.freedesktop.Secret.Prompt"
	promptTimeout = 2 * time.Minute
	noPath        = dbus.ObjectPath("/")
	appService    = "windgate"
	legacyService = "windgate"
)

type secret struct {
	Session     dbus.ObjectPath
	Params      []byte
	Value       []byte
	ContentType string
}

type client struct {
	conn    *dbus.Conn
	svc     dbus.BusObject
	session dbus.ObjectPath
}

func connect() (*client, error) {
	conn, err := dbus.ConnectSessionBus()

	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}

	service := &client{conn: conn, svc: conn.Object(busName, servicePath)}

	var out dbus.Variant
	err = service.svc.Call(serviceIface+".OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&out, &service.session)

	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}

	return service, nil
}

func (client *client) close() {
	client.conn.Object(busName, client.session).Call("org.freedesktop.Secret.Session.Close", 0)
	client.conn.Close()
}

func attributes(service, id string) map[string]string {
	return map[string]string{"application": service, "id": id}
}

func (client *client) prompt(path dbus.ObjectPath) error {
	if path == noPath || path == "" {
		return nil
	}

	rule := []dbus.MatchOption{dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(promptIface), dbus.WithMatchMember("Completed")}

	if err := client.conn.AddMatchSignal(rule...); err != nil {
		return err
	}

	defer client.conn.RemoveMatchSignal(rule...)

	signals := make(chan *dbus.Signal, 4)
	client.conn.Signal(signals)
	defer client.conn.RemoveSignal(signals)

	if err := client.conn.Object(busName, path).Call(promptIface+".Prompt", 0, "").Err; err != nil {
		return err
	}

	timeout := time.After(promptTimeout)

	for {
		select {
		case signal := <-signals:
			if signal.Path != path || len(signal.Body) < 2 {
				continue
			}

			if dismissed, _ := signal.Body[0].(bool); dismissed {
				return ErrDismissed
			}

			return nil
		case <-timeout:
			return ErrDismissed
		}
	}
}

func (client *client) unlock(paths []dbus.ObjectPath) error {
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath

	if err := client.svc.Call(serviceIface+".Unlock", 0, paths).Store(&unlocked, &prompt); err != nil {
		return err
	}

	return client.prompt(prompt)
}

func (client *client) collection() (dbus.ObjectPath, error) {
	var path dbus.ObjectPath

	if err := client.svc.Call(serviceIface+".ReadAlias", 0, "default").Store(&path); err != nil {
		return "", err
	}

	if path == noPath {
		return "", fmt.Errorf("%w: there is no default keyring", ErrUnsupported)
	}

	return path, client.unlock([]dbus.ObjectPath{path})
}

func (client *client) find(service, id string) ([]dbus.ObjectPath, error) {
	var unlocked, locked []dbus.ObjectPath

	if err := client.svc.Call(serviceIface+".SearchItems", 0, attributes(service, id)).Store(&unlocked, &locked); err != nil {
		return nil, err
	}

	if len(locked) > 0 {
		if err := client.unlock(locked); err != nil {
			return nil, err
		}
	}

	return append(unlocked, locked...), nil
}

func systemSet(service, id, label string, value []byte) error {
	client, err := connect()

	if err != nil {
		return err
	}

	defer client.close()

	coll, err := client.collection()

	if err != nil {
		return err
	}

	props := map[string]dbus.Variant{
		itemIface + ".Label":      dbus.MakeVariant(label),
		itemIface + ".Attributes": dbus.MakeVariant(attributes(service, id)),
	}

	wanted := secret{Session: client.session, Value: value, ContentType: "application/octet-stream"}

	var item, prompt dbus.ObjectPath

	if err := client.conn.Object(busName, coll).Call(collectIface+".CreateItem", 0, props, wanted, true).Store(&item, &prompt); err != nil {
		return err
	}

	return client.prompt(prompt)
}

func systemGet(service, id string) ([]byte, error) {
	client, err := connect()

	if err != nil {
		return nil, err
	}

	defer client.close()

	items, err := client.find(service, id)

	if err != nil {
		return nil, err
	}

	if len(items) == 0 {
		return nil, ErrNotFound
	}

	var wanted secret

	if err := client.conn.Object(busName, items[0]).Call(itemIface+".GetSecret", 0, client.session).Store(&wanted); err != nil {
		return nil, err
	}

	if len(wanted.Value) == 0 {
		return nil, ErrNotFound
	}

	return wanted.Value, nil
}

func systemDelete(service, id string) error {
	client, err := connect()

	if err != nil {
		return err
	}

	defer client.close()

	items, err := client.find(service, id)

	if err != nil {
		return err
	}

	var errs []error

	for _, item := range items {
		var prompt dbus.ObjectPath

		if err := client.conn.Object(busName, item).Call(itemIface+".Delete", 0).Store(&prompt); err != nil {
			errs = append(errs, err)
			continue
		}

		if err := client.prompt(prompt); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
