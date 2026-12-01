package main

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shengyanli1982/orbit"
)

// customMiddleware 函数定义了一个自定义的中间件
func customMiddleware() gin.HandlerFunc {
	// 返回一个 Gin 的 HandlerFunc
	return func(c *gin.Context) {
		// 打印一条消息
		fmt.Println(">>>>>>!!! demo")

		// 调用下一个中间件或处理函数
		c.Next()
	}
}

// 定义 service 结构体
type service struct{}

// RegisterGroup 方法将路由组注册到 service
func (s *service) RegisterGroup(g *gin.RouterGroup) {
	// 在 "/demo" 路径上注册一个 GET 方法的处理函数
	g.GET("/demo", func(c *gin.Context) {})
}

func main() {
	// 创建一个新的 Orbit 配置
	config := orbit.NewConfig()

	// 创建一个新的 Orbit 功能选项，并启用 metric
	opts := orbit.NewOptions().EnableMetric()

	// 创建一个新的 Orbit 引擎
	engine := orbit.NewEngine(config, opts)

	// 注册一个自定义的中间件
	engine.RegisterMiddleware(customMiddleware())

	// 注册一个自定义的路由组
	engine.RegisterService(&service{})

	// 启动引擎
	engine.Run()

	// 等待 30 秒
	time.Sleep(30 * time.Second)

	// 停止引擎
	engine.Stop()
}
