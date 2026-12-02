package middleware

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/logr"
	com "github.com/shengyanli1982/orbit/common"
	"github.com/shengyanli1982/orbit/utils/httptool"
	"github.com/shengyanli1982/orbit/utils/log"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap/zapcore"
)

func TestCors(t *testing.T) {
	// 创建一个新的 gin 引擎
	router := gin.New()

	// 创建测试处理器
	handler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "OK"})
	}

	// 向路由添加 Cors 中间件
	router.Use(Cors())

	// 向路由注册测试处理器
	router.GET("/test", handler)

	// 创建测试请求
	req, _ := http.NewRequest(http.MethodGet, "/test", nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	router.ServeHTTP(recorder, req)

	// 断言响应状态码为 200
	assert.Equal(t, http.StatusOK, recorder.Code)

	header := recorder.Header()
	assert.Empty(t, header.Get("Access-Control-Allow-Origin"))
	assert.Empty(t, header.Get("Access-Control-Allow-Methods"))
	assert.Empty(t, header.Get("Access-Control-Allow-Headers"))
	assert.Empty(t, header.Get("Access-Control-Expose-Headers"))
	assert.Empty(t, header.Get("Access-Control-Allow-Credentials"))
	assert.Empty(t, header.Get("Access-Control-Max-Age"))
	assert.Equal(t, "{\"message\":\"OK\"}", recorder.Body.String())
}

func TestCorsWithPolicyDisabled(t *testing.T) {
	router := gin.New()
	router.Use(CorsWithPolicy(com.CORSPolicy{Enabled: false}))
	router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://app.example.com")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
}

func TestCorsWithPolicyWhitelist(t *testing.T) {
	router := gin.New()
	router.Use(CorsWithPolicy(com.CORSPolicy{
		Enabled:          true,
		AllowedOrigins:   []string{"https://app.example.com"},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type"},
		ExposeHeaders:    []string{"X-Request-Id"},
		AllowCredentials: true,
		MaxAgeSeconds:    600,
	}))
	router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://app.example.com")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "https://app.example.com", recorder.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "Origin", recorder.Header().Get("Vary"))
}

func TestCorsWithPolicyWhitelistReject(t *testing.T) {
	router := gin.New()
	router.Use(CorsWithPolicy(com.CORSPolicy{
		Enabled:        true,
		AllowedOrigins: []string{"https://app.example.com"},
	}))
	router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
}

