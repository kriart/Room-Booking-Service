package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type tokenResponse struct {
	Token string `json:"token"`
}

type roomResponse struct {
	Room struct {
		ID string `json:"id"`
	} `json:"room"`
}

type result struct {
	status  int
	latency time.Duration
	err     error
}

func main() {
	var (
		baseURL     = flag.String("base-url", "http://127.0.0.1:8080", "service base URL")
		duration    = flag.Duration("duration", 15*time.Second, "load test duration")
		concurrency = flag.Int("concurrency", 20, "number of concurrent workers")
		timeout     = flag.Duration("timeout", 3*time.Second, "per-request timeout")
	)
	flag.Parse()

	if *duration <= 0 {
		log.Fatal("duration must be positive")
	}
	if *concurrency <= 0 {
		log.Fatal("concurrency must be positive")
	}

	client := &http.Client{Timeout: *timeout}
	base := strings.TrimRight(*baseURL, "/")

	adminToken, err := dummyLogin(client, base, "admin")
	if err != nil {
		log.Fatalf("admin dummyLogin: %v", err)
	}
	userToken, err := dummyLogin(client, base, "user")
	if err != nil {
		log.Fatalf("user dummyLogin: %v", err)
	}

	roomID, targetDate, err := prepareScenario(client, base, adminToken)
	if err != nil {
		log.Fatalf("prepare scenario: %v", err)
	}

	if _, err := listSlots(client, base, userToken, roomID, targetDate); err != nil {
		log.Fatalf("warmup slots/list: %v", err)
	}

	fmt.Fprintf(os.Stdout, "load test target: GET %s/rooms/%s/slots/list?date=%s\n", base, roomID, targetDate)
	fmt.Fprintf(os.Stdout, "duration=%s concurrency=%d timeout=%s\n", *duration, *concurrency, *timeout)

	results := runLoad(client, base, userToken, roomID, targetDate, *duration, *concurrency)
	printSummary(results, *duration)
}

func dummyLogin(client *http.Client, baseURL, role string) (string, error) {
	body := map[string]string{"role": role}
	var response tokenResponse
	if err := doJSON(client, http.MethodPost, baseURL+"/dummyLogin", "", body, &response); err != nil {
		return "", err
	}
	if response.Token == "" {
		return "", fmt.Errorf("empty token for role %s", role)
	}
	return response.Token, nil
}

func prepareScenario(client *http.Client, baseURL, adminToken string) (roomID string, targetDate string, err error) {
	roomName := fmt.Sprintf("load-room-%d", time.Now().UTC().UnixNano())
	createRoomBody := map[string]any{
		"name":        roomName,
		"description": "load test room",
		"capacity":    10,
	}

	var createdRoom roomResponse
	if err := doJSON(client, http.MethodPost, baseURL+"/rooms/create", adminToken, createRoomBody, &createdRoom); err != nil {
		return "", "", err
	}
	if createdRoom.Room.ID == "" {
		return "", "", fmt.Errorf("empty room id")
	}

	tomorrow := time.Now().UTC().AddDate(0, 0, 1)
	targetDate = tomorrow.Format("2006-01-02")
	isoDay := int(tomorrow.Weekday())
	if isoDay == 0 {
		isoDay = 7
	}

	createScheduleBody := map[string]any{
		"roomId":     createdRoom.Room.ID,
		"daysOfWeek": []int{isoDay},
		"startTime":  "09:00",
		"endTime":    "18:00",
	}

	if err := doJSON(client, http.MethodPost, fmt.Sprintf("%s/rooms/%s/schedule/create", baseURL, createdRoom.Room.ID), adminToken, createScheduleBody, nil); err != nil {
		return "", "", err
	}

	return createdRoom.Room.ID, targetDate, nil
}

func listSlots(client *http.Client, baseURL, token, roomID, targetDate string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/rooms/%s/slots/list?date=%s", baseURL, roomID, targetDate), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		defer response.Body.Close()
		return nil, fmt.Errorf("unexpected status %d", response.StatusCode)
	}
	return response, nil
}

func runLoad(client *http.Client, baseURL, token, roomID, targetDate string, duration time.Duration, concurrency int) []result {
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()

	resultsCh := make(chan result, 4096)
	var workers sync.WaitGroup

	for i := 0; i < concurrency; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}

				start := time.Now()
				response, err := listSlots(client, baseURL, token, roomID, targetDate)
				latency := time.Since(start)
				if err != nil {
					resultsCh <- result{latency: latency, err: err}
					continue
				}
				_ = response.Body.Close()
				resultsCh <- result{status: response.StatusCode, latency: latency}
			}
		}()
	}

	go func() {
		workers.Wait()
		close(resultsCh)
	}()

	results := make([]result, 0, 8192)
	for item := range resultsCh {
		results = append(results, item)
	}
	return results
}

func printSummary(results []result, duration time.Duration) {
	if len(results) == 0 {
		log.Println("no results collected")
		return
	}

	latencies := make([]time.Duration, 0, len(results))
	statuses := make(map[int]int)
	var total int64
	var success int64
	var failures int64
	var sum time.Duration

	for _, item := range results {
		total++
		latencies = append(latencies, item.latency)
		sum += item.latency
		if item.err != nil {
			failures++
			continue
		}
		statuses[item.status]++
		if item.status >= 200 && item.status < 300 {
			success++
			continue
		}
		failures++
	}

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })

	avg := time.Duration(int64(sum) / total)
	rps := float64(total) / duration.Seconds()

	fmt.Fprintln(os.Stdout, "=== Load Test Summary ===")
	fmt.Fprintf(os.Stdout, "requests_total: %d\n", total)
	fmt.Fprintf(os.Stdout, "requests_success: %d\n", success)
	fmt.Fprintf(os.Stdout, "requests_failed: %d\n", failures)
	fmt.Fprintf(os.Stdout, "success_rate: %.2f%%\n", (float64(success)/float64(total))*100)
	fmt.Fprintf(os.Stdout, "throughput_rps: %.2f\n", rps)
	fmt.Fprintf(os.Stdout, "latency_avg: %s\n", avg)
	fmt.Fprintf(os.Stdout, "latency_p50: %s\n", percentile(latencies, 50))
	fmt.Fprintf(os.Stdout, "latency_p95: %s\n", percentile(latencies, 95))
	fmt.Fprintf(os.Stdout, "latency_p99: %s\n", percentile(latencies, 99))
	fmt.Fprintf(os.Stdout, "latency_max: %s\n", latencies[len(latencies)-1])
	fmt.Fprintln(os.Stdout, "status_codes:")

	codes := make([]int, 0, len(statuses))
	for code := range statuses {
		codes = append(codes, code)
	}
	sort.Ints(codes)
	for _, code := range codes {
		fmt.Fprintf(os.Stdout, "  %d: %d\n", code, statuses[code])
	}
}

func percentile(values []time.Duration, p int) time.Duration {
	if len(values) == 0 {
		return 0
	}
	if p <= 0 {
		return values[0]
	}
	if p >= 100 {
		return values[len(values)-1]
	}

	index := int((int64(len(values)-1) * int64(p)) / 100)
	return values[index]
}

func doJSON(client *http.Client, method, url, token string, requestBody any, responseBody any) error {
	var body *bytes.Reader
	if requestBody == nil {
		body = bytes.NewReader(nil)
	} else {
		encoded, err := json.Marshal(requestBody)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequest(method, url, body)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("%s %s: status %d", method, url, response.StatusCode)
	}
	if responseBody == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(responseBody)
}
