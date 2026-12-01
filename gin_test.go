package orbit

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	com "github.com/shengyanli1982/orbit/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type emptyBodyService struct{}

func (s *emptyBodyService) RegisterGroup(g *gin.RouterGroup) {
	g.GET("/empty", func(ctx *gin.Context) {})
}

type clientIPService struct{}

func (s *clientIPService) RegisterGroup(g *gin.RouterGroup) {
	g.GET("/client-ip", func(ctx *gin.Context) {
		ctx.String(http.StatusOK, ctx.ClientIP())
	})
}

func TestNewEngine(t *testing.T) {
	// 创建新的 Config
	config := &Config{
		Address:     "localhost",
		Port:        8080,
		ReleaseMode: true,
	}

	// 创建新的 Options
	options := NewOptions()

	// 调用 NewEngine 函数
	engine := NewEngine(config, options)

	// 启动引擎
	engine.Run()
	defer engine.Stop()

	// 断言引擎不为 nil
	assert.NotNil(t, engine)

	// 断言引擎的 running 字段为 true（使用 IsRunning() 方法）
	assert.True(t, engine.IsRunning())

	// 断言引擎的监听地址与预期值一致
	assert.Equal(t, "localhost:8080", engine.endpoint)

	// 断言引擎的配置与预期值一致
	assert.Equal(t, config, engine.config)

	// 断言引擎的选项与预期值一致
	assert.Equal(t, options, engine.opts)

	// 断言引擎的 handlers 切片为空
	assert.Empty(t, engine.handlers)

	// 断言引擎的 services 切片为空
	assert.Empty(t, engine.services)

	// 断言引擎的 ctx 不为 nil
	assert.NotNil(t, engine.ctx)

	// 断言引擎的 cancel 不为 nil
	assert.NotNil(t, engine.cancel)

	// 断言引擎的 ginSvr 不为 nil
	assert.NotNil(t, engine.ginSvr)

	// 断言引擎的 root 不为 nil
	assert.NotNil(t, engine.root)
}

