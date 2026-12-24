package mcp

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/northlighthq/windgate/internal/core/config"
)

const (
	LogName     = "mcp.log"
	tailBytes   = 64 << 10
	maxLogSize  = 1 << 20
	oldLogName  = "mcp.log.1"
	logFileMode = 0o600
	OutcomeOK   = "ok"
	OutcomeFail = "error"
)

type Record struct {
	Time    time.Time `json:"time"`
	Tool    string    `json:"tool"`
	Host    string    `json:"host,omitempty"`
	Key     string    `json:"key,omitempty"`
	Command string    `json:"command,omitempty"`
	Path    string    `json:"path,omitempty"`
	Tunnel  string    `json:"tunnel,omitempty"`
	Outcome string    `json:"outcome"`
	Error   string    `json:"error,omitempty"`
}

type Recorder interface {
	Record(record Record)
}

type FileLog struct {
	mu   sync.Mutex
	path string
}

func NewFileLog() (*FileLog, error) {
	dir, err := config.Dir()

	if err != nil {
		return nil, err
	}

	return &FileLog{path: filepath.Join(dir, LogName)}, nil
}

func (fileLog *FileLog) Record(record Record) {
	fileLog.mu.Lock()
	defer fileLog.mu.Unlock()

	if info, err := os.Stat(fileLog.path); err == nil && info.Size() > maxLogSize {
		os.Rename(fileLog.path, filepath.Join(filepath.Dir(fileLog.path), oldLogName))
	}

	file, err := os.OpenFile(fileLog.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, logFileMode)

	if err != nil {
		return
	}

	defer file.Close()
	data, err := json.Marshal(record)

	if err != nil {
		return
	}

	file.Write(append(data, '\n'))
}

func Recent(count int) []Record {
	dir, err := config.Dir()

	if err != nil {
		return nil
	}

	file, err := os.Open(filepath.Join(dir, LogName))

	if err != nil {
		return nil
	}

	defer file.Close()

	if info, err := file.Stat(); err == nil && info.Size() > tailBytes {
		if _, err := file.Seek(info.Size()-tailBytes, io.SeekStart); err != nil {
			return nil
		}
	}

	var all []Record
	sc := bufio.NewScanner(file)

	for sc.Scan() {
		var record Record

		if json.Unmarshal(sc.Bytes(), &record) == nil {
			all = append(all, record)
		}
	}

	if len(all) > count {
		all = all[len(all)-count:]
	}

	return all
}
