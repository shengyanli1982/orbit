package httptool

import (
	"bytes"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	com "github.com/shengyanli1982/orbit/common"
	"github.com/stretchr/testify/assert"
)

func TestGenerateResponseBody(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	t.Run("NonEmptyResponseBodyBuffer", func(t *testing.T) {
		// 创建一个带内容的响应体缓冲区
		respBodyBuffer := bytes.NewBuffer([]byte("Hello, World!"))

		// 在上下文中设置响应体缓冲区
		context.Set(com.ResponseBodyBufferKey, respBodyBuffer)

		// 调用 GenerateResponseBody 函数
		body, err := GenerateResponseBody(context)

		// 检查错误是否为 nil
		assert.Nil(t, err)

		// 检查响应体是否符合预期
		expectedBody := []byte("Hello, World!")
		assert.Equal(t, expectedBody, body)
	})
}

func TestGenerateResponseBodyEmpty(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	t.Run("EmptyResponseBodyBuffer", func(t *testing.T) {
		// 在上下文中设置一个空的响应体缓冲区
		context.Set(com.ResponseBodyBufferKey, bytes.NewBuffer([]byte{}))

		// 调用 GenerateResponseBody 函数
		body, err := GenerateResponseBody(context)

		// 检查错误是否符合预期
		assert.Equal(t, ErrorResponseBodyBufferEmpty, err)

		// 检查响应体是否为 nil
		assert.Nil(t, body)
	})
}

func TestGenerateResponseBodyBufferNotFound(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	t.Run("ResponseBodyBufferNotFound", func(t *testing.T) {
		// 不在上下文中设置响应体缓冲区，直接调用 GenerateResponseBody 函数
		body, err := GenerateResponseBody(context)

		// 检查错误是否符合预期
		assert.Equal(t, ErrorResponseBodyBufferNotFound, err)

		// 检查响应体是否为 nil
		assert.Nil(t, body)
	})
}

func TestGenerateResponseBodyWrongBufferType(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	t.Run("ResponseBodyBufferWrongType", func(t *testing.T) {
		// 在上下文中设置一个类型错误的值作为响应体缓冲区
		context.Set(com.ResponseBodyBufferKey, "not a buffer")

		// 调用 GenerateResponseBody 函数
		body, err := GenerateResponseBody(context)

		// 检查错误是否符合预期
		assert.Equal(t, ErrorResponseBodyBufferNotFound, err)

		// 检查响应体是否为 nil
		assert.Nil(t, body)
	})
}

// TestGenerateResponseBodyNilBufferValue 验证 P2-5：BodyBuffer 回收缓冲后将 key 置为
// nil，Get 命中但值为 nil 时不得 panic，返回 ErrorResponseBodyBufferNotFound。
func TestGenerateResponseBodyNilBufferValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	t.Run("ResponseBodyBufferNilValue", func(t *testing.T) {
		// 模拟 BodyBuffer 回收后的 context 状态：key 存在但值为 nil
		context.Set(com.ResponseBodyBufferKey, nil)

		body, err := GenerateResponseBody(context)

		assert.Equal(t, ErrorResponseBodyBufferNotFound, err)
		assert.Nil(t, body)
	})
}
