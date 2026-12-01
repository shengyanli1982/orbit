package main

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shengyanli1982/orbit"
	"github.com/shengyanli1982/orbit/utils/httptool"
)

// customMiddleware 函数定义了一个自定义的中间件
func customMiddleware() gin.HandlerFunc {
	// 返回一个 Gin 的 HandlerFunc
	return func(c *gin.Context) {
		// 调用下一个中间件或处理函数
		c.Next()

		// 从上下文中获取响应体缓冲区
		for i := range 20 {
			// 生成响应体
			body, _ := httptool.GenerateResponseBody(c)
			// 打印响应体
			fmt.Printf("# %d, %s\n", i, string(body))
		}
	}
}

// 定义 service 结构体
type service struct{}

// RegisterGroup 方法将路由组注册到 service
func (s *service) RegisterGroup(g *gin.RouterGroup) {
	// 在 "/demo" 路径上注册一个 GET 方法的处理函数
	g.GET("/demo", func(c *gin.Context) {
		// 返回 HTTP 状态码 200 和 "demo" 字符串
		c.String(http.StatusOK, "demo")
	})
}

func main() {
	// 创建一个新的 Orbit 配置
	config := orbit.NewConfig()

	// 创建一个新的 Orbit 功能选项，并启用 metric 和响应体记录
	opts := orbit.NewOptions().EnableMetric().EnableRecordResponseBody()

	// 创建一个新的 Orbit 引擎
	engine := orbit.NewEngine(config, opts)

	// 注册一个自定义的中间件
	engine.RegisterMiddleware(customMiddleware())

	// 注册一个自定义的路由组
	engine.RegisterService(&service{})

	// 启动引擎
	engine.Run()

	// 模拟一个请求
	resp, err := http.Get("http://localhost:8080/demo")
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	// 等待 30 秒
	time.Sleep(30 * time.Second)

	// 停止引擎
	engine.Stop()
}