func TestCors_PreflightAndEdgeCases(t *testing.T) {
	t.Run("OPTIONS_AllowAll", func(t *testing.T) {
		router := gin.New()
		router.Use(Cors())
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		req, _ := http.NewRequest(http.MethodOptions, "/test", nil)
		req.Header.Set("Origin", "https://app.example.com")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusNoContent, recorder.Code)
		assert.Equal(t, "*", recorder.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "true", recorder.Header().Get("Access-Control-Allow-Credentials"))
		assert.Empty(t, recorder.Body.String(), "OPTIONS should have empty body")
	})

	t.Run("OPTIONS_Whitelist_Match", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{
			Enabled:          true,
			AllowedOrigins:   []string{"https://app.example.com"},
			AllowedMethods:   []string{"GET"},
			AllowedHeaders:   []string{"Content-Type"},
			AllowCredentials: true,
			MaxAgeSeconds:    300,
		}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		req, _ := http.NewRequest(http.MethodOptions, "/test", nil)
		req.Header.Set("Origin", "https://app.example.com")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusNoContent, recorder.Code)
		assert.Equal(t, "https://app.example.com", recorder.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "Origin", recorder.Header().Get("Vary"))
		assert.Equal(t, "GET", recorder.Header().Get("Access-Control-Allow-Methods"))
		assert.Equal(t, "300", recorder.Header().Get("Access-Control-Max-Age"))
	})

	t.Run("OPTIONS_Whitelist_Reject", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{
			Enabled:          true,
			AllowedOrigins:   []string{"https://app.example.com"},
			AllowCredentials: true,
		}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		req, _ := http.NewRequest(http.MethodOptions, "/test", nil)
		req.Header.Set("Origin", "https://evil.example.com")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		// 不允许 origin 的预检返回 403（对齐 gin-contrib/cors），服务端观测与浏览器侧
		// CORS 失败口径一致，不再以 204 伪装成功
		assert.Equal(t, http.StatusForbidden, recorder.Code)
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("OPTIONS_Disabled", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{Enabled: false}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		req, _ := http.NewRequest(http.MethodOptions, "/test", nil)
		req.Header.Set("Origin", "https://app.example.com")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("AllowAllOrigins_WithOrigin", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{
			Enabled:          true,
			AllowAllOrigins:  true,
			AllowedMethods:   []string{"GET"},
			AllowCredentials: false,
			MaxAgeSeconds:    0,
		}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		req, _ := http.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("Origin", "https://app.example.com")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "*", recorder.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "false", recorder.Header().Get("Access-Control-Allow-Credentials"))
		assert.Empty(t, recorder.Header().Get("Vary"), "AllowAllOrigins should not set Vary")
		assert.Empty(t, recorder.Header().Get("Access-Control-Max-Age"), "MaxAge 0 should not emit header")
	})

	t.Run("AllowAllOrigins_NoOrigin", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{
			Enabled:         true,
			AllowAllOrigins: true,
			AllowedMethods:  []string{"GET"},
		}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		req, _ := http.NewRequest(http.MethodGet, "/test", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "{\"message\":\"OK\"}", recorder.Body.String())
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Methods"))
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Headers"))
		assert.Empty(t, recorder.Header().Get("Access-Control-Expose-Headers"))
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Credentials"))
		assert.Empty(t, recorder.Header().Get("Access-Control-Max-Age"))
		assert.Empty(t, recorder.Header().Get("Vary"))
	})

	t.Run("AllowAllOrigins_NoOrigin_OPTIONS", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{
			Enabled:         true,
			AllowAllOrigins: true,
		}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })
		router.OPTIONS("/test", func(c *gin.Context) { c.String(http.StatusOK, "user-options") })

		req, _ := http.NewRequest(http.MethodOptions, "/test", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		// 无 Origin 的 OPTIONS 属普通流量（CORS 预检必带 Origin），必须放行至用户路由，
		// 同时保持"无 Origin 不写 CORS 头"的既定设计
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "user-options", recorder.Body.String())
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Methods"))
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Headers"))
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Credentials"))
	})

	t.Run("FastPath_NoOrigin_NotAllowAll", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{
			Enabled:        true,
			AllowedOrigins: []string{"https://app.example.com"},
		}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		req, _ := http.NewRequest(http.MethodGet, "/test", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("FastPath_NoOrigin_NotAllowAll_OPTIONS", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{
			Enabled:        true,
			AllowedOrigins: []string{"https://app.example.com"},
		}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })
		router.OPTIONS("/test", func(c *gin.Context) { c.String(http.StatusOK, "user-options") })

		req, _ := http.NewRequest(http.MethodOptions, "/test", nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		// 无 Origin 快路径与策略无关：一律放行且不写 CORS 头
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "user-options", recorder.Body.String())
		assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("Wildcard_AllowedOrigins", func(t *testing.T) {
		router := gin.New()
		router.Use(CorsWithPolicy(com.CORSPolicy{
			Enabled:          true,
			AllowedOrigins:   []string{"*"},
			AllowedMethods:   []string{"GET"},
			AllowCredentials: true,
		}))
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		req, _ := http.NewRequest(http.MethodGet, "/test", nil)
		req.Header.Set("Origin", "https://any.example.com")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "https://any.example.com", recorder.Header().Get("Access-Control-Allow-Origin"))
		assert.Equal(t, "Origin", recorder.Header().Get("Vary"))
	})

	t.Run("ConcurrentRequests", func(t *testing.T) {
		router := gin.New()
		router.Use(Cors())
		router.GET("/test", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "OK"}) })

		const goroutines = 32
		const iterations = 100
		var wg sync.WaitGroup
		wg.Add(goroutines)
		errCh := make(chan string, goroutines*iterations)
		for range goroutines {
			go func() {
				defer wg.Done()
				for i := range iterations {
					method := http.MethodGet
					if i%5 == 0 {
						method = http.MethodOptions
					}
					req, _ := http.NewRequest(method, "/test", nil)
					req.Header.Set("Origin", "https://app.example.com")
					recorder := httptest.NewRecorder()
					router.ServeHTTP(recorder, req)
					if recorder.Header().Get("Access-Control-Allow-Origin") != "*" {
						errCh <- fmt.Sprintf("unexpected Allow-Origin: %q", recorder.Header().Get("Access-Control-Allow-Origin"))
						return
					}
				}
			}()
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatal(err)
		}
	})
}

