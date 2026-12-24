//go:build !android

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"time"

	"github.com/northlighthq/windgate/internal/core/config"
	windgate "github.com/northlighthq/windgate/internal/desktop"
)

const (
	diagInterval = 3 * time.Second
	cpuWindow    = 15 * time.Second
)

func startDiagnostics() {
	if dir, err := config.Dir(); err == nil {
		if file, err := os.OpenFile(filepath.Join(dir, "crash.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			fmt.Fprintf(file, "--- start %s (pid %d)\n", time.Now().Format(time.RFC3339), os.Getpid())
			debug.SetCrashOutput(file, debug.CrashOptions{})
		}
	}

	dir := os.Getenv("WINDGATE_DIAG")

	if dir == "" {
		return
	}

	go func() {
		for {
			tmp := filepath.Join(dir, "cpu.tmp")
			file, err := os.Create(tmp)

			if err != nil {
				return
			}

			pprof.StartCPUProfile(file)
			time.Sleep(cpuWindow)
			pprof.StopCPUProfile()
			file.Close()
			os.Rename(tmp, filepath.Join(dir, "cpu.pprof"))
		}
	}()

	go func() {
		for {
			time.Sleep(diagInterval)
			count := windgate.Frames.Swap(0)
			os.WriteFile(filepath.Join(dir, "fps.txt"), []byte(strconv.FormatFloat(float64(count)/diagInterval.Seconds(), 'f', 1, 64)), 0o644)

			if file, err := os.Create(filepath.Join(dir, "goroutines.txt")); err == nil {
				pprof.Lookup("goroutine").WriteTo(file, 2)
				file.Close()
			}

			writeMemDiag(dir)
		}
	}()
}

func writeMemDiag(dir string) {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	mb := func(end uint64) string { return strconv.FormatFloat(float64(end)/(1<<20), 'f', 1, 64) + " MB" }
	report := "heap in use: " + mb(memStats.HeapInuse) + "\n" +
		"heap allocated: " + mb(memStats.HeapAlloc) + "\n" +
		"stacks: " + mb(memStats.StackInuse) + "\n" +
		"total requested from OS: " + mb(memStats.Sys) + "\n" +
		"returned to OS: " + mb(memStats.HeapReleased) + "\n" +
		"GC: " + strconv.Itoa(int(memStats.NumGC)) + "\n"
	os.WriteFile(filepath.Join(dir, "mem.txt"), []byte(report), 0o644)

	if file, err := os.Create(filepath.Join(dir, "heap.pprof")); err == nil {
		pprof.Lookup("heap").WriteTo(file, 0)
		file.Close()
	}
}
