package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/shengyanli1982/gs"
	"github.com/shengyanli1982/orbit"
)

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
	// 创建一个新的 TerminateSignal 实例
	sig := gs.NewTerminateSignal()

	// 创建一个新的 Orbit 功能选项
	opts := orbit.NewOptions()

	// 创建一个新的 Orbit 引擎
	engine := orbit.NewEngine(nil, opts)

	// 注册一个自定义的路由组
	engine.RegisterService(&service{})

	// 启动引擎
	engine.Run()

	// 注册需要在终止信号发生时执行的处理函数
	sig.RegisterCancelHandles(engine.Stop)

	// 等待所有的异步关闭信号
	gs.WaitForAsync(sig)
}
