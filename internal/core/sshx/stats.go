package sshx

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
)

const (
	maxStatsOutput = 256 * 1024
	maxStatsText   = 128
)

const statsCommand = `cat /proc/stat /proc/meminfo /proc/uptime /proc/loadavg /proc/net/dev 2>/dev/null; echo '@@df'; df -kP / 2>/dev/null | tail -1; echo '@@os'; uname -sr; hostname; grep -m1 PRETTY_NAME /etc/os-release 2>/dev/null`

type Stats struct {
	CPU                  float64
	Cores                int
	MemUsed              uint64
	MemTotal             uint64
	DiskUsed             uint64
	DiskTotal            uint64
	Load1, Load5, Load15 float64
	SwapUsed, SwapTotal  uint64
	DiskAvail            uint64
	RxTotal, TxTotal     uint64
	OS, Kernel, Hostname string
	Uptime               time.Duration
	RxRate               float64
	TxRate               float64
}

var ErrNoStats = errors.New("stats: the server has no /proc")

type raw struct {
	at             time.Time
	cpuTotal, idle uint64
	rx, tx         uint64
	stats          Stats
}

type Sampler struct {
	prev *raw
}

func (sampler *Sampler) Sample(client *Client) (Stats, error) {
	sess, err := client.NewSession()

	if err != nil {
		return Stats{}, err
	}

	defer sess.Close()
	stdout, err := sess.StdoutPipe()

	if err != nil {
		return Stats{}, err
	}

	if err := sess.Start(statsCommand); err != nil {
		return Stats{}, err
	}

	out, err := io.ReadAll(io.LimitReader(stdout, maxStatsOutput))

	if err != nil && len(out) == 0 {
		return Stats{}, err
	}

	raw, err := parseStats(out)

	if err != nil {
		return Stats{}, err
	}

	raw.at = time.Now()

	st := raw.stats
	st.CPU, st.RxRate, st.TxRate = -1, -1, -1

	if sample := sampler.prev; sample != nil {
		if dt := raw.cpuTotal - sample.cpuTotal; dt > 0 && raw.cpuTotal >= sample.cpuTotal {
			st.CPU = 1 - float64(raw.idle-sample.idle)/float64(dt)
		}

		if secs := raw.at.Sub(sample.at).Seconds(); secs > 0 && raw.rx >= sample.rx && raw.tx >= sample.tx {
			st.RxRate = float64(raw.rx-sample.rx) / secs
			st.TxRate = float64(raw.tx-sample.tx) / secs
		}
	}

	sampler.prev = raw
	return st, nil
}

func parseStats(out []byte) (*raw, error) {
	sample := &raw{}
	var memAvail, swapFree uint64
	sawCPU := false
	section := ""
	osLine := 0

	sc := bufio.NewScanner(bytes.NewReader(out))

	for sc.Scan() {
		line := sc.Text()
		fields := strings.Fields(line)

		if len(fields) == 0 {
			continue
		}

		switch {
		case fields[0] == "@@df" || fields[0] == "@@os":
			section = fields[0]
		case section == "@@df":
			if len(fields) >= 4 {
				sample.stats.DiskTotal = atou(fields[1]) * 1024
				sample.stats.DiskUsed = atou(fields[2]) * 1024
				sample.stats.DiskAvail = atou(fields[3]) * 1024
			}
		case section == "@@os":
			switch {
			case strings.HasPrefix(line, "PRETTY_NAME="):
				sample.stats.OS = clip(strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`))
			case osLine == 0:
				sample.stats.Kernel = clip(line)
			case osLine == 1:
				sample.stats.Hostname = clip(line)
			}

			osLine++
		case fields[0] == "cpu":
			sawCPU = true

			for index, value := range fields[1:] {
				count := atou(value)
				sample.cpuTotal += count

				if index == 3 || index == 4 {
					sample.idle += count
				}
			}
		case strings.HasPrefix(fields[0], "cpu"):
			sample.stats.Cores++
		case len(fields) >= 2 && fields[0] == "MemTotal:":
			sample.stats.MemTotal = atou(fields[1]) * 1024
		case len(fields) >= 2 && fields[0] == "MemAvailable:":
			memAvail = atou(fields[1]) * 1024
		case len(fields) >= 2 && fields[0] == "SwapTotal:":
			sample.stats.SwapTotal = atou(fields[1]) * 1024
		case len(fields) >= 2 && fields[0] == "SwapFree:":
			swapFree = atou(fields[1]) * 1024
		case len(fields) == 2 && isFloat(fields[0]) && isFloat(fields[1]):
			secs, _ := strconv.ParseFloat(fields[0], 64)
			sample.stats.Uptime = time.Duration(secs) * time.Second
		case len(fields) == 5 && strings.Contains(fields[3], "/"):
			sample.stats.Load1, _ = strconv.ParseFloat(fields[0], 64)
			sample.stats.Load5, _ = strconv.ParseFloat(fields[1], 64)
			sample.stats.Load15, _ = strconv.ParseFloat(fields[2], 64)
		case strings.Contains(fields[0], ":") && !strings.HasPrefix(fields[0], "lo:"):
			name, rest, _ := strings.Cut(line, ":")

			if strings.TrimSpace(name) == "" || strings.HasSuffix(fields[0], "Inter-|") {
				continue
			}

			nf := strings.Fields(rest)

			if len(nf) >= 9 {
				sample.rx += atou(nf[0])
				sample.tx += atou(nf[8])
			}
		}
	}

	if !sawCPU {
		return nil, ErrNoStats
	}

	if sample.stats.MemTotal > memAvail {
		sample.stats.MemUsed = sample.stats.MemTotal - memAvail
	}

	if sample.stats.SwapTotal > swapFree {
		sample.stats.SwapUsed = sample.stats.SwapTotal - swapFree
	}

	sample.stats.RxTotal, sample.stats.TxTotal = sample.rx, sample.tx
	return sample, nil
}

func atou(text string) uint64 {
	number, _ := strconv.ParseUint(text, 10, 64)
	return number
}

func isFloat(text string) bool {
	_, err := strconv.ParseFloat(text, 64)
	return err == nil && strings.Contains(text, ".")
}

func clip(text string) string {
	if letters := []rune(text); len(letters) > maxStatsText {
		return string(letters[:maxStatsText])
	}

	return text
}
