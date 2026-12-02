package metric

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/logr"
	"github.com/go-logr/zapr"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// capturedInfo 记录单次 Info 调用的消息与键值参数
type capturedInfo struct {
	msg           string
	keysAndValues []any
}

// captureInfoSink 是捕获 Info 调用参数的 logr.LogSink 测试桩
type captureInfoSink struct {
	mu    sync.Mutex
	infos []capturedInfo
}

func (s *captureInfoSink) Init(logr.RuntimeInfo) {}
func (s *captureInfoSink) Enabled(int) bool      { return true }
func (s *captureInfoSink) Info(_ int, msg string, kv ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.infos = append(s.infos, capturedInfo{msg: msg, keysAndValues: slices.Clone(kv)})
}
func (s *captureInfoSink) Error(error, string, ...any)    {}
func (s *captureInfoSink) WithValues(...any) logr.LogSink { return s }
func (s *captureInfoSink) WithName(string) logr.LogSink   { return s }

// TestErrorLogPrintlnEmitsPairedErrorField 验证 P1-2：Println 必须遵守 logr
// 键值成对契约——错误详情合并为单个 "error" 字符串字段，Info 收到偶数个 kv，
// 避免奇数参数触发 zapr DPanic 路径。
func TestErrorLogPrintlnEmitsPairedErrorField(t *testing.T) {
	sink := &captureInfoSink{}
	logger := logr.New(sink)
	errorLog := NewErrorLog(&logger)

	errorLog.Println("register collector failed:", errors.New("boom"))

	require.Len(t, sink.infos, 1)
	info := sink.infos[0]
	assert.Equal(t, "prometheus metric error", info.msg)
	require.Len(t, info.keysAndValues, 2)
	assert.Equal(t, "error", info.keysAndValues[0])
	assert.Equal(t, "register collector failed:boom", info.keysAndValues[1])
}

// TestErrorLogPrintlnSingleArgument 验证单参数（奇数）场景：
// promhttp 以 Println(err) 形式上报错误时同样保持 kv 成对。
func TestErrorLogPrintlnSingleArgument(t *testing.T) {
	sink := &captureInfoSink{}
	logger := logr.New(sink)
	errorLog := NewErrorLog(&logger)

	errorLog.Println(errors.New("gather failed"))

	require.Len(t, sink.infos, 1)
	info := sink.infos[0]
	assert.Equal(t, "prometheus metric error", info.msg)
	require.Len(t, info.keysAndValues, 2)
	assert.Equal(t, "error", info.keysAndValues[0])
	assert.Equal(t, "gather failed", info.keysAndValues[1])
}

// TestServerMetricsHandlerFuncDoesNotLogContextErrors 验证 #8：metric 中间件不承担
// 错误日志职责——context.Errors 由 AccessLogger 统一记录一次，避免 ReleaseOptions
// （默认启用 metric）下每条请求错误被双重打日志；指标采集职责（计数/时延）不受影响。
func TestServerMetricsHandlerFuncDoesNotLogContextErrors(t *testing.T) {
	core, recorded := observer.New(zapcore.ErrorLevel)
	logger := zapr.NewLogger(zap.New(core))

	registry := prometheus.NewRegistry()
	metrics := NewServerMetrics(registry)

	router := gin.New()
	router.Use(metrics.HandlerFunc(&logger))
	router.GET("/test", func(c *gin.Context) {
		_ = c.Error(errors.New("boom"))
		c.String(http.StatusOK, "ok")
	})

	req, _ := http.NewRequest(http.MethodGet, "/test", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, 0, recorded.FilterMessage("Error occurred").Len(),
		"metric middleware must not log context.Errors (AccessLogger owns error logging)")

	// 指标采集职责不受影响：请求计数仍正常记录
	m := &dto.Metric{}
	require.NoError(t, metrics.requestCount.WithLabelValues("GET", "/test", "200").Write(m))
	assert.Equal(t, 1, int(m.Counter.GetValue()))
}
