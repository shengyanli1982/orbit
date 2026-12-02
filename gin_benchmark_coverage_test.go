// 本文件补齐基准覆盖评估报告认定的 4 个生产高频形态零覆盖缺口：
//   1. skip 路径短路形态：Prometheus 周期性抓取 GET /metrics，请求经完整引擎
//      中间件链（metric 启用）但被 SkipResources 短路 accesslog/metric 采集；
//   2. record=true 请求体捕获形态：开启 EnableRecordRequestBody 的 JSON POST，
//      AccessLogger 经 GenerateRequestBody 完成 body 读取/池化/重放；
//   3. 全组件叠加形态：metric + 请求体捕获 + 响应体缓冲（BodyBuffer）+
//      真实访问日志序列化（zap 写 io.Discard）+ Origin（CORS 头路径）同时开启；
//   4. 缓存命中路径的夹具噪声修复（落在 internal/metric/benchmark_test.go 的
//      BenchmarkCacheHitRate，修复后数值口径与本文件基准可比）。
//
// 基准测量口径说明（与 gin_benchmark_test.go 头部口径一致）：httptest.ResponseRecorder.WriteHeader
// 每次都会克隆响应头（约 3 allocs / 488B per op，头数量越多成本越高），属测试夹具伪影——生产环境
// net/http 服务端不做该克隆。因此本文件各基准的绝对值系统性高于生产等效值，
// 不可直接当作生产数字；但夹具成本恒定，基准之间的差分对比仍然有效。
// 详见 .agent-work-b652f803/reports/pprof-analysis-round1.md §3.1。

package orbit

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/logr"
	com "github.com/shengyanli1982/orbit/common"
	ulog "github.com/shengyanli1982/orbit/utils/log"
	"github.com/stretchr/testify/assert"
)

// benchmarkRequestBodyService 注册 JSON POST 路由，用于请求体捕获类基准。
// handler 刻意不消费请求体：body 读取/池化成本由 AccessLogger 的
// GenerateRequestBody 捕获路径承担（本组基准的测量对象），handler 仅回写
// 极简响应，与 benchmarkService 的极简形态保持同构
type benchmarkRequestBodyService struct{}

func (s *benchmarkRequestBodyService) RegisterGroup(g *gin.RouterGroup) {
	g.POST("/bench/:id", func(ctx *gin.Context) {
		ctx.String(http.StatusCreated, "Created")
	})
}

// benchmarkRequestBodyPayload 是请求体捕获类基准的共享只读载荷（~120B JSON，
// 对应典型小型 API 请求体）。bytes.Reader 对同一 []byte 并发只读安全，
// 供 RunParallel 各 goroutine 每迭代重放使用
var benchmarkRequestBodyPayload = []byte(`{"id":"123","name":"benchmark-payload","description":"orbit request body benchmark payload","tags":["alpha","beta"],"active":true}`)

// BenchmarkEngineSkipPathMetrics 测量 skip 路径短路形态：完整引擎链（metric 启用）
// 下请求 GET /metrics——生产高频形态（Prometheus 周期性抓取）。
// SkipResources 精确匹配 /metrics 使 AccessLogger 与 metric HandlerFunc 直接
// context.Next() 短路（不采集），CORS 无 Origin 走快路径放行，链尾 promhttp
// 真实 gather 指标文本的成本计入测量。参照 BenchmarkEngineMainPath 结构
// （RunParallel + pb.Next，Origin 不设）。
// 与主路径基准（Metric_NoOrigin 请求 /bench/123 走完整采集）差分可得
// "采集成本节省"，与生产侧 "/metrics 抓取不污染请求指标"的观测口径互证
func BenchmarkEngineSkipPathMetrics(b *testing.B) {
	engine := newBenchmarkEngine(b, true)

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)

		for pb.Next() {
			resp := httptest.NewRecorder()
			engine.ginSvr.ServeHTTP(resp, req)
			if resp.Code != http.StatusOK {
				b.Fatalf("unexpected status code: %d, body: %s", resp.Code, resp.Body.String())
			}
		}
	})
}