// TestCors_NoOrigin_OptionsReachesUserRoute 验证无 Origin 的 OPTIONS 请求不被 CORS
// 中间件短路为 204：CORS 预检必带 Origin，无 Origin 的请求属普通流量，用户显式注册的
// OPTIONS 路由必须可达（缺陷 #3），同时保持"无 Origin 不写 CORS 头"的既定设计。
func TestCors_NoOrigin_OptionsReachesUserRoute(t *testing.T) {
	router := gin.New()
	router.Use(Cors())

	reached := false
	router.OPTIONS("/x", func(c *gin.Context) {
		reached = true
		c.String(http.StatusOK, "options-handler")
	})

	req, _ := http.NewRequest(http.MethodOptions, "/x", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.True(t, reached, "user-registered OPTIONS route must be reachable for requests without Origin")
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "options-handler", recorder.Body.String())
	assert.Empty(t, recorder.Header().Get("Access-Control-Allow-Origin"))
}

func TestFormatDurationMs(t *testing.T) {
	baseline := func(ns int64) string {
		ms := float64(ns) / 1e6
		return strconv.FormatFloat(math.Round(ms*100)/100, 'f', -1, 64) + "ms"
	}

	cases := []int64{
		0,
		1,
		500_000,
		999_999,
		1_000_000,
		1_234_567,
		1_500_000,
		123_456_789,
		1_234_567_890_123,
		math.MaxInt64 / 4,
	}
	for _, ns := range cases {
		assert.Equal(t, baseline(ns), formatDurationMs(ns), "ns=%d", ns)
	}
}

func TestAccessLogger(t *testing.T) {
	// 创建一个新的 gin 引擎
	router := gin.New()

	// 创建测试处理器
	handler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "OK"})
	}

	// 创建测试 logger
	buff := bytes.NewBuffer(make([]byte, 0, 1024))
	logger := log.NewZapLogger(zapcore.AddSync(buff), false).GetLogrLogger()

	// 创建测试日志事件函数
	logEventFunc := func(logger *logr.Logger, event *log.LogEvent) {
		logger.Info(event.Message)
	}

	// 向路由添加 AccessLogger 中间件
	router.Use(AccessLogger(router, logger, logEventFunc, true, true))

	// 向路由注册测试处理器
	router.GET("/test", handler)

	// 创建测试请求
	req, _ := http.NewRequest(http.MethodGet, "/test", nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	router.ServeHTTP(recorder, req)

	// 断言响应状态码为 200
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "{\"message\":\"OK\"}", recorder.Body.String())

	// 打印日志缓冲区内容
	fmt.Println(buff.String())

	// 断言日志缓冲区包含期望的消息
	assert.Contains(t, buff.String(), "http server access log", "buffer should contain the message")
}

func TestLogrAccessLogger(t *testing.T) {
	// 创建一个新的 gin 引擎
	router := gin.New()

	// 创建测试处理器
	handler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "OK"})
	}

	// 创建测试 logger
	buff := bytes.NewBuffer(make([]byte, 0, 1024))
	logger := log.NewLogrLogger(buff, false).GetLogrLogger()

	// 创建测试日志事件函数
	logEventFunc := func(logger *logr.Logger, event *log.LogEvent) {
		logger.Info(event.Message, "code", event.Code, "method", event.Method, "path", event.Path)
	}

	// 向路由添加 AccessLogger 中间件
	router.Use(AccessLogger(router, logger, logEventFunc, true, true))

	// 向路由注册测试处理器
	router.GET("/test", handler)

	// 创建测试请求
	req, _ := http.NewRequest(http.MethodGet, "/test", nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	router.ServeHTTP(recorder, req)

	// 断言响应状态码为 200
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "{\"message\":\"OK\"}", recorder.Body.String())

	// 打印日志缓冲区内容
	fmt.Println(buff.String())

	// 断言日志缓冲区包含期望的消息
	assert.Contains(t, buff.String(), "http server access log", "buffer should contain the message")
}

