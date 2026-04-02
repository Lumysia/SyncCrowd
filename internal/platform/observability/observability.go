package observability

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"syncrowd/internal/platform/httpx"
)

type Collector struct {
	serviceName string
	startedAt   time.Time
	total       atomic.Uint64
	inflight    atomic.Int64

	mutex            sync.Mutex
	routeCounts      map[string]uint64
	statusClassCount map[string]uint64
	lastRequestID    string
}

type Snapshot struct {
	ServiceName      string            `json:"serviceName"`
	StartedAt        time.Time         `json:"startedAt"`
	Uptime           string            `json:"uptime"`
	TotalRequests    uint64            `json:"totalRequests"`
	InflightRequests int64             `json:"inflightRequests"`
	RouteCounts      map[string]uint64 `json:"routeCounts"`
	StatusClasses    map[string]uint64 `json:"statusClasses"`
	LastRequestID    string            `json:"lastRequestId,omitempty"`
}

func NewCollector(serviceName string) *Collector {
	return &Collector{
		serviceName:      serviceName,
		startedAt:        time.Now().UTC(),
		routeCounts:      make(map[string]uint64),
		statusClassCount: make(map[string]uint64),
	}
}

func (collector *Collector) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := httpx.EnsureRequestID(request)
		collector.total.Add(1)
		collector.inflight.Add(1)
		defer collector.inflight.Add(-1)

		responseWriter := &statusCapturingResponseWriter{ResponseWriter: writer, statusCode: http.StatusOK}
		next.ServeHTTP(responseWriter, request)

		collector.record(request.Method, request.URL.Path, responseWriter.statusCode, requestID)
	})
}

func (collector *Collector) Handler(extra func(context.Context) map[string]any) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		httpx.EnsureRequestID(request)
		payload := map[string]any{"metrics": collector.Snapshot()}
		if extra != nil {
			for key, value := range extra(request.Context()) {
				payload[key] = value
			}
		}
		httpx.WriteJSON(writer, http.StatusOK, payload)
	})
}

func (collector *Collector) Snapshot() Snapshot {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()

	routeCounts := make(map[string]uint64, len(collector.routeCounts))
	for key, value := range collector.routeCounts {
		routeCounts[key] = value
	}
	statusClasses := make(map[string]uint64, len(collector.statusClassCount))
	for key, value := range collector.statusClassCount {
		statusClasses[key] = value
	}

	return Snapshot{
		ServiceName:      collector.serviceName,
		StartedAt:        collector.startedAt,
		Uptime:           time.Since(collector.startedAt).Round(time.Millisecond).String(),
		TotalRequests:    collector.total.Load(),
		InflightRequests: collector.inflight.Load(),
		RouteCounts:      routeCounts,
		StatusClasses:    statusClasses,
		LastRequestID:    collector.lastRequestID,
	}
}

func (collector *Collector) record(method string, path string, statusCode int, requestID string) {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()
	collector.routeCounts[strings.TrimSpace(method)+" "+path]++
	collector.statusClassCount[strconv.Itoa(statusCode/100)+"xx"]++
	collector.lastRequestID = requestID
}

type statusCapturingResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (writer *statusCapturingResponseWriter) WriteHeader(statusCode int) {
	writer.statusCode = statusCode
	writer.ResponseWriter.WriteHeader(statusCode)
}

func JSONString(snapshot Snapshot) string {
	keys := make([]string, 0, len(snapshot.RouteCounts))
	for key := range snapshot.RouteCounts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	ordered := map[string]any{
		"serviceName":      snapshot.ServiceName,
		"startedAt":        snapshot.StartedAt,
		"uptime":           snapshot.Uptime,
		"totalRequests":    snapshot.TotalRequests,
		"inflightRequests": snapshot.InflightRequests,
		"routeCounts":      snapshot.RouteCounts,
		"statusClasses":    snapshot.StatusClasses,
		"lastRequestId":    snapshot.LastRequestID,
	}
	encoded, _ := json.Marshal(ordered)
	return string(encoded)
}