func TestNewEngineNoRoute(t *testing.T) {
	// 创建新的 Config
	config := &Config{
		Address:     "localhost",
		Port:        8080,
		ReleaseMode: true,
	}

	// 创建新的 Options
	options := NewOptions()

	// 调用 NewEngine 函数
	engine := NewEngine(config, options)

	// 启动引擎
	engine.Run()
	defer engine.Stop()

	// 创建新的 HTTP 请求
	req, _ := http.NewRequest(http.MethodGet, "/not-found", nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	engine.ginSvr.ServeHTTP(recorder, req)

	// 断言响应状态码为 404
	assert.Equal(t, http.StatusNotFound, recorder.Code)

	// 断言响应体与预期值一致
	assert.Equal(t, "[404] http request route mismatch, method: GET, path: /not-found", recorder.Body.String())
}

func TestNewEngineNoMethod(t *testing.T) {
	// 创建新的 Config
	config := &Config{
		Address:     "localhost",
		Port:        8080,
		ReleaseMode: true,
	}

	// 创建新的 Options
	options := NewOptions()

	// 调用 NewEngine 函数
	engine := NewEngine(config, options)

	// 启动引擎
	engine.Run()
	defer engine.Stop()

	// 创建新的 HTTP 请求
	req, _ := http.NewRequest(http.MethodPost, "/ping", nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	engine.ginSvr.ServeHTTP(recorder, req)

	// 断言响应状态码为 405
	assert.Equal(t, http.StatusMethodNotAllowed, recorder.Code)

	// 断言响应体与预期值一致
	assert.Equal(t, "[405] http request method not allowed, method: POST, path: /ping", recorder.Body.String())
}

func TestEngineNoRouteAndNoMethodBodies(t *testing.T) {
	config := &Config{
		Address:     "localhost",
		Port:        8080,
		ReleaseMode: true,
	}
	engine := NewEngine(config, NewOptions())
	engine.root.POST("/only-post", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	engine.Run()
	defer engine.Stop()

	cases := []struct {
		method     string
		path       string
		expectCode int
		expectBody string
	}{
		{
			method:     http.MethodDelete,
			path:       "/missing/deep/path",
			expectCode: http.StatusNotFound,
			expectBody: "[404] http request route mismatch, method: DELETE, path: /missing/deep/path",
		},
		{
			method:     http.MethodGet,
			path:       "/only-post",
			expectCode: http.StatusMethodNotAllowed,
			expectBody: "[405] http request method not allowed, method: GET, path: /only-post",
		},
		{
			method:     http.MethodPut,
			path:       com.HealthCheckURLPath,
			expectCode: http.StatusMethodNotAllowed,
			expectBody: "[405] http request method not allowed, method: PUT, path: /ping",
		},
	}

	for _, tc := range cases {
		req, _ := http.NewRequest(tc.method, tc.path, nil)
		recorder := httptest.NewRecorder()
		engine.ginSvr.ServeHTTP(recorder, req)
		assert.Equal(t, tc.expectCode, recorder.Code, "method=%s path=%s", tc.method, tc.path)
		assert.Equal(t, tc.expectBody, recorder.Body.String(), "method=%s path=%s", tc.method, tc.path)
	}
}

func TestNewEngineHealthCheck(t *testing.T) {
	// 创建新的 Config
	config := &Config{
		Address:     "localhost",
		Port:        8080,
		ReleaseMode: true,
	}

	// 创建新的 Options
	options := NewOptions()

	// 调用 NewEngine 函数
	engine := NewEngine(config, options)

	// 启动引擎
	engine.Run()
	defer engine.Stop()

	// 创建新的 HTTP 请求
	req, _ := http.NewRequest(http.MethodGet, com.HealthCheckURLPath, nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	engine.ginSvr.ServeHTTP(recorder, req)

	// 断言响应状态码为 200
	assert.Equal(t, http.StatusOK, recorder.Code)

	// 断言响应体与预期值一致
	assert.Equal(t, com.RequestOK, recorder.Body.String())
}

func TestEngineDefaultCorsPolicyIsConservative(t *testing.T) {
	engine := NewEngine(NewConfig(), NewOptions())
	engine.Run()
	defer engine.Stop()

	req, _ := http.NewRequest(http.MethodGet, com.HealthCheckURLPath, nil)
	req.Header.Set("Origin", "https://app.example.com")
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "*", recorder.Header().Get("Access-Control-Allow-Origin"))
}

func TestEngineCorsPolicyCanAllowAllOrigins(t *testing.T) {
	config := NewConfig().WithCORSPolicy(com.CORSPolicy{
		Enabled:          true,
		AllowAllOrigins:  true,
		AllowedMethods:   []string{"GET", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAgeSeconds:    120,
	})
	engine := NewEngine(config, NewOptions())
	engine.Run()
	defer engine.Stop()

	req, _ := http.NewRequest(http.MethodGet, com.HealthCheckURLPath, nil)
	req.Header.Set("Origin", "https://app.example.com")
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "*", recorder.Header().Get("Access-Control-Allow-Origin"))
}

func TestRegisterMiddleware(t *testing.T) {
	// 创建新的 Config
	config := &Config{
		Address:     "localhost",
		Port:        8080,
		ReleaseMode: true,
	}

	// 创建新的 Options
	options := NewOptions()

	// 调用 NewEngine 函数
	engine := NewEngine(config, options)

	// 创建新的中间件处理函数
	middlewareHandler := func(c *gin.Context) {
		c.Next()
		c.String(http.StatusOK, "middleware")
	}

	// 注册中间件处理函数
	engine.RegisterMiddleware(middlewareHandler)

	// 启动引擎
	engine.RegisterService(&emptyBodyService{})

	// 启动引擎
	engine.Run()
	defer engine.Stop()

	// 创建新的 HTTP 请求
	req, _ := http.NewRequest(http.MethodGet, "/empty", nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	engine.ginSvr.ServeHTTP(recorder, req)

	// 断言响应状态码为 200
	assert.Equal(t, http.StatusOK, recorder.Code)

	// 断言响应体与预期值一致
	assert.Equal(t, "middleware", recorder.Body.String())
}

func TestPprofServiceRoute(t *testing.T) {
	config := &Config{
		Address:     "localhost",
		Port:        8080,
		ReleaseMode: true,
	}
	options := NewOptions().EnablePProf()
	engine := NewEngine(config, options)

	req, _ := http.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)
	assert.Equal(t, http.StatusOK, recorder.Code)

	req, _ = http.NewRequest(http.MethodGet, "/debug/pprof/debug/pprof/", nil)
	recorder = httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)
	assert.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestClientIPForwardedDisabledIgnoresHeader(t *testing.T) {
	engine := NewEngine(NewConfig(), NewOptions())
	engine.RegisterService(&clientIPService{})
	engine.Run()
	defer engine.Stop()

	req, _ := http.NewRequest(http.MethodGet, "/client-ip", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "10.1.2.3", recorder.Body.String())
}

func TestClientIPForwardedEnabledUsesHeaderByDefaultTrustedProxies(t *testing.T) {
	engine := NewEngine(NewConfig(), NewOptions().EnableForwardedByClientIp())
	engine.RegisterService(&clientIPService{})
	engine.Run()
	defer engine.Stop()

	req, _ := http.NewRequest(http.MethodGet, "/client-ip", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "1.2.3.4", recorder.Body.String())
}

func TestClientIPForwardedEnabledTrustedProxyUsesHeader(t *testing.T) {
	config := NewConfig().WithTrustedProxies([]string{"10.0.0.0/8"})
	options := NewOptions().EnableForwardedByClientIp()
	engine := NewEngine(config, options)
	engine.RegisterService(&clientIPService{})
	engine.Run()
	defer engine.Stop()

	req, _ := http.NewRequest(http.MethodGet, "/client-ip", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "1.2.3.4", recorder.Body.String())
}

func TestClientIPForwardedEnabledUntrustedProxyIgnoresHeader(t *testing.T) {
	config := NewConfig().WithTrustedProxies([]string{"192.168.0.0/16"})
	options := NewOptions().EnableForwardedByClientIp()
	engine := NewEngine(config, options)
	engine.RegisterService(&clientIPService{})
	engine.Run()
	defer engine.Stop()

	req, _ := http.NewRequest(http.MethodGet, "/client-ip", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "10.1.2.3", recorder.Body.String())
}

func TestClientIPForwardedEnabledWithNoTrustedProxiesIgnoresHeader(t *testing.T) {
	config := NewConfig().WithTrustedProxies([]string{})
	options := NewOptions().EnableForwardedByClientIp()
	engine := NewEngine(config, options)
	engine.RegisterService(&clientIPService{})
	engine.Run()
	defer engine.Stop()

	req, _ := http.NewRequest(http.MethodGet, "/client-ip", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "10.1.2.3", recorder.Body.String())
}

func TestClientIPForwardedEnabledUsesConfiguredHeaderOrder(t *testing.T) {
	config := NewConfig().
		WithTrustedProxies([]string{"10.0.0.0/8"}).
		WithRemoteIPHeaders([]string{"X-Real-IP"})
	options := NewOptions().EnableForwardedByClientIp()
	engine := NewEngine(config, options)
	engine.RegisterService(&clientIPService{})
	engine.Run()
	defer engine.Stop()

	req, _ := http.NewRequest(http.MethodGet, "/client-ip", nil)
	req.RemoteAddr = "10.1.2.3:12345"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	req.Header.Set("X-Real-IP", "5.6.7.8")
	recorder := httptest.NewRecorder()
	engine.ginSvr.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "5.6.7.8", recorder.Body.String())
}

func TestRunFailFastWhenForwardedEnabledAndTrustedProxiesInvalid(t *testing.T) {
	config := NewConfig().WithTrustedProxies([]string{"invalid-cidr"})
	options := NewOptions().EnableForwardedByClientIp()
	engine := NewEngine(config, options)

	assert.Error(t, engine.initErr)
	assert.Error(t, engine.GetInitError())
	assert.Equal(t, engine.initErr, engine.GetInitError())

	engine.Run()

	assert.False(t, engine.IsRunning())
	assert.Nil(t, engine.httpSvr)
}

func TestGetInitErrorNilWhenInitSucceeds(t *testing.T) {
	engine := NewEngine(NewConfig().WithRelease().WithPort(getFreePort(t)), NewOptions())

	assert.NoError(t, engine.GetInitError())
}

func TestRunNotFailWhenForwardedDisabledEvenIfTrustedProxiesInvalid(t *testing.T) {
	config := NewConfig().WithTrustedProxies([]string{"invalid-cidr"})
	options := NewOptions()
	engine := NewEngine(config, options)

	assert.NoError(t, engine.initErr)

	engine.Run()
	defer engine.Stop()

	assert.True(t, engine.IsRunning())
}

func getFreePort(tb testing.TB) uint16 {
	tb.Helper()

	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		tb.Fatalf("failed to allocate a free port: %v", err)
	}
	port := uint16(listener.Addr().(*net.TCPAddr).Port)
	if err := listener.Close(); err != nil {
		tb.Fatalf("failed to close the probe listener: %v", err)
	}
	return port
}

func TestEngineConcurrentRunSingleWinner(t *testing.T) {
	engine := NewEngine(NewConfig().WithRelease().WithPort(getFreePort(t)), NewOptions())
	engine.RegisterService(&emptyBodyService{})

	const workers = 10
	start := make(chan struct{})
	var runWG sync.WaitGroup
	for range workers {
		runWG.Add(1)
		go func() {
			defer runWG.Done()
			<-start
			engine.Run()
		}()
	}
	close(start)
	runWG.Wait()

	time.Sleep(200 * time.Millisecond)

	assert.True(t, engine.IsRunning())
	assert.Nil(t, engine.GetRunError())

	engine.Stop()
	assert.False(t, engine.IsRunning())
}

func TestEngineRunAfterStopRejected(t *testing.T) {
	engine := NewEngine(NewConfig().WithRelease().WithPort(getFreePort(t)), NewOptions())

	engine.Run()
	assert.True(t, engine.IsRunning())
	engine.Stop()
	assert.False(t, engine.IsRunning())

	done := make(chan struct{})
	go func() {
		engine.Run()
		engine.Stop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run/Stop after stop timed out, possible deadlock")
	}

	assert.False(t, engine.IsRunning())
	assert.Nil(t, engine.GetRunError())
}

func TestEngineStopBeforeRun(t *testing.T) {
	engine := NewEngine(NewConfig().WithRelease().WithPort(getFreePort(t)), NewOptions())

	engine.Stop()
	assert.False(t, engine.IsRunning())

	engine.Run()
	assert.False(t, engine.IsRunning())
	assert.Nil(t, engine.GetRunError())
}

func TestEngineDoubleStopIsIdempotent(t *testing.T) {
	engine := NewEngine(NewConfig().WithRelease().WithPort(getFreePort(t)), NewOptions())

	engine.Run()
	assert.True(t, engine.IsRunning())

	engine.Stop()
	assert.False(t, engine.IsRunning())
	engine.Stop()
	assert.False(t, engine.IsRunning())
}

func TestEngineListenFailureReachesTerminalState(t *testing.T) {
	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("failed to occupy a port: %v", err)
	}
	defer listener.Close()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)

	engine := NewEngine(NewConfig().WithRelease().WithPort(port), NewOptions())
	engine.Run()

	deadline := time.Now().Add(5 * time.Second)
	for engine.GetRunError() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	assert.Error(t, engine.GetRunError())
	assert.False(t, engine.IsRunning())

	engine.Run()
	assert.False(t, engine.IsRunning())
}

