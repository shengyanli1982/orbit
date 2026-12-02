package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/logr"
	"github.com/shengyanli1982/orbit/utils/log"
	"github.com/stretchr/testify/assert"
)

// 与 orbit 引擎一致的测试装配默认值（对齐 config.go 的
// defaultTrustedProxies / defaultRemoteIPHeaders 及 gin.go 的装配逻辑）
var (
	fastClientIPTestTrustedProxies  = []string{"0.0.0.0/0", "::/0"}
	fastClientIPTestRemoteIPHeaders = []string{"X-Forwarded-For", "X-Real-IP"}
)

// TestFastClientIPAlignsWithClientIP 表驱动验证快路径与 ClientIP 的行为对齐：
// 命中（ok=true）时 fastClientIP 结果必须等于同条件 context.ClientIP()；
// 未命中场景断言走慢路径（由调用方回退 ClientIP()，其正确性是 gin 的责任）
func TestFastClientIPAlignsWithClientIP(t *testing.T) {
	cases := []struct {
		name              string
		remoteAddr        string
		forwardByClientIP bool
		trustedPlatform   string
		headers           map[string]string
		wantFastHit       bool
	}{
		{
			name:              "IPv4_NoHeader_ForwardOff",
			remoteAddr:        "192.0.2.1:1234",
			forwardByClientIP: false,
			wantFastHit:       true,
		},
		{
			name:              "IPv4_NoHeader_ForwardOn",
			remoteAddr:        "192.0.2.1:1234",
			forwardByClientIP: true,
			wantFastHit:       true,
		},
		{
			name:              "IPv4_XFF_ForwardOn",
			remoteAddr:        "192.0.2.1:1234",
			forwardByClientIP: true,
			headers:           map[string]string{"X-Forwarded-For": "203.0.113.7"},
			wantFastHit:       false,
		},
		{
			// ForwardedByClientIP=false 时 gin 本就忽略转发头，快路径与
			// ClientIP 都退化为 RemoteAddr 的 IP 部分，仍可命中
			name:              "IPv4_XFF_ForwardOff",
			remoteAddr:        "192.0.2.1:1234",
			forwardByClientIP: false,
			headers:           map[string]string{"X-Forwarded-For": "203.0.113.7"},
			wantFastHit:       true,
		},
		{
			name:              "IPv4_XRealIP_ForwardOn",
			remoteAddr:        "192.0.2.1:1234",
			forwardByClientIP: true,
			headers:           map[string]string{"X-Real-IP": "203.0.113.8"},
			wantFastHit:       false,
		},
		{
			name:              "IPv6_Bracketed_NoHeader_ForwardOff",
			remoteAddr:        "[2001:db8::1]:443",
			forwardByClientIP: false,
			wantFastHit:       false,
		},
		{
			name:              "IPv6_Bracketed_ForwardOn_XFF",
			remoteAddr:        "[2001:db8::1]:443",
			forwardByClientIP: true,
			headers:           map[string]string{"X-Forwarded-For": "203.0.113.7"},
			wantFastHit:       false,
		},
		{
			// 无括号 IPv6：SplitHostPort 按最后一个冒号切分，host 含 ':' 走慢路径
			name:              "IPv6_Unbracketed_NoHeader",
			remoteAddr:        "::1:8080",
			forwardByClientIP: false,
			wantFastHit:       false,
		},
		{
			// 4-in-6 映射形态：ClientIP 会规范化为点分 IPv4，快路径不命中避免分歧
			name:              "IPv4In6_Bracketed_NoHeader",
			remoteAddr:        "[::ffff:192.0.2.1]:443",
			forwardByClientIP: false,
			wantFastHit:       false,
		},
		{
			name:              "IPv4_PlatformHeader",
			remoteAddr:        "192.0.2.1:1234",
			forwardByClientIP: true,
			trustedPlatform:   "CF-Connecting-IP",
			headers:           map[string]string{"CF-Connecting-IP": "198.51.100.9"},
			wantFastHit:       false,
		},
		{
			// RemoteAddr 缺端口：SplitHostPort 报错，走慢路径
			name:              "IPv4_NoPort",
			remoteAddr:        "192.0.2.1",
			forwardByClientIP: false,
			wantFastHit:       false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 装配对齐 orbit 引擎（gin.go initGinEngine）：
			// RemoteIPHeaders 始终克隆默认值，ForwardedByClientIP 开启时才设置 TrustedProxies
			router := gin.New()
			router.ForwardedByClientIP = tc.forwardByClientIP
			router.RemoteIPHeaders = append([]string(nil), fastClientIPTestRemoteIPHeaders...)
			if tc.forwardByClientIP {
				if err := router.SetTrustedProxies(append([]string(nil), fastClientIPTestTrustedProxies...)); err != nil {
					t.Fatalf("SetTrustedProxies failed: %v", err)
				}
			}
			if tc.trustedPlatform != "" {
				router.TrustedPlatform = tc.trustedPlatform
			}

			var (
				slowIP string
				fastIP string
				hit    bool
			)
			router.GET("/test", func(c *gin.Context) {
				slowIP = c.ClientIP()
				fastIP, hit = fastClientIP(router, c)
				c.Status(http.StatusOK)
			})

			req, _ := http.NewRequest(http.MethodGet, "/test", nil)
			req.RemoteAddr = tc.remoteAddr
			for key, value := range tc.headers {
				req.Header.Set(key, value)
			}
			router.ServeHTTP(httptest.NewRecorder(), req)

			assert.Equal(t, tc.wantFastHit, hit, "fastClientIP hit expectation")
			if hit {
				assert.Equal(t, slowIP, fastIP,
					"快路径命中时结果必须与同条件 context.ClientIP() 一致")
			}
		})
	}
}

// TestAccessLogger_ClientIPReadAfterNext 验证 P3-1：clientIP 计算位于 defer
// （context.Next() 之后），用户中间件在 Next 期间回写转发头注入的客户端 IP
// 才能被 access log 感知
func TestAccessLogger_ClientIPReadAfterNext(t *testing.T) {
	var gotIP string
	logEventFunc := func(_ *logr.Logger, event *log.LogEvent) {
		gotIP = event.IP
	}

	logger := logr.Discard()

	router := gin.New()
	router.ForwardedByClientIP = true
	router.RemoteIPHeaders = append([]string(nil), fastClientIPTestRemoteIPHeaders...)
	if err := router.SetTrustedProxies(append([]string(nil), fastClientIPTestTrustedProxies...)); err != nil {
		t.Fatalf("SetTrustedProxies failed: %v", err)
	}
	router.Use(AccessLogger(router, &logger, logEventFunc, false, true))

	// 用户中间件：Next 前回写 X-Forwarded-For，模拟转发头注入真实客户端 IP
	router.Use(func(c *gin.Context) {
		c.Request.Header.Set("X-Forwarded-For", "203.0.113.7")
		c.Next()
	})

	router.GET("/test", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	router.ServeHTTP(httptest.NewRecorder(), req)

	assert.Equal(t, "203.0.113.7", gotIP,
		"clientIP must be computed after context.Next() to capture user-middleware injected forwarding header")
}
