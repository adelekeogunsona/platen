// Command bench measures Platen's startup time, resident memory and
// large-file open time on Linux. It launches the packaged binary for each
// scenario, waits until the window reports its first content, then sums the
// resident memory of the app and the WebKit processes of its web views.
//
//	bun run build
//	go run ./bench -runs 5 -large 200
//
// Close every Platen window first: a running instance would take the
// launches over.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"platen/internal/desktop"
)

type scenario struct {
	name string
	args []string
}

type sample struct {
	ready time.Duration
	pss   int64
	rss   int64
	// parts is the PSS in KB of each process name, such as WebKitWebProcess.
	parts map[string]int64
}

func main() {
	bin := flag.String("bin", "build/linux-amd64/platen", "Platen binary to measure")
	runs := flag.Int("runs", 5, "launches per scenario")
	largeMB := flag.Int("large", 200, "size of the generated log file in MB")
	file := flag.String("file", "", "an extra file to measure, such as a PDF")
	flag.Parse()

	if _, err := os.Stat(*bin); err != nil {
		log.Fatalf("bench: %v (run `bun run build` first)", err)
	}
	dir, err := os.MkdirTemp("", "platen-bench-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)

	markdown, err := writeMarkdown(dir)
	if err != nil {
		log.Fatal(err)
	}
	large, err := writeLog(dir, *largeMB)
	if err != nil {
		log.Fatal(err)
	}
	scenarios := []scenario{
		{"Empty window", nil},
		{"Markdown, 30 KB", []string{markdown}},
		{fmt.Sprintf("Log file, %d MB", *largeMB), []string{large}},
	}
	if *file != "" {
		abs, _ := filepath.Abs(*file)
		scenarios = append(scenarios, scenario{filepath.Base(abs), []string{abs}})
	}

	fmt.Printf("%-24s %12s %12s %12s %12s\n", "Scenario", "Ready (med)", "Ready (min)", "PSS (med)", "RSS (med)")
	for _, s := range scenarios {
		var samples []sample
		for range *runs {
			m, err := measure(*bin, s.args)
			if err != nil {
				log.Fatalf("bench: %s: %v", s.name, err)
			}
			samples = append(samples, m)
		}
		ready := durations(samples)
		fmt.Printf("%-24s %9d ms %9d ms %9.0f MB %9.0f MB\n",
			s.name,
			median(ready).Milliseconds(),
			ready[0].Milliseconds(),
			float64(medianInt64(samples, func(s sample) int64 { return s.pss }))/1024,
			float64(medianInt64(samples, func(s sample) int64 { return s.rss }))/1024,
		)
		fmt.Printf("%-24s %s\n", "", breakdown(samples))
	}
}

// measure launches Platen once and returns the time until its first content
// and the resident memory of its process tree in KB.
func measure(bin string, args []string) (sample, error) {
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "PLATEN_BENCH=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return sample{}, err
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return sample{}, err
	}
	defer stop(cmd)

	ready := make(chan time.Duration, 1)
	go func() {
		scanner := bufio.NewScanner(out)
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), desktop.BenchReadyLine) {
				ready <- time.Since(start)
				return
			}
		}
	}()
	select {
	case elapsed := <-ready:
		time.Sleep(750 * time.Millisecond)
		pssKB, rssKB, parts := treeMemory(cmd.Process.Pid)
		return sample{ready: elapsed, pss: pssKB, rss: rssKB, parts: parts}, nil
	case <-time.After(30 * time.Second):
		return sample{}, fmt.Errorf("no first content after 30 s")
	}
}

