package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

var errCancelled = errors.New("cancelled")

func minPositive(a, b int) int {
	if a == 0 || b < a {
		return b
	}
	return a
}

// Leave room for the desktop and other processes. A cgroup may be tighter
// than the host. This is an admission estimate, not a hard allocator limit.
func memoryBudget() int64 {
	budget := int64(3 << 30)
	data, _ := os.ReadFile("/proc/meminfo")
	for _, line := range strings.Split(string(data), "\n") {
		var kb int64
		if _, err := fmt.Sscanf(line, "MemAvailable: %d", &kb); err == nil {
			budget = min(budget, kb*512)
			break
		}
	}
	read := func(name string) int64 {
		b, _ := os.ReadFile("/sys/fs/cgroup/" + name)
		n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		return n
	}
	if limit := read("memory.max"); limit > 0 {
		budget = min(budget, (limit-read("memory.current"))*3/4)
	}
	return budget
}

func estimate(path string) int64 {
	f, err := openInput(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0
	}
	if strings.EqualFold(filepath.Ext(path), ".webp") {
		var header [64]byte
		n, _ := f.Read(header[:])
		w, h, _, err := webPFeatures(header[:n])
		if err != nil {
			return 512 << 20
		}
		return 32<<20 + info.Size() + int64(w)*int64(h)*20
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		return 0
	}
	if format == "gif" {
		return 384 << 20
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if pixels > maxImagePixels {
		return 0
	}
	return 32<<20 + pixels*20
}

// Tab-separated internal events. Encode every user-controlled field so even
// tabs, newlines and non-UTF-8 names cannot change the record boundaries.
func event(opts options, i int, r jsonFileResult) {
	if opts.monitor == "" {
		return
	}
	enc := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	fmt.Printf("%d\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s\n", i, r.Status, enc(r.Input), enc(r.Output), r.InputBytes, r.OutputBytes, r.Width, r.Height, enc(r.Format), enc(r.Error))
}

func runBatch(ctx context.Context, opts options) jsonReport {
	start := time.Now()
	report := jsonReport{Version: version, Files: make([]jsonFileResult, len(opts.inputs))}
	limit := min(4, runtime.GOMAXPROCS(0), len(opts.inputs))
	if opts.jobs > 0 {
		limit = min(limit, opts.jobs)
	}
	budget := memoryBudget()
	for i, path := range opts.inputs {
		event(opts, i, jsonFileResult{Input: path, Status: "pending"})
	}
	// Dispatch bounded waves. Never schedule two identical stems together:
	// both may request the same converted filename in a shared output folder.
	for next := 0; next < len(opts.inputs); {
		var wg sync.WaitGroup
		stems := map[string]bool{}
		var used int64
		for len(stems) < limit && next < len(opts.inputs) {
			i := next
			path := opts.inputs[i]
			base := filepath.Base(path)
			stem := strings.ToLower(strings.TrimSuffix(base, filepath.Ext(base)))
			if stems[stem] {
				break
			}
			cost := int64(0)
			if ctx.Err() == nil {
				cost = estimate(path)
			}
			if len(stems) > 0 && used+cost > min(budget, 512<<20) {
				break
			}
			used += cost
			stems[stem] = true
			next++
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := runOne(ctx, opts, i, path, cost, budget)
				report.Files[i] = r
				event(opts, i, r)
			}()
		}
		wg.Wait()
	}
	s := &report.Summary
	for _, r := range report.Files {
		s.Total++
		s.InputBytes += r.InputBytes
		s.OutputBytes += r.OutputBytes
		switch r.Status {
		case "compressed":
			s.Compressed++
		case "dry_run":
			s.DryRun++
		case "failed":
			s.Failed++
		case "cancelled":
			s.Cancelled++
		case "skipped":
			s.Skipped++
		}
	}
	s.SizeDelta = s.InputBytes - s.OutputBytes
	s.SizeChange = percentSaved(s.InputBytes, s.OutputBytes)
	s.Duration = time.Since(start).Milliseconds()
	return report
}

func runOne(ctx context.Context, opts options, i int, path string, cost, budget int64) jsonFileResult {
	local := opts
	local.cancelled = func() bool {
		if ctx.Err() != nil {
			return true
		}
		if opts.monitor == "" {
			return false
		}
		for _, marker := range []string{"all", strconv.Itoa(i)} {
			if _, err := os.Lstat(filepath.Join(opts.monitor, marker)); err == nil {
				return true
			}
		}
		return false
	}
	var stats fileStats
	var err error
	switch {
	case local.cancelled():
		err = errCancelled
	case cost > budget:
		if info, e := os.Lstat(path); e == nil {
			stats.inputBytes = info.Size()
		}
		err = errors.New("insufficient available memory; close other applications or use a smaller input")
	default:
		event(opts, i, jsonFileResult{Input: path, Status: "processing"})
		stats, err = processFile(path, local)
	}
	status, message := "compressed", ""
	switch {
	case errors.Is(err, errCancelled):
		status = "cancelled"
		if stats.inputBytes == 0 {
			if info, e := os.Lstat(path); e == nil {
				stats.inputBytes = info.Size()
			}
		}
	case err != nil:
		status = "failed"
		message = err.Error()
		if !opts.jsonOutput {
			fmt.Fprintf(os.Stderr, "✗ %s: %v\n", path, err)
		}
	case stats.skipped:
		status = "skipped"
	case stats.dryRun:
		status = "dry_run"
	}
	r := makeJSONFileResult(path, stats, status, message)
	return r
}
