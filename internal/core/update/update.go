package update

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	releasesURL = "https://api.github.com/repos/northlighthq/windgate/releases?per_page=20"
	sumsName    = "SHA256SUMS"
	sigName     = "SHA256SUMS.sig"
	maxMeta     = 1 << 20
	maxAsset    = 256 << 20
	metaTimeout = 30 * time.Second
	fileTimeout = 15 * time.Minute
)

var publicKey = mustKey("cnmQdnLN6e2VKGYEPoyYQKHVw7rDDutVbxn3TJbxt6A=")

var (
	ErrSignature = errors.New("update: the release signature doesn't match")
	ErrChecksum  = errors.New("update: the download doesn't match the signed checksum")
	ErrMissing   = errors.New("update: the release has no file for this build")
)

type Kind uint8

const (
	Installer Kind = iota
	Portable
)

type Release struct {
	Version string
	Page    string
	assets  map[string]string
}

type ghRelease struct {
	Tag    string `json:"tag_name"`
	Draft  bool   `json:"draft"`
	Page   string `json:"html_url"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func mustKey(text string) ed25519.PublicKey {
	data, err := base64.StdEncoding.DecodeString(text)

	if err != nil || len(data) != ed25519.PublicKeySize {
		panic("update: bad public key")
	}

	return ed25519.PublicKey(data)
}

func Check(ctx context.Context, current string) (Release, bool, error) {
	body, err := fetch(ctx, releasesURL, maxMeta, current)

	if err != nil {
		return Release{}, false, err
	}

	var list []ghRelease

	if err := json.Unmarshal(body, &list); err != nil {
		return Release{}, false, err
	}

	var best Release

	for _, ghRelease := range list {
		value := strings.TrimPrefix(ghRelease.Tag, "v")

		if ghRelease.Draft || !valid(value) {
			continue
		}

		assets := map[string]string{}

		for _, asset := range ghRelease.Assets {
			assets[asset.Name] = asset.URL
		}

		if assets[sumsName] == "" || assets[sigName] == "" {
			continue
		}

		if best.Version == "" || Newer(value, best.Version) {
			best = Release{Version: value, Page: ghRelease.Page, assets: assets}
		}
	}

	if best.Version == "" {
		return Release{}, false, nil
	}

	return best, Newer(best.Version, current), nil
}

func (release Release) assetName(kind Kind) string {
	return assetFor(release.Version, kind)
}

func (release Release) Download(ctx context.Context, kind Kind, dir string, progress func(done, total int64)) (string, error) {
	name := release.assetName(kind)
	url := release.assets[name]

	if url == "" {
		return "", ErrMissing
	}

	sums, err := fetch(ctx, release.assets[sumsName], maxMeta, "")

	if err != nil {
		return "", err
	}

	sig, err := fetch(ctx, release.assets[sigName], maxMeta, "")

	if err != nil {
		return "", err
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))

	if err != nil || !ed25519.Verify(publicKey, sums, raw) {
		return "", ErrSignature
	}

	want, ok := lookup(sums, name)

	if !ok {
		return "", ErrMissing
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	dst := filepath.Join(dir, name)

	if err := save(ctx, url, dst, want, progress); err != nil {
		os.Remove(dst)
		return "", err
	}

	return dst, nil
}

func lookup(sums []byte, name string) ([]byte, bool) {
	sc := bufio.NewScanner(bytes.NewReader(sums))

	for sc.Scan() {
		hash, file, ok := strings.Cut(sc.Text(), "  ")

		if !ok || strings.TrimPrefix(file, "*") != name {
			continue
		}

		data, err := hex.DecodeString(hash)

		if err != nil || len(data) != sha256.Size {
			return nil, false
		}

		return data, true
	}

	return nil, false
}

func save(ctx context.Context, url, dst string, want []byte, progress func(done, total int64)) error {
	resp, err := get(ctx, url, "", fileTimeout)

	if err != nil {
		return err
	}

	defer resp.Body.Close()

	out, err := os.Create(dst)

	if err != nil {
		return err
	}

	hash := sha256.New()
	counted := &counter{writer: io.MultiWriter(out, hash), total: resp.ContentLength, progress: progress}
	_, err = io.Copy(counted, io.LimitReader(resp.Body, maxAsset))

	if cerr := out.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return err
	}

	if !bytes.Equal(hash.Sum(nil), want) {
		return ErrChecksum
	}

	return nil
}

type counter struct {
	writer   io.Writer
	done     int64
	total    int64
	progress func(done, total int64)
}

func (counter *counter) Write(data []byte) (int, error) {
	count, err := counter.writer.Write(data)
	counter.done += int64(count)

	if counter.progress != nil {
		counter.progress(counter.done, counter.total)
	}

	return count, err
}

func fetch(ctx context.Context, url string, limit int64, current string) ([]byte, error) {
	resp, err := get(ctx, url, current, metaTimeout)

	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func get(ctx context.Context, url, current string, timeout time.Duration) (*http.Response, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, fmt.Errorf("update: refusing %q", url)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

	if err != nil {
		cancel()
		return nil, err
	}

	req.Header.Set("User-Agent", "Windgate/"+current)
	req.Header.Set("Accept", "application/vnd.github+json, application/octet-stream")
	resp, err := http.DefaultClient.Do(req)

	if err != nil {
		cancel()
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		cancel()
		return nil, fmt.Errorf("update: %s returned %s", url, resp.Status)
	}

	resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (cancelBody *cancelBody) Close() error {
	err := cancelBody.ReadCloser.Close()
	cancelBody.cancel()
	return err
}