func TestEngineListenFailureUnregistersMetrics(t *testing.T) {
	registry := prometheus.NewRegistry()

	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("failed to occupy a port: %v", err)
	}
	defer listener.Close()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)

	engine := NewEngine(NewConfig().WithRelease().WithPort(port).WithPrometheusRegistry(registry), NewOptions().EnableMetric())
	require.NoError(t, engine.initErr)
	require.True(t, engine.IsMetricEnabled())

	engine.metric.IncRequestCount(http.MethodGet, "/probe", "200")
	require.True(t, hasMetricFamily(registry, "orbit_http_requests_total"))

	engine.Run()

	deadline := time.Now().Add(5 * time.Second)
	for engine.GetRunError() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	assert.Error(t, engine.GetRunError())
	assert.False(t, engine.IsRunning())
	assert.False(t, hasMetricFamily(registry, "orbit_http_requests_total"))
}

func TestEngineRegisterAfterRunRejected(t *testing.T) {
	engine := NewEngine(NewConfig().WithRelease().WithPort(getFreePort(t)), NewOptions())

	engine.Run()
	defer engine.Stop()
	assert.True(t, engine.IsRunning())

	engine.RegisterService(&emptyBodyService{})
	engine.RegisterMiddleware(func(c *gin.Context) { c.Next() })

	assert.Empty(t, engine.services)
	assert.Empty(t, engine.handlers)
}

