package middleware

import (
	"github.com/gin-gonic/gin"
	com "github.com/shengyanli1982/orbit/common"
	ihttptool "github.com/shengyanli1982/orbit/internal/httptool"
)

// BodyBuffer 返回一个 Gin 中间件函数，用于处理请求和响应的缓冲。
// 响应缓冲随 handler 返回回收，仅限 handler 执行期间读取（P2-5 契约）。
func BodyBuffer() gin.HandlerFunc {
	return func(context *gin.Context) {
		bufferedWriter := ihttptool.NewResponseBodyWriter(context.Writer, nil)
		originalWriter := context.Writer
		context.Writer = bufferedWriter
		context.Set(com.ResponseBodyBufferKey, bufferedWriter.GetBuffer())
		defer func() {
			context.Writer = originalWriter
			// Reset 会将 buffer 回池；先清除 context 中的引用，避免池将 buffer
			// 再分配给并发请求后，用户在 handler 返回后读到其他请求的响应体
			context.Set(com.ResponseBodyBufferKey, nil)
			bufferedWriter.Reset()
		}()

		context.Next()
	}
}
