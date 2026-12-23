package google

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/northlighthq/windgate/internal/core/vault"
)

const (
	userInfoURL    = "https://openidconnect.googleapis.com/v1/userinfo"
	pictureSize    = "=s192-c"
	maxPictureSize = 1 << 20
)

type userInfo struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Picture string `json:"picture"`
}

func FetchAccount(ctx context.Context, refresh string) (vault.Account, error) {
	client := Client(ctx, refresh)
	var info userInfo

	if err := getJSON(ctx, client, userInfoURL, &info); err != nil {
		return vault.Account{}, fmt.Errorf("google: profile: %w", err)
	}

	account := vault.Account{Provider: Provider, Name: info.Name, Email: info.Email, Refresh: refresh}

	if info.Picture != "" {
		account.Picture = fetchPicture(ctx, client, sized(info.Picture))
	}

	return account, nil
}

func sized(url string) string {
	if cut := strings.LastIndex(url, "="); cut > strings.LastIndex(url, "/") {
		url = url[:cut]
	}

	return url + pictureSize
}

func fetchPicture(ctx context.Context, client *http.Client, url string) []byte {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		return nil
	}

	response, err := client.Do(request)

	if err != nil {
		return nil
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil
	}

	picture, err := io.ReadAll(io.LimitReader(response.Body, maxPictureSize))

	if err != nil {
		return nil
	}

	return picture
}

func getJSON(ctx context.Context, client *http.Client, url string, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		return err
	}

	response, err := client.Do(request)

	if err != nil {
		return err
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("status %s", response.Status)
	}

	return json.NewDecoder(response.Body).Decode(into)
}
