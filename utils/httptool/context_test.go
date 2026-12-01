package httptool

import (
	"testing"

	"github.com/gin-gonic/gin"
	com "github.com/shengyanli1982/orbit/common"
	"github.com/stretchr/testify/assert"
)

func TestGetLoggerFromContext(t *testing.T) {
	defaultLogger := &com.DefaultLogrLogger

	// 测试 context 为 nil 的情况
	result := GetLoggerFromContext(nil)
	assert.Equal(t, defaultLogger, result)

	// 测试上下文中不存在 RequestLoggerKey 的情况
	context := &gin.Context{}
	result = GetLoggerFromContext(context)
	assert.Equal(t, defaultLogger, result)

	// 测试 RequestLoggerKey 存在且值为 *logr.Logger 的情况
	context = &gin.Context{}
	logrLogger := com.DefaultLogrLogger
	context.Set(com.RequestLoggerKey, &logrLogger)
	result = GetLoggerFromContext(context)
	assert.NotNil(t, result)

	// 测试 RequestLoggerKey 存在但类型不受支持的情况
	context = &gin.Context{}
	context.Set(com.RequestLoggerKey, "unsupported")
	result = GetLoggerFromContext(context)
	assert.Equal(t, defaultLogger, result)
}
