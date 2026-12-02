package httptool

import (
	"bytes"
	"errors"

	"github.com/gin-gonic/gin"
	com "github.com/shengyanli1982/orbit/common"
)

// 表示响应体缓冲区为空的错误
var ErrorResponseBodyBufferEmpty = errors.New("response body buffer is empty")

// 表示未找到请求体缓冲区的错误
var ErrorRequestBodyBufferNotFound = errors.New("request body buffer not found")

// 表示未找到响应体缓冲区的错误
var ErrorResponseBodyBufferNotFound = errors.New("response body buffer not found")

// GenerateResponseBody 从 gin.Context 中生成响应体。
// 响应缓冲随 handler 返回回收，仅限 handler 执行期间读取；
// handler 返回后（缓冲已回池）调用将返回 ErrorResponseBodyBufferNotFound。
func GenerateResponseBody(context *gin.Context) ([]byte, error) {
	// 从上下文中获取响应体缓冲区
	if buffer, ok := context.Get(com.ResponseBodyBufferKey); ok {
		respBodyBuffer, ok := buffer.(*bytes.Buffer)
		if !ok {
			return nil, ErrorResponseBodyBufferNotFound
		}

		// 检查缓冲区是否为空
		if respBodyBuffer.Len() <= 0 {
			return nil, ErrorResponseBodyBufferEmpty
		}

		// 返回缓冲区中的字节数据
		return respBodyBuffer.Bytes(), nil
	} else {
		// 如果未找到缓冲区，返回错误
		return nil, ErrorResponseBodyBufferNotFound
	}
}
