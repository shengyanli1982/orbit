package middleware

import (
	"bytes"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-logr/logr"
	com "github.com/shengyanli1982/orbit/common"
	"github.com/shengyanli1982/orbit/internal/conver"
	"github.com/shengyanli1982/orbit/utils/httptool"
	"github.com/shengyanli1982/orbit/utils/middleware"
)

func formatDurationMs(ns int64) string {
	ms := float64(ns) / 1e6
	var buf [32]byte
	b := strconv.AppendFloat(buf[:0], math.Round(ms*100)/100, 'f', -1, 64)
	b = append(b, "ms"...)
	return string(b)
}

// 预计算的规范化 CORS 头键名（已是 textproto 规范形式），
// 避免每次请求触发 CanonicalMIMEHeaderKey 分配
const (
	corsHeaderAllowOrigin      = "Access-Control-Allow-Origin"
	corsHeaderAllowMethods     = "Access-Control-Allow-Methods"
	corsHeaderAllowHeaders     = "Access-Control-Allow-Headers"
	corsHeaderExposeHeaders    = "Access-Control-Expose-Headers"
	corsHeaderAllowCredentials = "Access-Control-Allow-Credentials"
	corsHeaderMaxAge           = "Access-Control-Max-Age"
	corsHeaderVary             = "Vary"
)

// 预计算的静态头值切片，所有请求共享。
// 并发读安全：CORS 中间件对这些键只做设置（从不追加）
var (
	corsAllowOriginAll = []string{"*"}
	corsVaryOrigin     = []string{"Origin"}
	corsBoolTrue       = []string{"true"}
	corsBoolFalse      = []string{"false"}
)

