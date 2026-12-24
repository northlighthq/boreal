package google

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"

	"golang.org/x/oauth2"

	"github.com/northlighthq/windgate/internal/core/secure"
)

const (
	loopbackAddress = "127.0.0.1:0"
	stateSize       = 24
	promptConsent   = "consent"
	doneTitle       = "Signed in to Windgate"
	failedTitle     = "Windgate couldn't sign you in"
	donePage        = `<!doctype html><meta charset="utf-8"><title>%s</title><body style="margin:0;height:100vh;display:grid;place-items:center;background:#0b0c0e;color:#e6e7ea;font:15px system-ui,sans-serif"><div style="text-align:center"><h1 style="font-size:20px;font-weight:600;margin:0 0 8px">%s</h1><p style="color:#8b8e96;margin:0">%s</p></div>`
)

var (
	ErrNotConfigured = errors.New("google: sign-in isn't set up in this build")
	ErrDenied        = errors.New("google: sign-in was cancelled")
	ErrNoRefresh     = errors.New("google: google didn't grant offline access")
)

type callback struct {
	code string
	err  error
}

func SignIn(ctx context.Context, openBrowser func(string)) (string, error) {
	if !Configured() {
		return "", ErrNotConfigured
	}

	listener, err := net.Listen("tcp", loopbackAddress)

	if err != nil {
		return "", fmt.Errorf("google: listen: %w", err)
	}

	defer listener.Close()
	redirect := "http://" + listener.Addr().String() + "/"
	cfg := config(redirect)
	state := base64.RawURLEncoding.EncodeToString(secure.Random(stateSize))
	verifier := oauth2.GenerateVerifier()
	results := make(chan callback, 1)

	server := &http.Server{Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		result := callbackFrom(query.Get("state"), state, query.Get("code"), query.Get("error"))
		title, detail := doneTitle, "You can close this tab and go back to Windgate."

		if result.err != nil {
			title, detail = failedTitle, "Close this tab and try again from Windgate."
		}

		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(response, donePage, title, title, detail)

		select {
		case results <- result:
		default:
		}
	})}

	go server.Serve(listener)
	defer server.Close()

	openBrowser(cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", promptConsent), oauth2.S256ChallengeOption(verifier)))

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case result := <-results:
		if result.err != nil {
			return "", result.err
		}

		token, err := cfg.Exchange(ctx, result.code, oauth2.VerifierOption(verifier))

		if err != nil {
			return "", fmt.Errorf("google: exchange: %w", err)
		}

		if token.RefreshToken == "" {
			return "", ErrNoRefresh
		}

		return token.RefreshToken, nil
	}
}

func callbackFrom(gotState, wantState, code, denial string) callback {
	if subtle.ConstantTimeCompare([]byte(gotState), []byte(wantState)) != 1 {
		return callback{err: errors.New("google: sign-in response didn't match")}
	}

	if denial != "" || code == "" {
		return callback{err: ErrDenied}
	}

	return callback{code: code}
}
