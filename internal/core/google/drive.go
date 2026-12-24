package google

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"

	"github.com/northlighthq/windgate/internal/core/cloudsync"
)

const (
	filesURL      = "https://www.googleapis.com/drive/v3/files"
	uploadURL     = "https://www.googleapis.com/upload/drive/v3/files"
	appDataFolder = "appDataFolder"
	octetStream   = "application/octet-stream"
	jsonType      = "application/json; charset=UTF-8"
	maxSyncFile   = 64 << 20
)

type Drive struct {
	client *http.Client
	fileID string
}

type driveFile struct {
	ID string `json:"id"`
}

func NewDrive(ctx context.Context, refresh string) *Drive {
	return &Drive{client: Client(ctx, refresh)}
}

func (drive *Drive) Load(ctx context.Context) ([]byte, error) {
	id, err := drive.find(ctx)

	if err != nil {
		return nil, err
	}

	if id == "" {
		return nil, cloudsync.ErrNoFile
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, filesURL+"/"+url.PathEscape(id)+"?alt=media", nil)

	if err != nil {
		return nil, err
	}

	response, err := drive.client.Do(request)

	if err != nil {
		return nil, fmt.Errorf("google: download: %w", err)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("google: download: %s", response.Status)
	}

	return io.ReadAll(io.LimitReader(response.Body, maxSyncFile))
}

func (drive *Drive) Save(ctx context.Context, sealed []byte) error {
	id, err := drive.find(ctx)

	if err != nil {
		return err
	}

	if id != "" {
		return drive.send(ctx, http.MethodPatch, uploadURL+"/"+url.PathEscape(id)+"?uploadType=media", octetStream, bytes.NewReader(sealed))
	}

	body, contentType, err := createBody(sealed)

	if err != nil {
		return err
	}

	return drive.send(ctx, http.MethodPost, uploadURL+"?uploadType=multipart&fields=id", contentType, body)
}

func (drive *Drive) find(ctx context.Context) (string, error) {
	if drive.fileID != "" {
		return drive.fileID, nil
	}

	query := url.Values{
		"spaces": {appDataFolder},
		"q":      {fmt.Sprintf("name = '%s' and trashed = false", cloudsync.FileName)},
		"fields": {"files(id)"},
	}

	var listing struct {
		Files []driveFile `json:"files"`
	}

	if err := getJSON(ctx, drive.client, filesURL+"?"+query.Encode(), &listing); err != nil {
		return "", fmt.Errorf("google: list: %w", err)
	}

	if len(listing.Files) > 0 {
		drive.fileID = listing.Files[0].ID
	}

	return drive.fileID, nil
}

func (drive *Drive) send(ctx context.Context, method, target, contentType string, body io.Reader) error {
	request, err := http.NewRequestWithContext(ctx, method, target, body)

	if err != nil {
		return err
	}

	request.Header.Set("Content-Type", contentType)
	response, err := drive.client.Do(request)

	if err != nil {
		return fmt.Errorf("google: upload: %w", err)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("google: upload: %s", response.Status)
	}

	var created driveFile

	if err := json.NewDecoder(response.Body).Decode(&created); err == nil && created.ID != "" {
		drive.fileID = created.ID
	}

	return nil
}

func createBody(sealed []byte) (io.Reader, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	metadata, err := json.Marshal(map[string]any{"name": cloudsync.FileName, "parents": []string{appDataFolder}})

	if err != nil {
		return nil, "", err
	}

	for _, part := range []struct {
		contentType string
		content     []byte
	}{{jsonType, metadata}, {octetStream, sealed}} {
		field, err := writer.CreatePart(textproto.MIMEHeader{"Content-Type": {part.contentType}})

		if err != nil {
			return nil, "", err
		}

		field.Write(part.content)
	}

	if err := writer.Close(); err != nil {
		return nil, "", err
	}

	return &body, "multipart/related; boundary=" + writer.Boundary(), nil
}