func TestAccessLoggerSkipsInternalResources(t *testing.T) {
	router := gin.New()

	handler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "OK"})
	}

	buff := bytes.NewBuffer(make([]byte, 0, 1024))
	logger := log.NewZapLogger(zapcore.AddSync(buff), false).GetLogrLogger()

	loggedPaths := make([]string, 0, 2)
	logEventFunc := func(logger *logr.Logger, event *log.LogEvent) {
		loggedPaths = append(loggedPaths, event.Path)
		logger.Info(event.Message, "path", event.Path)
	}

	router.Use(AccessLogger(router, logger, logEventFunc, true, true))
	router.GET(com.HealthCheckURLPath, handler)
	router.GET("/test", handler)

	req, _ := http.NewRequest(http.MethodGet, com.HealthCheckURLPath, nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Empty(t, loggedPaths, "internal resource path must not emit access log event")

	req, _ = http.NewRequest(http.MethodGet, "/test", nil)
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, []string{"/test"}, loggedPaths)
	assert.Contains(t, buff.String(), "http server access log", "buffer should contain the message")
}

// TestAccessLogger_RequestIDReadAfterNext 验证 P0-1 缺陷修复：AccessLogger 必须在
// context.Next() 之后读取 requestID，使用户中间件（如 requestid bridge）通过回写请求头
// 注入的请求 ID 可被正确捕获。
func TestAccessLogger_RequestIDReadAfterNext(t *testing.T) {
	var capturedID string
	logEventFunc := func(_ *logr.Logger, event *log.LogEvent) {
		capturedID = event.ID
	}

	logger := logr.Discard()

	router := gin.New()
	router.Use(AccessLogger(router, &logger, logEventFunc, false, true))

	// 用户中间件：在 context.Next() 之前（即 AccessLogger 调用 Next 后进入此处）
	// 回写 X-Request-Id 到请求头，模拟 requestid bridge 行为
	router.Use(func(c *gin.Context) {
		c.Request.Header.Set("X-Request-Id", "test-bridge-id")
		c.Next()
	})

	router.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "test-bridge-id", capturedID,
		"AccessLogger must read requestID after context.Next() to capture user-middleware injected ID")
}

