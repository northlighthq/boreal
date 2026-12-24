package instance

import (
	"encoding/json"
	"net"
	"slices"
	"testing"
)

func TestReceive(t *testing.T) {
	for _, test := range []struct {
		token string
		ok    bool
	}{{"secret", true}, {"wrong", false}} {
		client, server := net.Pipe()

		go func() {
			json.NewEncoder(client).Encode(message{Token: test.token, Args: []string{"ssh", "host"}})
			client.Close()
		}()

		args, err := receive(server, "secret")
		server.Close()

		if (err == nil) != test.ok {
			t.Fatalf("token %q: err = %v", test.token, err)
		}

		if test.ok && !slices.Equal(args, []string{"ssh", "host"}) {
			t.Fatalf("args = %q", args)
		}
	}
}
