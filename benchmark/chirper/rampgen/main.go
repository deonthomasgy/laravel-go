// rampgen is an open-loop HTTP load generator for the Chirper API benchmark.
//
// It reproduces the k6 script from Laravel's 2026 framework benchmark: requests
// arrive at a scheduled rate whether or not earlier ones have finished, split
// 50% latest feed, 20% next page, 10% previous page and 20% single chirps.
// The "ramp" profile climbs from 1 to 2,000 requests per second over 20
// minutes; "steady" holds 50 requests per second for 5 minutes.
//
// It prints one JSON line per 10-second window, then one summary line.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	windowSeconds = 10
	maxInFlight   = 1500 // k6's VU cap in the original script
	timeout       = 5 * time.Second
)

type window struct {
	mu        sync.Mutex
	started   uint64
	ok        uint64
	status5xx uint64
	other     uint64 // non-2xx below 500 and invalid bodies
	timeouts  uint64
	errors    uint64 // connection failures
	dropped   uint64 // arrivals skipped because maxInFlight requests were pending
	latencies []uint32
}

type sample struct {
	App       string  `json:"app"`
	Profile   string  `json:"profile"`
	Event     string  `json:"event"`
	Start     int     `json:"t"`
	Offered   float64 `json:"offered_rps"`
	OK        float64 `json:"ok_rps"`
	Failed    uint64  `json:"failed"`
	Status5xx uint64  `json:"status_5xx"`
	Timeouts  uint64  `json:"timeouts"`
	Errors    uint64  `json:"errors"`
	Other     uint64  `json:"other"`
	Dropped   uint64  `json:"dropped"`
	P50       float64 `json:"p50_ms"`
	P90       float64 `json:"p90_ms"`
	P99       float64 `json:"p99_ms"`
	CPU       float64 `json:"cpu_percent"`
	RSS       float64 `json:"rss_mb"`
}

type chirp struct {
	ID     int64  `json:"id"`
	Text   string `json:"text"`
	Author *struct {
		ID int64 `json:"id"`
	} `json:"author"`
}

type page struct {
	Data        []chirp `json:"data"`
	CurrentPage int     `json:"current_page"`
	Next        *string `json:"next_page_url"`
	Previous    *string `json:"prev_page_url"`
}

func percentile(sorted []uint32, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	position := float64(len(sorted)-1) * p / 100
	low := int(math.Floor(position))
	high := int(math.Ceil(position))
	value := float64(sorted[low]) + (float64(sorted[high])-float64(sorted[low]))*(position-float64(low))
	return math.Round(value/10) / 100 // microseconds to milliseconds, two decimals
}

// procStat returns the user+system CPU ticks and resident memory of a process.
func procStat(pid int) (ticks float64, rssMB float64) {
	if pid <= 0 {
		return 0, 0
	}
	if raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil {
		text := string(raw)
		fields := strings.Fields(text[strings.LastIndex(text, ")")+1:])
		if len(fields) > 12 {
			user, _ := strconv.ParseFloat(fields[11], 64)
			system, _ := strconv.ParseFloat(fields[12], 64)
			ticks = user + system
		}
	}
	if raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid)); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "VmRSS:") {
				kb, _ := strconv.ParseFloat(strings.Fields(line)[1], 64)
				rssMB = math.Round(kb/1024*10) / 10
			}
		}
	}
	return ticks, rssMB
}