// BenchmarkEngineRequestBodyRecord 测量 record=true 的请求体捕获形态：
// EnableRecordRequestBody 开启（AccessLogger 的 record 参数经 Engine 装配
// 传递），POST + Content-Type: application/json 使 CanRecordContextBody 门控
// 通过，AccessLogger 在 context.Next() 前经 GenerateRequestBody 捕获请求体。
// 事件函数为 no-op：仅测量捕获成本（池 Get/Reset、io.Copy、body 重置、回池），
// 不含日志编码——日志序列化成本由 RealLog 系基准单独覆盖。
// 引擎与请求形态同主路径 Metric_WithOrigin（metric + Origin），差分值为
// POST+body 捕获的混合增量（方法与 body 两变量并存，粗粒度参考）。
//
// 请求体重放说明（GenerateRequestBody 的 buffer 缓存语义研究结论）：
// GenerateRequestBody 捕获时会读空 req.Body，并将其重置为池化 buffer 底层数组
// 的内存别名（io.NopCloser(bytes.NewReader(buf.Bytes()))），该 buffer 在请求
// 结束后回池——同一 *http.Request 跨迭代复用会使 req.Body 引用已回池内存，
// 其他 goroutine 从池取到同一 buffer 复用时存在跨迭代别名写穿风险，不能依赖
// "自续"语义。故每迭代从共享只读常量重放 body（仅 NopCloser + bytes.NewReader
// 两个分配的夹具成本），保证测量的是框架捕获成本而非重复读取错误
func BenchmarkEngineRequestBodyRecord(b *testing.B) {
	options := NewOptions().EnableMetric().EnableRecordRequestBody()
	engine := newBenchmarkEngineWith(b, newQuietBenchmarkConfig(), options, &benchmarkRequestBodyService{})

	body := benchmarkRequestBodyPayload

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		req := httptest.NewRequest(http.MethodPost, "/bench/123?foo=bar", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://app.example.com")

		for pb.Next() {
			req.Body = io.NopCloser(bytes.NewReader(body))
			resp := httptest.NewRecorder()
			engine.ginSvr.ServeHTTP(resp, req)
			if resp.Code != http.StatusCreated {
				b.Fatalf("unexpected status code: %d, body: %s", resp.Code, resp.Body.String())
			}
		}
	})
}

// BenchmarkEngineFullStack 测量全组件叠加形态（生产最重组件组合的成本上界）：
//   - metric 采集（EnableMetric，含标签缓存/计数/直方图/仪表更新）
//   - 请求体捕获（EnableRecordRequestBody，AccessLogger 的 GenerateRequestBody）
//   - 响应体缓冲（EnableRecordResponseBody，BodyBuffer 中间件的包装/双写/回收）
//   - 真实访问日志（accessLogEventFunc 设为 DefaultAccessEventFunc，日志器为
//     与生产同构的 zap 设施——JSON 序列化与编码成本计入，磁盘 I/O 不计）
//   - Origin 头（CORS 中间件设置跨域响应头路径）
//
// 请求体重放语义同 BenchmarkEngineRequestBodyRecord（每迭代从只读常量重放，
// 规避池化 buffer 别名回池的跨迭代写穿）
func BenchmarkEngineFullStack(b *testing.B) {
	options := NewOptions().EnableMetric().EnableRecordRequestBody().EnableRecordResponseBody()
	config := newQuietBenchmarkConfig().
		WithAccessLogEventFunc(ulog.DefaultAccessEventFunc)
	engine := newBenchmarkEngineWith(b, config, options, &benchmarkRequestBodyService{})

	body := benchmarkRequestBodyPayload

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		req := httptest.NewRequest(http.MethodPost, "/bench/123?foo=bar", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://app.example.com")

		for pb.Next() {
			req.Body = io.NopCloser(bytes.NewReader(body))
			resp := httptest.NewRecorder()
			engine.ginSvr.ServeHTTP(resp, req)
			if resp.Code != http.StatusCreated {
				b.Fatalf("unexpected status code: %d, body: %s", resp.Code, resp.Body.String())
			}
			if respBody := resp.Body.String(); respBody != "Created" {
				b.Fatalf("unexpected body: %q", respBody)
			}
		}
	})
}