func stop(cmd *exec.Cmd) {
	_ = cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

// treeMemory sums PSS and VmRSS of pid and every process below it, which
// includes WebKit's web and network processes, and the PSS of each process
// name.
func treeMemory(root int) (pssTotal, rssTotal int64, parts map[string]int64) {
	parts = map[string]int64{}
	children := map[int][]int{}
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		// The parent PID is the second field after the parenthesized name.
		fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
		if len(fields) > 1 {
			ppid, _ := strconv.Atoi(fields[1])
			children[ppid] = append(children[ppid], pid)
		}
	}
	queue := []int{root}
	for len(queue) > 0 {
		pid := queue[0]
		queue = append(queue[1:], children[pid]...)
		p, r := procMemory(pid)
		pssTotal += p
		rssTotal += r
		name, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
		parts[strings.TrimSpace(string(name))] += p
	}
	return pssTotal, rssTotal, parts
}

// breakdown lists the PSS of each process name in the run with the median
// total PSS, largest first.
func breakdown(samples []sample) string {
	sorted := slices.Clone(samples)
	slices.SortFunc(sorted, func(a, b sample) int { return int(a.pss - b.pss) })
	parts := sorted[len(sorted)/2].parts
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int { return int(parts[b] - parts[a]) })
	items := make([]string, len(names))
	for i, name := range names {
		items[i] = fmt.Sprintf("%s %.0f MB", name, float64(parts[name])/1024)
	}
	return strings.Join(items, " · ")
}

func procMemory(pid int) (pssKB, rssKB int64) {
	if rollup, err := os.ReadFile(fmt.Sprintf("/proc/%d/smaps_rollup", pid)); err == nil {
		for _, line := range strings.Split(string(rollup), "\n") {
			if rest, ok := strings.CutPrefix(line, "Pss:"); ok {
				pssKB, _ = strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
			} else if rest, ok := strings.CutPrefix(line, "Rss:"); ok {
				rssKB, _ = strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
			}
		}
		if rssKB > 0 {
			return pssKB, rssKB
		}
	}
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(status), "\n") {
		if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 10, 64)
			return kb, kb
		}
	}
	return 0, 0
}

func durations(samples []sample) []time.Duration {
	out := make([]time.Duration, len(samples))
	for i, s := range samples {
		out[i] = s.ready
	}
	slices.Sort(out)
	return out
}

func median(sorted []time.Duration) time.Duration {
	return sorted[len(sorted)/2]
}

func medianInt64(samples []sample, get func(sample) int64) int64 {
	values := make([]int64, len(samples))
	for i, s := range samples {
		values[i] = get(s)
	}
	slices.Sort(values)
	return values[len(values)/2]
}

func writeMarkdown(dir string) (string, error) {
	section := "## Harbor %d\n\nTidewatch prints the next four tides for a harbor. It runs offline on bundled data.\n\n" +
		"| Flag | Default | Effect |\n| --- | --- | --- |\n| `--days` | 1 | Days of forecast |\n| `--units` | m | Height unit |\n\n" +
		"- [x] Bundled data\n- [ ] Moon phase column\n\n```go\nfunc main() {\n\tfmt.Println(\"high water\")\n}\n```\n\n"
	var b strings.Builder
	b.WriteString("# Bench notes\n\n")
	for i := 0; b.Len() < 30*1024; i++ {
		fmt.Fprintf(&b, section, i+1)
	}
	path := filepath.Join(dir, "notes.md")
	return path, os.WriteFile(path, []byte(b.String()), 0o644)
}

func writeLog(dir string, mb int) (string, error) {
	path := filepath.Join(dir, "access.log")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<20)
	harbors := []string{"portree", "oban", "kirkwall", "lerwick", "ullapool", "wick", "stornoway"}
	for i := 0; ; i++ {
		fmt.Fprintf(w, "203.0.113.%d - - [28/Nov/2026:14:%02d:%02d +0200] \"GET /tides?harbor=%s HTTP/1.1\" 200 %d\n",
			i%250, i/60%60, i%60, harbors[i%len(harbors)], 400+i%900)
		if i%1000 == 0 && int64(w.Buffered())+fileSize(f) >= int64(mb)<<20 {
			break
		}
	}
	return path, w.Flush()
}

func fileSize(f *os.File) int64 {
	info, err := f.Stat()
	if err != nil {
		return 0
	}
	return info.Size()
}