func main() {
	base := flag.String("url", "http://127.0.0.1:18000", "origin of the app under test")
	profile := flag.String("profile", "ramp", "ramp or steady")
	app := flag.String("app", "", "app label")
	pid := flag.Int("pid", 0, "server process to sample for CPU and memory")
	hz := flag.Float64("hz", 100, "kernel clock ticks per second")
	startRate := flag.Float64("start", 0, "override the starting rate")
	endRate := flag.Float64("end", 0, "override the final rate")
	seconds := flag.Int("d", 0, "override the duration in seconds")
	flag.Parse()

	from, to, duration := 1.0, 2000.0, 1200
	if *profile == "steady" {
		from, to, duration = 50, 50, 300
	}
	if *startRate > 0 {
		from = *startRate
	}
	if *endRate > 0 {
		to = *endRate
	}
	if *seconds > 0 {
		duration = *seconds
	}

	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			MaxIdleConns:        maxInFlight,
			MaxIdleConnsPerHost: maxInFlight,
			IdleConnTimeout:     90 * time.Second,
			DisableCompression:  true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	get := func(target string) (int, []byte, error) {
		request, _ := http.NewRequest(http.MethodGet, target, nil)
		request.Header.Set("Accept", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return 0, nil, err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		return response.StatusCode, body, err
	}

	// A server-issued page link may be absolute; always request it from the origin under test.
	local := func(link *string) string {
		if link == nil {
			fatal("the feed did not return a page link")
		}
		parsed, err := url.Parse(*link)
		if err != nil {
			fatal("unreadable page link: " + *link)
		}
		return *base + parsed.RequestURI()
	}
	validChirp := func(c chirp) bool { return c.ID > 0 && c.Author != nil && c.Author.ID > 0 }
	fullPage := func(body []byte, number int) (page, bool) {
		var p page
		if json.Unmarshal(body, &p) != nil || len(p.Data) != 50 || p.CurrentPage != number {
			return p, false
		}
		for _, c := range p.Data {
			if !validChirp(c) {
				return p, false
			}
		}
		return p, true
	}

	// Setup, as in the k6 script: read pages 1 and 2 by following the server's own links.
	feed := *base + "/api/v1/chirps"
	status, body, err := get(feed)
	first, ok := fullPage(body, 1)
	if err != nil || status != 200 || !ok {
		fatal(fmt.Sprintf("setup: need a populated feed with a full first page (status %d, %v)", status, err))
	}
	next := local(first.Next)
	status, body, err = get(next)
	second, ok := fullPage(body, 2)
	if err != nil || status != 200 || !ok {
		fatal(fmt.Sprintf("setup: need a full second page (status %d, %v)", status, err))
	}
	previous := local(second.Previous)
	ids := make([]int64, 0, 100)
	for _, c := range append(first.Data, second.Data...) {
		ids = append(ids, c.ID)
	}

	windows := make([]*window, duration/windowSeconds+1)
	for i := range windows {
		windows[i] = &window{}
	}
	var inFlight atomic.Int64
	var detailCount atomic.Uint64
	var pending sync.WaitGroup

	// Operation mix by position in a repeating block of ten arrivals:
	// five latest, two next, one previous, two detail.
	mix := [10]int{0, 1, 0, 3, 0, 1, 0, 2, 0, 3}

	fire := func(w *window, operation int) {
		defer pending.Done()
		defer inFlight.Add(-1)
		target, expectPage, expectID := feed, 1, int64(0)
		switch operation {
		case 1:
			target, expectPage = next, 2
		case 2:
			target, expectPage = previous, 1
		case 3:
			// Four of every five detail reads hit the 20 newest chirps; the fifth walks all 100.
			iteration := detailCount.Add(1) - 1
			pool := uint64(20)
			if iteration%5 == 4 {
				pool = uint64(len(ids))
			}
			expectID = ids[(iteration/5)%pool]
			target = feed + "/" + strconv.FormatInt(expectID, 10)
		}
		begin := time.Now()
		status, body, err := get(target)
		elapsed := time.Since(begin)

		valid := false
		if err == nil && status == 200 {
			if expectID > 0 {
				var c chirp
				valid = json.Unmarshal(body, &c) == nil && validChirp(c) && c.ID == expectID
			} else {
				_, valid = fullPage(body, expectPage)
			}
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		switch {
		case err != nil && (os.IsTimeout(err) || strings.Contains(err.Error(), "Client.Timeout")):
			w.timeouts++
		case err != nil:
			w.errors++
		case status >= 500:
			w.status5xx++
		case !valid:
			w.other++
		default:
			w.ok++
			w.latencies = append(w.latencies, uint32(min(elapsed.Microseconds(), math.MaxUint32)))
		}
	}

	// Sample the server's CPU and memory at every window boundary.
	type usage struct{ ticks, rss float64 }
	usages := make([]usage, len(windows)+1)
	ticks, rss := procStat(*pid)
	usages[0] = usage{ticks, rss}

	// Arrival n happens when the integral of the rate reaches n:
	// N(t) = from*t + (to-from)*t^2 / (2*duration).
	total := float64(duration)
	arrivals := func(t float64) float64 { return from*t + (to-from)*t*t/(2*total) }
	start := time.Now()
	sent, boundary := 0.0, 1
	for {
		elapsed := time.Since(start).Seconds()
		if elapsed >= total {
			break
		}
		for boundary*windowSeconds <= int(elapsed) && boundary < len(usages) {
			ticks, rss := procStat(*pid)
			usages[boundary] = usage{ticks, rss}
			boundary++
		}
		due := math.Floor(arrivals(elapsed))
		w := windows[int(elapsed)/windowSeconds]
		for ; sent < due; sent++ {
			operation := mix[int(sent)%len(mix)]
			if inFlight.Load() >= maxInFlight {
				w.mu.Lock()
				w.dropped++
				w.mu.Unlock()
				continue
			}
			w.mu.Lock()
			w.started++
			w.mu.Unlock()
			inFlight.Add(1)
			pending.Add(1)
			go fire(w, operation)
		}
		time.Sleep(500 * time.Microsecond)
	}
	pending.Wait()
	for ; boundary < len(usages); boundary++ {
		ticks, rss := procStat(*pid)
		usages[boundary] = usage{ticks, rss}
	}

	encoder := json.NewEncoder(os.Stdout)
	best, peakRSS := sample{}, 0.0
	all := []uint32{}
	var okTotal, failedTotal uint64
	for i, w := range windows[:duration/windowSeconds] {
		sort.Slice(w.latencies, func(a, b int) bool { return w.latencies[a] < w.latencies[b] })
		begin := float64(i * windowSeconds)
		failed := w.status5xx + w.timeouts + w.errors + w.other
		row := sample{
			App: *app, Profile: *profile, Event: "window", Start: i * windowSeconds,
			Offered: math.Round((arrivals(begin+windowSeconds)-arrivals(begin))/windowSeconds*10) / 10,
			OK:      float64(w.ok) / windowSeconds,
			Failed:  failed, Status5xx: w.status5xx, Timeouts: w.timeouts, Errors: w.errors, Other: w.other,
			Dropped: w.dropped,
			P50:     percentile(w.latencies, 50), P90: percentile(w.latencies, 90), P99: percentile(w.latencies, 99),
			CPU: math.Round((usages[i+1].ticks-usages[i].ticks) / *hz / windowSeconds * 1000) / 10,
			RSS: usages[i+1].rss,
		}
		encoder.Encode(row)
		// Laravel's rule: the 10-second window with the most successes and no failures.
		if failed == 0 && w.dropped == 0 && row.OK > best.OK {
			best = row
		}
		peakRSS = math.Max(peakRSS, row.RSS)
		okTotal += w.ok
		failedTotal += failed
		all = append(all, w.latencies...)
	}
	sort.Slice(all, func(a, b int) bool { return all[a] < all[b] })
	encoder.Encode(map[string]any{
		"app": *app, "profile": *profile, "event": "summary",
		"start_rps": from, "end_rps": to, "seconds": duration,
		"ok": okTotal, "failed": failedTotal,
		"peak_ok_rps": best.OK, "peak_at": best.Start, "peak_cpu_percent": best.CPU,
		"p50_ms": percentile(all, 50), "p90_ms": percentile(all, 90), "p99_ms": percentile(all, 99),
		"cpu_percent": math.Round((usages[len(usages)-1].ticks-usages[0].ticks) / *hz / total * 1000) / 10,
		"idle_rss_mb": usages[0].rss, "peak_rss_mb": peakRSS,
	})
}

func fatal(message string) {
	fmt.Fprintln(os.Stderr, "rampgen:", message)
	os.Exit(1)
}
