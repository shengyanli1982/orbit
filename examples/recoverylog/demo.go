package main

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/logr"
	"github.com/shengyanli1982/orbit"
	"github.com/shengyanli1982/orbit/utils/log"
)

// 定义 service 结构体
type service struct{}

// RegisterGroup 方法将路由组注册到 service
func (s *service) RegisterGroup(g *gin.RouterGroup) {
	// 在 "/demo" 路径上注册一个 GET 方法的处理函数，该函数会触发 panic
	g.GET("/demo", func(c *gin.Context) {
		panic("demo")
	})
}

// customRecoveryLogger 函数定义了一个自定义的恢复日志记录器
func customRecoveryLogger(logger *logr.Logger, event *log.LogEvent) {
	// 记录恢复日志，包括路径、方法、错误和错误堆栈
	logger.Info("recovery log", "path", event.Path, "method", event.Method, "error", event.Error, "errorStack", event.ErrorStack)
}

func main() {
	// 创建一个新的 Orbit 配置，并设置恢复日志事件函数
	config := orbit.NewConfig().WithRecoveryLogEventFunc(customRecoveryLogger)

	// 创建一个新的 Orbit 功能选项
	opts := orbit.NewOptions()

	// 创建一个新的 Orbit 引擎
	engine := orbit.NewEngine(config, opts)

	// 注册一个自定义的路由组
	engine.RegisterService(&service{})

	// 启动引擎
	engine.Run()

	// 等待 30 秒
	time.Sleep(30 * time.Second)

	// 停止引擎
	engine.Stop()
}
