package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shengyanli1982/orbit"
	"github.com/shengyanli1982/orbit/utils/httptool"
)

// 定义 service 结构体
type service struct{}

// RegisterGroup 方法将路由组注册到 service
func (s *service) RegisterGroup(g *gin.RouterGroup) {
	// 在 "/demo" 路径上注册一个 POST 方法的处理函数
	g.POST("/demo", func(c *gin.Context) {
		// 重复读取请求体内容 20 次
		for i := range 20 {
			// 生成请求体
			if body, err := httptool.GenerateRequestBody(c); err != nil {
				// 如果生成请求体出错，返回 HTTP 状态码 500 和错误信息
				c.String(http.StatusInternalServerError, err.Error())
			} else {
				// 如果生成请求体成功，返回 HTTP 状态码 200 和请求体内容
				c.String(http.StatusOK, fmt.Sprintf(">> %d, %s\n", i, string(body)))
			}
		}
	})
}

func main() {
	// 创建一个新的 Orbit 配置
	config := orbit.NewConfig()

	// 创建一个新的 Orbit 功能选项
	opts := orbit.NewOptions()

	// 创建一个新的 Orbit 引擎
	engine := orbit.NewEngine(config, opts)

	// 注册一个自定义的路由组
	engine.RegisterService(&service{})

	// 启动引擎
	engine.Run()

	// 模拟一个请求
	resp, err := http.Post("http://localhost:8080/demo", "text/plain", io.Reader(bytes.NewBuffer([]byte("demo"))))
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	// 打印响应体
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	fmt.Println(buf.String())

	// 等待 30 秒
	time.Sleep(30 * time.Second)

	// 停止引擎
	engine.Stop()
}
