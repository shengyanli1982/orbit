package log

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetLogrLogger(t *testing.T) {
	// 创建一个新的缓冲区
	buff := bytes.NewBuffer(make([]byte, 0, 1024))

	// 创建一个新的日志记录器
	logger := NewKlogLogger(buff, false)
	logrLogger := logger.GetLogrLogger()

	// 断言日志记录器不为 nil
	assert.NotNil(t, logrLogger, "logrLogger should not be nil")

	// 记录一条消息
	logrLogger.Info("test message")
	assert.Contains(t, buff.String(), "test message", "buffer should contain the message")
}

func TestGetLogrStdLogger(t *testing.T) {
	// 创建一个新的缓冲区
	buff := bytes.NewBuffer(make([]byte, 0, 1024))

	// 创建一个新的日志记录器
	logger := NewKlogLogger(buff, false)
	stdLogger := logger.GetStandardLogger()

	// 断言日志记录器不为 nil
	assert.NotNil(t, stdLogger, "stdLogger should not be nil")

	// 记录一条消息
	stdLogger.Print("test message")
	assert.Contains(t, buff.String(), "test message", "buffer should contain the message")
}