func TestRecovery(t *testing.T) {
	// 创建一个新的 gin 引擎
	router := gin.New()

	// 创建测试处理器
	handler := func(c *gin.Context) {
		panic("test panic")
	}

	// 创建测试 logger
	buff := bytes.NewBuffer(make([]byte, 0, 1024))
	logger := log.NewZapLogger(zapcore.AddSync(buff), false).GetLogrLogger()

	// 向路由添加 Recovery 中间件
	router.Use(Recovery(logger, log.DefaultRecoveryEventFunc, true))

	// 向路由注册测试处理器
	router.GET("/test", handler)

	// 创建测试请求
	req, _ := http.NewRequest(http.MethodGet, "/test", nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	router.ServeHTTP(recorder, req)

	// 断言响应状态码为 500
	assert.Equal(t, http.StatusInternalServerError, recorder.Code)
	assert.Equal(t, "[500] http server internal error, method: GET, path: /test", recorder.Body.String())

	// 打印日志缓冲区内容
	fmt.Println(buff.String())

	// 断言日志缓冲区包含期望的消息
	assert.Contains(t, buff.String(), "http server recovery from panic", "buffer should contain the message")
}

func TestLogrRecovery(t *testing.T) {
	// 创建一个新的 gin 引擎
	router := gin.New()

	// 创建测试处理器
	handler := func(c *gin.Context) {
		panic("test panic")
	}

	// 创建测试 logger
	buff := bytes.NewBuffer(make([]byte, 0, 1024))
	logger := log.NewLogrLogger(buff, false).GetLogrLogger()

	// 向路由添加 Recovery 中间件
	router.Use(Recovery(logger, log.DefaultRecoveryEventFunc, true))

	// 向路由注册测试处理器
	router.GET("/test", handler)

	// 创建测试请求
	req, _ := http.NewRequest(http.MethodGet, "/test", nil)

	// 创建测试响应记录器
	recorder := httptest.NewRecorder()

	// 执行请求
	router.ServeHTTP(recorder, req)

	// 断言响应状态码为 500
	assert.Equal(t, http.StatusInternalServerError, recorder.Code)
	assert.Equal(t, "[500] http server internal error, method: GET, path: /test", recorder.Body.String())

	// 打印日志缓冲区内容
	fmt.Println(buff.String())

	// 断言日志缓冲区包含期望的消息
	assert.Contains(t, buff.String(), "http server recovery from panic", "buffer should contain the message")
}

func TestHeaderFirstValue(t *testing.T) {
	tests := []struct {
		name   string
		header http.Header
		key    string
		want   string
	}{
		{
			name:   "present single value",
			header: http.Header{com.HttpHeaderContentType: []string{"application/json"}},
			key:    com.HttpHeaderContentType,
			want:   "application/json",
		},
		{
			name:   "missing key",
			header: http.Header{},
			key:    com.HttpHeaderRequestID,
			want:   "",
		},
		{
			name:   "multiple values takes first",
			header: http.Header{com.HttpHeaderForwardedFor: []string{"10.0.0.1", "10.0.0.2"}},
			key:    com.HttpHeaderForwardedFor,
			want:   "10.0.0.1",
		},
		{
			name:   "empty slice",
			header: http.Header{com.HttpHeaderRequestID: {}},
			key:    com.HttpHeaderRequestID,
			want:   "",
		},
		{
			name:   "nil header",
			header: nil,
			key:    "Origin",
			want:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := headerFirstValue(tt.header, tt.key)
			assert.Equal(t, tt.want, got)
			if tt.header != nil {
				assert.Equal(t, tt.header.Get(tt.key), got)
			}
		})
	}
}

// TestAccessLogger_EventIPUsesClientIP 验证 #21：AccessLogger 的 event.IP 口径与
// Recovery 对齐——统一使用 context.ClientIP()（ForwardedByClientIP 启用时经
// X-Forwarded-For/X-Real-IP 与 TrustedProxies 解析）；event.EndPoint 保留原始 RemoteAddr。
func TestAccessLogger_EventIPUsesClientIP(t *testing.T) {
	var gotIP, gotEndPoint string
	logEventFunc := func(_ *logr.Logger, event *log.LogEvent) {
		gotIP = event.IP
		gotEndPoint = event.EndPoint
	}

	logger := logr.Discard()

	router := gin.New()
	router.Use(AccessLogger(router, &logger, logEventFunc, false, true))
	router.GET("/test", func(c *gin.Context) { c.Status(http.StatusOK) })

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "203.0.113.7", gotIP, "event.IP must use context.ClientIP() to align with Recovery")
	assert.Equal(t, "192.0.2.1:1234", gotEndPoint, "event.EndPoint must keep the raw RemoteAddr")
}

func TestAccessLoggerMultiValueHeaders(t *testing.T) {
	var gotID, gotAgent, gotForwarded, gotContentType string

	logEventFunc := func(_ *logr.Logger, event *log.LogEvent) {
		gotID = event.ID
		gotAgent = event.Agent
		gotForwarded = event.ForwardedFor
		gotContentType = event.ReqContentType
	}

	logger := logr.Discard()

	router := gin.New()
	router.Use(AccessLogger(router, &logger, logEventFunc, false, true))
	router.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	req.Header[com.HttpHeaderForwardedFor] = []string{"10.0.0.1", "10.0.0.2"}
	req.Header[com.HttpHeaderRequestID] = []string{"req-first", "req-second"}
	req.Header["User-Agent"] = []string{"orbit-agent", "orbit-agent-2"}
	req.Header[com.HttpHeaderContentType] = []string{"application/json", "text/plain"}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "10.0.0.1", gotForwarded)
	assert.Equal(t, req.Header.Get(com.HttpHeaderForwardedFor), gotForwarded)
	assert.Equal(t, "req-first", gotID)
	assert.Equal(t, "orbit-agent", gotAgent)
	assert.Equal(t, "application/json", gotContentType)
}