// requestLoggerProbeService 在 handler 内捕获 RequestLoggerKey 的注入状态，
// 用于验证注入开关的引擎级语义
type requestLoggerProbeService struct {
	exists bool
	logger *logr.Logger
}

func (s *requestLoggerProbeService) RegisterGroup(g *gin.RouterGroup) {
	g.GET("/probe", func(c *gin.Context) {
		v, ok := c.Get(com.RequestLoggerKey)
		s.exists = ok
		if logger, isLogger := v.(*logr.Logger); isLogger {
			s.logger = logger
		} else {
			s.logger = nil
		}
		c.String(http.StatusOK, "OK")
	})
}

// TestRequestLoggerInjectionOption 验证注入开关的引擎级语义：默认配置下
// AccessLogger 向请求上下文注入 RequestLoggerKey 且为引擎配置的同一 logger
// （现状保持）；DisableRequestLoggerInjection 后不再注入
// （GetLoggerFromContext 回退 DefaultLogrLogger）
func TestRequestLoggerInjectionOption(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)

	t.Run("DefaultInjects", func(t *testing.T) {
		probe := &requestLoggerProbeService{}
		engine := newBenchmarkEngineWith(t, newQuietBenchmarkConfig(), NewOptions().EnableMetric(), probe)

		resp := httptest.NewRecorder()
		engine.ginSvr.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusOK, resp.Code)
		assert.True(t, probe.exists, "RequestLoggerKey must be injected by default")
		assert.Same(t, engine.GetLogger(), probe.logger, "injected logger must be the engine's configured logger")
	})

	t.Run("DisableRequestLoggerInjection", func(t *testing.T) {
		probe := &requestLoggerProbeService{}
		engine := newBenchmarkEngineWith(t, newQuietBenchmarkConfig(), NewOptions().EnableMetric().DisableRequestLoggerInjection(), probe)

		resp := httptest.NewRecorder()
		engine.ginSvr.ServeHTTP(resp, req)
		assert.Equal(t, http.StatusOK, resp.Code)
		assert.False(t, probe.exists, "RequestLoggerKey must not be injected after DisableRequestLoggerInjection")
		assert.Nil(t, probe.logger)
	})
}

// BenchmarkEngineMainPathNoRequestLogger 测量关闭 RequestLoggerKey 注入的
// 主路径形态：形态复刻 BenchmarkEngineMainPath/Metric_WithOrigin（metric +
// Origin + RunParallel + pb.Next）叠加 DisableRequestLoggerInjection——
// 跳过 AccessLogger 的 context.Set（pprof：Set 214ns CPU + 2 allocs +
// 328B/op，gin 每请求重建 Keys map）。与 Metric_WithOrigin 差分可得注入成本
func BenchmarkEngineMainPathNoRequestLogger(b *testing.B) {
	options := NewOptions().EnableMetric().DisableRequestLoggerInjection()
	engine := newBenchmarkEngineWith(b, newQuietBenchmarkConfig(), options, &benchmarkService{})

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		req := httptest.NewRequest(http.MethodGet, "/bench/123?foo=bar", nil)
		req.Header.Set("Origin", "https://app.example.com")

		for pb.Next() {
			resp := httptest.NewRecorder()
			engine.ginSvr.ServeHTTP(resp, req)
			if resp.Code != http.StatusOK {
				b.Fatalf("unexpected status code: %d, body: %s", resp.Code, resp.Body.String())
			}
		}
	})
}
