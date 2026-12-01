package wrapper

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestWrapHandlerFuncToGin(t *testing.T) {
	// 创建一个用于测试的 Gin 路由器
	router := gin.Default()

	// 创建一个用于测试的 HTTP 请求
	req, _ := http.NewRequest("GET", "/test", nil)

	// 创建一个用于测试的 HTTP 响应记录器
	recorder := httptest.NewRecorder()

	// 创建一个用于测试的处理函数
	handlerFunc := func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	}

	// 将处理函数包装为 Gin 处理函数
	ginHandlerFunc := WrapHandlerFuncToGin(handlerFunc)

	// 将 Gin 处理函数注册到路由器
	router.GET("/test", ginHandlerFunc)

	// 执行测试请求
	router.ServeHTTP(recorder, req)

	// 断言响应状态码
	assert.Equal(t, http.StatusOK, recorder.Code)

	// 断言响应体
	assert.Equal(t, "OK", recorder.Body.String())
}

func TestWrapHandlerToGin(t *testing.T) {
	// 创建一个用于测试的 Gin 路由器
	router := gin.Default()

	// 创建一个用于测试的 HTTP 请求
	req, _ := http.NewRequest("GET", "/test", nil)

	// 创建一个用于测试的 HTTP 响应记录器
	recorder := httptest.NewRecorder()

	// 创建一个用于测试的处理器
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	// 将处理器包装为 Gin 处理函数
	ginHandlerFunc := WrapHandlerToGin(handler)

	// 将 Gin 处理函数注册到路由器
	router.GET("/test", ginHandlerFunc)

	// 执行测试请求
	router.ServeHTTP(recorder, req)

	// 断言响应状态码
	assert.Equal(t, http.StatusOK, recorder.Code)

	// 断言响应体
	assert.Equal(t, "OK", recorder.Body.String())
}