// errBodyReader 模拟请求体读取失败，用于触发 GenerateRequestBody 的错误路径
type errBodyReader struct{}

func (r *errBodyReader) Read(p []byte) (int, error) {
	return 0, errors.New("read failure")
}

// TestAccessLogger_RequestBodyGenerateFailureKeepsEmptyEventBody 验证 P1-3 调用方修复：
// 请求体读取失败时 event.ReqBody 必须保持为空，不得把错误内容伪装成请求体写入日志。
func TestAccessLogger_RequestBodyGenerateFailureKeepsEmptyEventBody(t *testing.T) {
	var gotReqBody string
	logEventFunc := func(_ *logr.Logger, event *log.LogEvent) {
		gotReqBody = event.ReqBody
	}

	logger := logr.Discard()

	router := gin.New()
	router.Use(AccessLogger(router, &logger, logEventFunc, true, true))
	router.POST("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodPost, "/test", io.NopCloser(&errBodyReader{}))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Empty(t, gotReqBody, "event.ReqBody must stay empty when request body generation fails")
}

// TestAccessLogger_InjectLoggerToggle 验证注入开关语义：injectLogger=true 时
// 向请求上下文注入 RequestLoggerKey 且为传入的同一 logger 实例；
// injectLogger=false 时键不存在（回退语义由 GetLoggerFromContext 保证）
func TestAccessLogger_InjectLoggerToggle(t *testing.T) {
	discard := logr.Discard()

	check := func(inject bool) (bool, any) {
		var (
			exists bool
			value  any
		)
		router := gin.New()
		router.Use(AccessLogger(router, &discard, func(_ *logr.Logger, _ *log.LogEvent) {}, false, inject))
		router.GET("/test", func(c *gin.Context) {
			value, exists = c.Get(com.RequestLoggerKey)
			c.Status(http.StatusOK)
		})
		req, _ := http.NewRequest(http.MethodGet, "/test", nil)
		router.ServeHTTP(httptest.NewRecorder(), req)
		return exists, value
	}

	t.Run("Inject", func(t *testing.T) {
		exists, value := check(true)
		assert.True(t, exists, "RequestLoggerKey must be injected when injectLogger is true")
		if logger, ok := value.(*logr.Logger); assert.True(t, ok, "injected value must be *logr.Logger") {
			assert.Same(t, &discard, logger, "injected logger must be the same instance passed to AccessLogger")
		}
	})

	t.Run("NoInject", func(t *testing.T) {
		exists, _ := check(false)
		assert.False(t, exists, "RequestLoggerKey must not be injected when injectLogger is false")
	})
}

// TestAccessLogger_RequestBodyBufferNotReturnedWhenRecordDisabled 验证
// record=false 时的回池门控：框架路径不读取请求体，用户经 GenerateRequestBody/
// ParseRequestBody 写入的 buffer 不被回池（由 GC 兜底），其内容在请求结束后
// 保持原样（回池会 Reset 清空）
func TestAccessLogger_RequestBodyBufferNotReturnedWhenRecordDisabled(t *testing.T) {
	var captured *bytes.Buffer

	logger := logr.Discard()

	router := gin.New()
	router.Use(AccessLogger(router, &logger, func(_ *logr.Logger, _ *log.LogEvent) {}, false, false))
	router.POST("/test", func(c *gin.Context) {
		// 模拟用户路径：record=false 下用户自行生成请求体并写入上下文键
		_, err := httptool.GenerateRequestBody(c)
		assert.NoError(t, err)
		if v, ok := c.Get(com.RequestBodyBufferKey); ok {
			if b, ok := v.(*bytes.Buffer); ok {
				captured = b
			}
		}
		c.Status(http.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodPost, "/test", strings.NewReader("payload"))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), req)

	if assert.NotNil(t, captured, "user-generated buffer must exist in context") {
		assert.Equal(t, "payload", captured.String(),
			"record=false 时用户写入的 buffer 不得回池（回池会 Reset 清空内容）")
	}
}
