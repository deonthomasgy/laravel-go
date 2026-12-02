// loadgen is a closed-loop HTTP load generator that emits one JSON report line.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type report struct {
	App          string  `json:"app"`
	Scenario     string  `json:"scenario"`
	Round        int     `json:"round"`
	URL          string  `json:"url"`
	Concurrency  int     `json:"concurrency"`
	WallSeconds  float64 `json:"wall_seconds"`
	Requests     uint64  `json:"requests"`
	Errors       uint64  `json:"errors"`
	Non2xx       uint64  `json:"non2xx"`
	RequestsPerS float64 `json:"requests_per_second"`
	AvgMicros    float64 `json:"avg_us"`
	P50Micros    float64 `json:"p50_us"`
	P90Micros    float64 `json:"p90_us"`
	P99Micros    float64 `json:"p99_us"`
	MaxMicros    float64 `json:"max_us"`
}

func main() {
	url := flag.String("url", "http://127.0.0.1:8000/", "target URL")
	concurrency := flag.Int("c", 50, "concurrent connections")
	seconds := flag.Int("d", 10, "duration in seconds")
	app := flag.String("app", "", "app label")
	scenario := flag.String("scenario", "", "scenario label")
	round := flag.Int("round", 1, "round number")
	flag.Parse()

	transport := &http.Transport{MaxIdleConnsPerHost: *concurrency}
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second}

	deadline := time.Now().Add(time.Duration(*seconds) * time.Second)
	var total, errs, non2xx atomic.Uint64
	perWorker := make([][]int64, *concurrency)

	start := time.Now()
	var wg sync.WaitGroup
	for w := 0; w < *concurrency; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			buf := make([]int64, 0, 4096)
			for time.Now().Before(deadline) {
				reqStart := time.Now()
				req, err := http.NewRequest(http.MethodGet, *url, nil)
				if err != nil {
					errs.Add(1)
					continue
				}
				resp, err := client.Do(req)
				if err != nil {
					errs.Add(1)
					continue
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode/100 != 2 {
					non2xx.Add(1)
				}
				buf = append(buf, time.Since(reqStart).Microseconds())
				total.Add(1)
			}
			perWorker[w] = buf
		}(w)
	}
	wg.Wait()
	wall := time.Since(start).Seconds()

	var all []int64
	size := 0
	for _, b := range perWorker {
		size += len(b)
	}
	all = make([]int64, 0, size)
	for _, b := range perWorker {
		all = append(all, b...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })

	pct := func(p float64) float64 {
		if len(all) == 0 {
			return 0
		}
		idx := int(p * float64(len(all)-1))
		return float64(all[idx])
	}
	var sum float64
	for _, v := range all {
		sum += float64(v)
	}
	avg := 0.0
	if len(all) > 0 {
		avg = sum / float64(len(all))
	}
	max := 0.0
	if len(all) > 0 {
		max = float64(all[len(all)-1])
	}

	rep := report{
		App: *app, Scenario: *scenario, Round: *round,
		URL: *url, Concurrency: *concurrency, WallSeconds: wall,
		Requests: total.Load(), Errors: errs.Load(), Non2xx: non2xx.Load(),
		RequestsPerS: float64(total.Load()) / wall,
		AvgMicros:    avg, P50Micros: pct(0.50), P90Micros: pct(0.90), P99Micros: pct(0.99), MaxMicros: max,
	}
	_ = json.NewEncoder(os.Stdout).Encode(rep)
	if rep.Errors > uint64(*concurrency) && rep.Requests == 0 {
		fmt.Fprintln(os.Stderr, "loadgen: all requests failed")
		os.Exit(1)
	}
}
