package metric

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/zapr"
	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
)

// TestMain 统一将 gin 置为 ReleaseMode 后再运行本包全部测试与基准：
// debug 模式会输出 [GIN-debug] 路由注册日志污染基准输出，并引入与生产
// 不一致的额外开销，导致基准数值失真
func TestMain(m *testing.M) {
	gin.SetMode(gin.ReleaseMode)
	os.Exit(m.Run())
}

// BenchmarkConcurrentRequestsLight 模拟轻负载并发场景
func BenchmarkConcurrentRequestsLight(b *testing.B) {
	registry := prometheus.NewRegistry()
	metrics := NewServerMetrics(registry)
	logger := zapr.NewLogger(zap.NewExample())

	router := gin.New()
	router.Use(metrics.HandlerFunc(&logger))
	router.GET("/api/v1/users", func(c *gin.Context) {
		c.String(http.StatusOK, "OK")
	})
	router.POST("/api/v1/users", func(c *gin.Context) {
		c.String(http.StatusCreated, "Created")
	})

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		req, _ := http.NewRequest("GET", "/api/v1/users", nil)
		for pb.Next() {
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
		}
	})
}

// BenchmarkConcurrentRequestsHeavy 模拟高负载多路由并发场景
func BenchmarkConcurrentRequestsHeavy(b *testing.B) {
	registry := prometheus.NewRegistry()
	metrics := NewServerMetrics(registry)
	logger := zapr.NewLogger(zap.NewExample())

	router := gin.New()
	router.Use(metrics.HandlerFunc(&logger))

	// 注册多个路由模拟真实场景
	routes := []struct {
		method string
		path   string
	}{
		{"GET", "/api/v1/users"},
		{"POST", "/api/v1/users"},
		{"GET", "/api/v1/users/:id"},
		{"PUT", "/api/v1/users/:id"},
		{"DELETE", "/api/v1/users/:id"},
		{"GET", "/api/v1/orders"},
		{"POST", "/api/v1/orders"},
		{"GET", "/api/v1/products"},
		{"GET", "/health"},
		{"GET", "/metrics"},
	}

	for _, route := range routes {
		method, path := route.method, route.path
		switch method {
		case "GET":
			router.GET(path, func(c *gin.Context) { c.String(http.StatusOK, "OK") })
		case "POST":
			router.POST(path, func(c *gin.Context) { c.String(http.StatusCreated, "Created") })
		case "PUT":
			router.PUT(path, func(c *gin.Context) { c.String(http.StatusOK, "Updated") })
		case "DELETE":
			router.DELETE(path, func(c *gin.Context) { c.String(http.StatusNoContent, "") })
		}
	}

	requests := []*http.Request{
		httptest.NewRequest("GET", "/api/v1/users", nil),
		httptest.NewRequest("POST", "/api/v1/users", nil),
		httptest.NewRequest("GET", "/api/v1/users/123", nil),
		httptest.NewRequest("GET", "/api/v1/orders", nil),
		httptest.NewRequest("GET", "/health", nil),
	}

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			req := requests[i%len(requests)]
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			i++
		}
	})
}

// BenchmarkCacheHitRate 测试缓存命中率对性能的影响。
// 测量口径修正: 复用请求消除夹具噪声——原实现循环内 http.NewRequest 每迭代
// 引入约 3 allocs 的请求构造分配，混入路径匹配/缓存命中的框架成本测量；
// 修正后本用例数值系统性低于旧口径，仅纵向可比（与 Heavy 用例复用模式对齐）
func BenchmarkCacheHitRate(b *testing.B) {
	registry := prometheus.NewRegistry()
	metrics := NewServerMetrics(registry)
	logger := zapr.NewLogger(zap.NewExample())

	router := gin.New()
	router.Use(metrics.HandlerFunc(&logger))
	router.GET("/test", func(c *gin.Context) {
		c.String(http.StatusOK, "OK")
	})

	// 请求对象循环外构造并复用（与上方 Heavy 用例的 requests[i%len(requests)]
	// 模式一致），单一路径 /test 保持缓存恒命中的基准语义不变
	requests := []*http.Request{
		httptest.NewRequest("GET", "/test", nil),
	}

	// 预热缓存
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, requests[0])

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			req := requests[i%len(requests)]
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			i++
		}
	})
}

// BenchmarkMemoryAllocation 测试内存分配情况
func BenchmarkMemoryAllocation(b *testing.B) {
	registry := prometheus.NewRegistry()
	metrics := NewServerMetrics(registry)
	logger := zapr.NewLogger(zap.NewExample())

	router := gin.New()
	router.Use(metrics.HandlerFunc(&logger))
	router.GET("/test", func(c *gin.Context) {
		c.String(http.StatusOK, "OK")
	})

	req, _ := http.NewRequest("GET", "/test", nil)

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
	}
}

// TestConcurrentSafety 并发安全性测试
func TestConcurrentSafety(t *testing.T) {
	registry := prometheus.NewRegistry()
	metrics := NewServerMetrics(registry)
	logger := zapr.NewLogger(zap.NewExample())

	router := gin.New()
	router.Use(metrics.HandlerFunc(&logger))

	// 注册多个路由
	for i := range 20 {
		path := fmt.Sprintf("/api/endpoint_%d", i)
		router.GET(path, func(c *gin.Context) {
			c.String(http.StatusOK, "OK")
		})
	}

	// 并发测试参数
	const (
		goroutines = 100
		iterations = 1000
	)

	var wg sync.WaitGroup
	wg.Add(goroutines)

	// 启动多个goroutine并发访问
	for range goroutines {
		go func() {
			defer wg.Done()
			for i := range iterations {
				path := fmt.Sprintf("/api/endpoint_%d", i%20)
				req, _ := http.NewRequest("GET", path, nil)
				resp := httptest.NewRecorder()
				router.ServeHTTP(resp, req)
			}
		}()
	}

	wg.Wait()

	// 测试已完成,验证没有 panic 即表示并发安全
	t.Log("Concurrent safety test completed successfully")
}