func headerFirstValue(h http.Header, key string) string {
	if v := h[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// 返回一个处理跨域请求的 Gin 中间件
func Cors() gin.HandlerFunc {
	legacyPolicy := com.CORSPolicy{
		Enabled:          true,
		AllowAllOrigins:  true,
		AllowedMethods:   []string{"POST", "GET", "OPTIONS", "PUT", "DELETE", "UPDATE"},
		AllowedHeaders:   []string{"*"},
		ExposeHeaders:    []string{"Content-Length", "Access-Control-Allow-Origin", "Access-Control-Allow-Headers", "Cache-Control", "Content-Language", "Content-Type"},
		AllowCredentials: true,
		MaxAgeSeconds:    172800,
	}
	return CorsWithPolicy(legacyPolicy)
}

// CorsWithPolicy 返回一个按策略处理跨域请求的 Gin 中间件
func CorsWithPolicy(policy com.CORSPolicy) gin.HandlerFunc {
	allowMethods := strings.Join(policy.AllowedMethods, ", ")
	allowHeaders := strings.Join(policy.AllowedHeaders, ", ")
	exposeHeaders := strings.Join(policy.ExposeHeaders, ", ")

	var allowMethodsVal, allowHeadersVal, exposeHeadersVal, maxAgeVal []string
	if allowMethods != "" {
		allowMethodsVal = []string{allowMethods}
	}
	if allowHeaders != "" {
		allowHeadersVal = []string{allowHeaders}
	}
	if exposeHeaders != "" {
		exposeHeadersVal = []string{exposeHeaders}
	}
	if policy.MaxAgeSeconds != 0 {
		maxAgeVal = []string{strconv.Itoa(policy.MaxAgeSeconds)}
	}

	credentialsVal := corsBoolFalse
	if policy.AllowCredentials {
		credentialsVal = corsBoolTrue
	}

	return func(context *gin.Context) {
		if !policy.Enabled {
			context.Next()
			return
		}

		origin := headerFirstValue(context.Request.Header, com.HttpHeaderOrigin)
		// 快路径：无 Origin 的请求不需要 CORS 头。CORS 预检必带 Origin，
		// 无 Origin 的 OPTIONS 属普通流量，一律放行（用户显式注册的 OPTIONS 路由可达），
		// 与 gin-contrib/cors 行为一致
		if origin == "" {
			context.Next()
			return
		}

		// 直接向 map 写入响应头，绕过 CanonicalMIMEHeaderKey 分配
		h := context.Writer.Header()

		// 快路径已保证此处 origin 非空，无需重复判断
		if policy.AllowAllOrigins {
			h[corsHeaderAllowOrigin] = corsAllowOriginAll
		} else if isOriginAllowed(origin, policy.AllowedOrigins) {
			h[corsHeaderAllowOrigin] = []string{origin}
			h[corsHeaderVary] = corsVaryOrigin
		} else {
			// 对不允许的 origin 保持行为显式：不返回任何 CORS 头。
			// 预检返回 403（对齐 gin-contrib/cors），避免服务端观测为"成功 204"
			// 而浏览器侧表现为 CORS 失败的口径错位
			if context.Request.Method == "OPTIONS" {
				context.AbortWithStatus(http.StatusForbidden)
				return
			}
			context.Next()
			return
		}

		if allowMethodsVal != nil {
			h[corsHeaderAllowMethods] = allowMethodsVal
		}
		if allowHeadersVal != nil {
			h[corsHeaderAllowHeaders] = allowHeadersVal
		}
		if exposeHeadersVal != nil {
			h[corsHeaderExposeHeaders] = exposeHeadersVal
		}
		h[corsHeaderAllowCredentials] = credentialsVal
		if maxAgeVal != nil {
			h[corsHeaderMaxAge] = maxAgeVal
		}

		// 处理 OPTIONS 预检请求
		if context.Request.Method == "OPTIONS" {
			context.AbortWithStatus(http.StatusNoContent)
			return
		}

		context.Next()
	}
}

// isOriginAllowed 检查给定的 origin 是否在允许的列表中
// 支持通配符 "*" 匹配所有来源
func isOriginAllowed(origin string, allowed []string) bool {
	return slices.ContainsFunc(allowed, func(item string) bool {
		return item == "*" || item == origin
	})
}

// fastClientIP 在转发头不参与解析时直接返回 RemoteAddr 的 host 部分，
// 跳过 ClientIP 内部的 ParseIP→String 往返（pprof 热点：216ns CPU/op + 1 alloc）。
// 命中条件（全部满足，任一不满足返回 false，由调用方走 context.ClientIP() 慢路径）：
//   - engine.TrustedPlatform 为空（平台头路径交给慢路径）
//   - engine.ForwardedByClientIP 为 true 时，遍历 engine.RemoteIPHeaders，
//     任一头值非空即视为未命中（头值为空时 gin 的 validateHeader 同样判无效，
//     本就忽略转发头；为 false 时 gin 直接取 RemoteAddr）
//   - net.SplitHostPort(RemoteAddr) 无错且 host 不含 ':'（纯 IPv4；IPv6 与
//     4-in-6 形态走慢路径，避免 IP.String 规范化分歧）
//
// 正确性依据：net/http 服务端保证 RemoteAddr 为合法 IP:port，纯 IPv4 host
// 经 ClientIP 的 ParseIP→String 为恒等变换。engine 经参数传入：gin v1.10.1
// 的 Context 未公开 engine 访问器（字段私有），且经指针传递可保证配置读取
// 与慢路径同源、同为请求时刻实时值
func fastClientIP(engine *gin.Engine, context *gin.Context) (string, bool) {
	if engine.TrustedPlatform != "" {
		return "", false
	}
	if engine.ForwardedByClientIP {
		for _, headerName := range engine.RemoteIPHeaders {
			// 与 gin requestHeader 一致用 Header.Get（大小写不敏感）
			if context.Request.Header.Get(headerName) != "" {
				return "", false
			}
		}
	}
	host, _, err := net.SplitHostPort(context.Request.RemoteAddr)
	if err != nil || strings.Contains(host, ":") {
		return "", false
	}
	return host, true
}

// 返回一个用于记录访问日志的 Gin 中间件。
// engine 为所属 gin 引擎（读取 TrustedPlatform/ForwardedByClientIP 等 IP
// 解析配置）；injectLogger 为 false 时不向请求上下文注入 RequestLoggerKey
// （GetLoggerFromContext 回退 DefaultLogrLogger），省去 gin 每请求为
// context.Set 重建 Keys map 的分配，注入语义默认保持不变
func AccessLogger(engine *gin.Engine, logger *logr.Logger, logEventFunc com.LogEventFunc, record bool, injectLogger bool) gin.HandlerFunc {
	return func(context *gin.Context) {
		if middleware.SkipResources(context) {
			context.Next()
			return
		}

		// 预先获取需要的值，避免重复获取
		// 注意: requestID 与 clientIP 在 defer 中读取（等价于 context.Next() 之后），
		// 用户中间件（如 requestid bridge、回写转发头注入客户端 IP 的场景）在
		// Next() 期间对请求的修改才能被感知；header 是 req.Header 的引用，
		// Next() 期间用户中间件对请求头的修改对 defer 可见
		req := context.Request
		header := req.Header
		method := req.Method
		path := httptool.GenerateRequestPath(context)
		requestContentType := httptool.StringFilterFlags(headerFirstValue(header, com.HttpHeaderContentType))
		forwardedFor := headerFirstValue(header, com.HttpHeaderForwardedFor)
		userAgent := headerFirstValue(header, "User-Agent")
		remoteAddr := req.RemoteAddr
		var clientIP string
		rawQuery := req.URL.RawQuery

		// 设置请求日志记录器（可通过 injectLogger 关闭）
		if injectLogger {
			context.Set(com.RequestLoggerKey, logger)
		}
		start := time.Now()

		// 只在需要时才记录请求体
		var requestBody []byte
		if record && httptool.CanRecordContextBody(header) {
			var err error
			requestBody, err = httptool.GenerateRequestBody(context)
			if err != nil {
				// 读取失败时保持请求体为空，不写假内容
				requestBody = nil
			}
		}

		// 日志逻辑放入 defer：handler panic 时 Next() 之后的直线代码被跳过，
		// panic 请求将在 access log 流中无记录（P2-4）。中间件链 Recovery→AccessLogger
		// 下 defer 按 LIFO 展开，本 defer 执行时 Recovery 尚未 recover/write 500，
		// 故捕获 panic 记录事件（Code 固定 500）后重抛，交还 Recovery 继续兜底，
		// 原始 panic 传播不中断
		defer func() {
			r := recover()

			requestID := headerFirstValue(header, com.HttpHeaderRequestID)

			// clientIP 延后至此计算（与 requestID 读取时机对齐，用户中间件
			// 回写转发头注入的 IP 才能被感知）；转发头不参与解析时快路径
			// 跳过 ParseIP→String 往返
			if ip, ok := fastClientIP(engine, context); ok {
				clientIP = ip
			} else {
				// IP 口径与 Recovery 对齐：ClientIP() 经 TrustedProxies 解析转发头，
				// ForwardedByClientIP=false 时退化为 RemoteAddr 的 IP 部分，行为安全
				clientIP = context.ClientIP()
			}

			// 错误处理优化
			if errs := context.Errors; len(errs) > 0 {
				for _, err := range errs {
					logger.Error(err, "Error occurred")
				}
			}

			// 从对象池获取事件对象
			event := com.LogEventPool.Get()
			defer com.LogEventPool.Put(event)

			// 一次性设置所有字段
			event.Message = "http server access log"
			event.ID = requestID
			event.IP = clientIP
			event.EndPoint = remoteAddr
			event.Path = path
			event.Method = method
			if r != nil {
				// panic 分支：响应尚未写出，读不到实际状态码，固定 500
				event.Code = http.StatusInternalServerError
			} else {
				event.Code = context.Writer.Status()
			}
			event.Status = http.StatusText(event.Code)
			event.Latency = formatDurationMs(time.Since(start).Nanoseconds())
			event.Agent = userAgent
			event.ForwardedFor = forwardedFor
			event.ReqContentType = requestContentType
			event.ReqQuery = rawQuery
			event.ReqBody = conver.BytesToString(requestBody)

			logEventFunc(logger, event)

			// 请求体 buffer 回池按 record 门控：框架路径仅在 record 开启时经
			// GenerateRequestBody 写入该键；record=false 时键上只可能是用户经
			// ParseRequestBody 写入的 buffer，由 GC 兜底不回池——归还在用缓冲
			// 存在跨请求别名风险
			if record {
				if buffer, exists := context.Get(com.RequestBodyBufferKey); exists {
					if buf, ok := buffer.(*bytes.Buffer); ok {
						com.RequestBodyBufferPool.Put(buf)
					}
				}
			}

			// 重抛原始 panic，交还上层 Recovery 兜底（写 500 响应与 recovery 日志）
			if r != nil {
				panic(r)
			}
		}()

		context.Next()
	}
}

// 返回一个用于处理 panic 恢复的 Gin 中间件。
// record 控制 panic 日志事件是否读取请求体：仅当 record 为 true 且内容类型通过
// httptool.CanRecordContextBody 过滤时才记录（与 AccessLogger 的门控一致），
// 避免默认配置下 panic 日志泄露敏感请求体
func Recovery(logger *logr.Logger, logEventFunc com.LogEventFunc, record bool) gin.HandlerFunc {
	return func(context *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				// 预先获取所有需要的值，避免重复获取
				req := context.Request
				clientIP := context.ClientIP()
				method := req.Method
				path := httptool.GenerateRequestPath(context)
				requestID := context.GetHeader(com.HttpHeaderRequestID)
				forwardedFor := req.Header.Get(com.HttpHeaderForwardedFor)
				userAgent := req.UserAgent()
				remoteAddr := req.RemoteAddr
				requestContentType := httptool.StringFilterFlags(
					req.Header.Get(com.HttpHeaderContentType),
				)
				rawQuery := req.URL.RawQuery

				var brokenPipe bool

				// 使用类型断言优化
				if ne, ok := err.(*net.OpError); ok {
					if se, ok := ne.Err.(*os.SyscallError); ok {
						errMsg := strings.ToLower(se.Error())
						if strings.Contains(errMsg, "broken pipe") ||
							strings.Contains(errMsg, "connection reset by peer") {
							brokenPipe = true
						}
					}
				}

				// 优化错误处理
				errObj, ok := err.(error)
				if !ok {
					errObj = fmt.Errorf("%v", err)
				}

				if brokenPipe {
					logger.Error(errObj, "broken connection")
					_ = context.Error(errObj)
					context.Abort()
					return
				}

				statusCode := http.StatusInternalServerError

				// 从对象池获取事件对象
				event := com.LogEventPool.Get()
				defer com.LogEventPool.Put(event)

				// 一次性设置所有字段
				event.Message = "http server recovery from panic"
				event.ID = requestID
				event.IP = clientIP
				event.EndPoint = remoteAddr
				event.Path = path
				event.Method = method
				event.Code = statusCode
				event.Status = http.StatusText(statusCode)
				event.Agent = userAgent
				event.ForwardedFor = forwardedFor
				event.ReqContentType = requestContentType
				event.ReqQuery = rawQuery

				// 只在记录开关开启且内容类型通过过滤时才读取请求体
				if record && httptool.CanRecordContextBody(req.Header) {
					if body, err := httptool.GenerateRequestBody(context); err == nil {
						event.ReqBody = conver.BytesToString(body)
					}
				}

				event.Error = errObj
				event.ErrorStack = conver.BytesToString(debug.Stack())

				logEventFunc(logger, event)

				// 使用 strings.Builder 替代 + 运算符进行字符串拼接
				var sb strings.Builder
				sb.WriteString("[500] http server internal error, method: ")
				sb.WriteString(method)
				sb.WriteString(", path: ")
				sb.WriteString(req.URL.Path)

				// 单次 String 即完成状态码与响应体写入（AbortWithStatus 后再 String 属双写），
				// Abort 保持中止后续处理链的语义不变
				context.String(statusCode, sb.String())
				context.Abort()
			}
		}()

		context.Next()
	}
}
