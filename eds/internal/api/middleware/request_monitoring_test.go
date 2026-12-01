package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordedRequest struct {
	path   string
	method string
	status int
}

type recordingHTTPMetrics struct {
	mu       sync.Mutex
	active   int
	maxSeen  int
	requests []recordedRequest
}

func (m *recordingHTTPMetrics) IncrementActiveRequestsCounter(context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active++
	m.maxSeen = max(m.maxSeen, m.active)
}

func (m *recordingHTTPMetrics) DecrementActiveRequestsCounter(context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active--
}

func (m *recordingHTTPMetrics) RecordHTTPRequestDuration(_ context.Context, _ time.Duration, path, method string, status int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, recordedRequest{path: path, method: method, status: status})
}

func TestRequestMonitoringMiddlewareMethodLabelIsBounded(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	// 1 MiB of 'A': the largest method token the default server configuration accepts.
	oversizedMethod := strings.Repeat("A", 1024*1024)

	tests := []struct {
		name       string
		method     string
		wantMethod string
	}{
		{name: "GET is served", method: http.MethodGet, wantMethod: http.MethodGet},
		{name: "POST is served", method: http.MethodPost, wantMethod: http.MethodPost},
		{name: "unserved standard method is catch-all", method: http.MethodDelete, wantMethod: otherMethodLabel},
		{name: "lowercase method is catch-all", method: "get", wantMethod: otherMethodLabel},
		{name: "arbitrary method token is catch-all", method: "PROPFIND", wantMethod: otherMethodLabel},
		{name: "oversized method token is catch-all", method: oversizedMethod, wantMethod: otherMethodLabel},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			metrics := &recordingHTTPMetrics{}
			router := gin.New()
			router.Use(RequestMonitoringMiddleware(metrics))
			router.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })
			router.POST("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

			req := httptest.NewRequestWithContext(t.Context(), tt.method, "/test", nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			require.Len(t, metrics.requests, 1, "request must be recorded exactly once")
			assert.Equal(t, tt.wantMethod, metrics.requests[0].method, "method label must come from the fixed allow-list")
			assert.Zero(t, metrics.active, "active requests counter must be decremented after the request")
		})
	}
}

func TestRequestMonitoringMiddlewareRecordsAllRequests(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	metrics := &recordingHTTPMetrics{}
	router := gin.New()
	router.Use(RequestMonitoringMiddleware(metrics))
	router.POST("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	for range 3 {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/test", nil)
		router.ServeHTTP(httptest.NewRecorder(), req)
	}

	require.Len(t, metrics.requests, 3)
	for _, r := range metrics.requests {
		assert.Equal(t, "/test", r.path)
		assert.Equal(t, http.StatusOK, r.status)
	}
	assert.Equal(t, 1, metrics.maxSeen, "active requests counter must be balanced")
	assert.Zero(t, metrics.active)
}
