package google

import (
	"context"
	"net/http"
	"os"

	"golang.org/x/oauth2"
)

const (
	Provider        = "google"
	clientIDEnv     = "WINDGATE_GOOGLE_CLIENT_ID"
	clientSecretEnv = "WINDGATE_GOOGLE_CLIENT_SECRET"
	scopeAppData    = "https://www.googleapis.com/auth/drive.appdata"
	authURL         = "https://accounts.google.com/o/oauth2/auth"
	tokenURL        = "https://oauth2.googleapis.com/token"
)

var (
	ClientID     string
	ClientSecret string
)

var scopes = []string{"openid", "email", "profile", scopeAppData}

func Configured() bool {
	return clientID() != ""
}

func clientID() string {
	if ClientID != "" {
		return ClientID
	}

	return os.Getenv(clientIDEnv)
}

func clientSecret() string {
	if ClientSecret != "" {
		return ClientSecret
	}

	return os.Getenv(clientSecretEnv)
}

func config(redirect string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     clientID(),
		ClientSecret: clientSecret(),
		Endpoint:     oauth2.Endpoint{AuthURL: authURL, TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams},
		RedirectURL:  redirect,
		Scopes:       scopes,
	}
}

func Client(ctx context.Context, refresh string) *http.Client {
	return config("").Client(ctx, &oauth2.Token{RefreshToken: refresh})
}
