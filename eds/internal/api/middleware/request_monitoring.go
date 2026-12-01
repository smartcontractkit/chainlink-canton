package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func getPathLabel(c *gin.Context, unmatchedLabel string) string {
	if fullPath := c.FullPath(); fullPath != "" {
		return fullPath
	}

	return unmatchedLabel
}

// otherMethodLabel is the catch-all label for any HTTP method the API does not serve.
// Client-supplied method tokens are never used as a metric label directly: their number
// and length are unbounded, and every distinct label value retains a new metric series
// in the OpenTelemetry SDK for the lifetime of the process.
const otherMethodLabel = "OTHER"

// servedMethods is the fixed set of HTTP methods the API serves.
var servedMethods = map[string]struct{}{
	http.MethodGet:  {},
	http.MethodPost: {},
}

func getMethodLabel(method string) string {
	if _, ok := servedMethods[method]; ok {
		return method
	}

	return otherMethodLabel
}

func RequestMonitoringMiddleware(metrics HTTPAPIMetrics) gin.HandlerFunc {
	const unmatchedPathLabel = "unmatched"
	return func(c *gin.Context) {
		metrics.IncrementActiveRequestsCounter(c.Request.Context())

		start := time.Now()
		c.Next()
		duration := time.Since(start)

		metrics.DecrementActiveRequestsCounter(c.Request.Context())

		metrics.RecordHTTPRequestDuration(
			c.Request.Context(),
			duration,
			getPathLabel(c, unmatchedPathLabel),
			getMethodLabel(c.Request.Method),
			c.Writer.Status(),
		)
	}
}