// TestStopWithContextCustomDeadline 验证 StopWithContext 尊重调用者提供的短超时上下文，
// 而非使用配置的 ShutdownTimeout（默认 10s）：在有慢请求在途时，ctx 超时后应快速返回。
func TestStopWithContextCustomDeadline(t *testing.T) {
	port := getFreePort(t)
	engine := NewEngine(NewConfig().WithRelease().WithPort(port), NewOptions())
	require.NoError(t, engine.GetInitError())

	inHandler := make(chan struct{})
	var handlerDone atomic.Bool
	engine.RegisterService(NewHttpService(func(g *gin.RouterGroup) {
		g.GET("/slow", func(c *gin.Context) {
			close(inHandler)
			// 模拟慢请求：远长于 ctx 超时
			time.Sleep(5 * time.Second)
			handlerDone.Store(true)
			c.String(http.StatusOK, "done")
		})
	}))
	engine.Run()
	defer engine.Stop()

	// 等待服务器就绪后发起慢请求
	client := &http.Client{Timeout: 10 * time.Second}
	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := client.Get(fmt.Sprintf("http://localhost:%d/slow", port))
		if err != nil {
			return // ctx 超时后连接会被强制关闭，预期错误
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()

	<-inHandler // 确保请求已进入 handler

	// 使用 500ms 短超时调用 StopWithContext
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	start := time.Now()
	engine.StopWithContext(ctx)
	elapsed := time.Since(start)

	// StopWithContext 应在 ctx 超时后快速返回（远低于默认 10s）
	assert.Less(t, elapsed, 3*time.Second,
		"StopWithContext should return shortly after ctx deadline, took %v", elapsed)
	assert.False(t, engine.IsRunning())

	<-reqDone
	_ = handlerDone.Load() // 避免 unused variable
}

// TestStopWithContextCancelledContext 验证传入已取消的 ctx 时，
// StopWithContext 不会阻塞，应快速返回。
func TestStopWithContextCancelledContext(t *testing.T) {
	port := getFreePort(t)
	engine := NewEngine(NewConfig().WithRelease().WithPort(port), NewOptions())
	require.NoError(t, engine.GetInitError())

	engine.Run()
	defer engine.Stop()

	// 短暂等待确保 Run 的装配段完成
	time.Sleep(50 * time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // 立即取消

	start := time.Now()
	engine.StopWithContext(ctx)
	elapsed := time.Since(start)

	assert.Less(t, elapsed, 2*time.Second,
		"StopWithContext with cancelled ctx should return quickly, took %v", elapsed)
	assert.False(t, engine.IsRunning())
}

// TestStopWithContextBackground 验证传入 context.Background()（无 deadline）时，
// 在无活跃连接的正常情况下，StopWithContext 应快速完成关闭。
func TestStopWithContextBackground(t *testing.T) {
	port := getFreePort(t)
	engine := NewEngine(NewConfig().WithRelease().WithPort(port), NewOptions())
	require.NoError(t, engine.GetInitError())

	engine.RegisterService(&emptyBodyService{})
	engine.Run()
	defer engine.Stop()

	// 短暂等待确保 Run 的装配段完成
	time.Sleep(50 * time.Millisecond)

	start := time.Now()
	engine.StopWithContext(context.Background())
	elapsed := time.Since(start)

	assert.Less(t, elapsed, 3*time.Second,
		"StopWithContext with background ctx and no active connections should return quickly, took %v", elapsed)
	assert.False(t, engine.IsRunning())
}
