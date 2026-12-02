package orbit

import (
	"slices"
	"strings"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	com "github.com/shengyanli1982/orbit/common"
	"github.com/shengyanli1982/orbit/utils/log"
)

// 默认配置值
var (
	defaultHttpListenAddress = com.DefaultHttpListenAddress     // 默认HTTP监听地址
	defaultHttpListenPort    = com.DefaultHttpListenPort        // 默认HTTP监听端口
	defaultIdleTimeout       = com.DefaultHttpIdleTimeoutMillis // 默认空闲超时时间（毫秒）
	defaultMaxHeaderBytes    = com.DefaultMaxHeaderBytes        // 默认最大头部字节数
	// 默认与 Gin 保持一致：信任所有代理，按需通过 WithTrustedProxies 显式收紧
	defaultTrustedProxies = []string{"0.0.0.0/0", "::/0"}
	// 默认按标准代理头顺序解析真实客户端IP
	defaultRemoteIPHeaders = []string{"X-Forwarded-For", "X-Real-IP"}
	// 默认 CORS 策略：启用并放开所有来源
	defaultCORSPolicy = com.CORSPolicy{
		Enabled:          true,
		AllowAllOrigins:  true,
		AllowedOrigins:   []string{},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Request-Id"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: false,
		MaxAgeSeconds:    600,
	}
)

// Config 结构体定义了服务器的配置选项
type Config struct {
	Address               string               `json:"address,omitempty" yaml:"address,omitempty"`                             // HTTP服务器监听地址
	Port                  uint16               `json:"port,omitempty" yaml:"port,omitempty"`                                   // HTTP服务器监听端口
	ReleaseMode           bool                 `json:"releaseMode,omitempty" yaml:"releaseMode,omitempty"`                     // 是否为发布模式
	HttpReadTimeout       uint32               `json:"httpReadTimeout,omitempty" yaml:"httpReadTimeout,omitempty"`             // HTTP读取超时时间
	HttpWriteTimeout      uint32               `json:"httpWriteTimeout,omitempty" yaml:"httpWriteTimeout,omitempty"`           // HTTP写入超时时间
	HttpReadHeaderTimeout uint32               `json:"httpReadHeaderTimeout,omitempty" yaml:"httpReadHeaderTimeout,omitempty"` // HTTP读取头部超时时间
	HttpIdleTimeout       uint32               `json:"httpIdleTimeout,omitempty" yaml:"httpIdleTimeout,omitempty"`             // HTTP空闲超时时间
	MaxHeaderBytes        uint32               `json:"maxHeaderBytes,omitempty" yaml:"maxHeaderBytes,omitempty"`               // HTTP最大头部字节数
	ShutdownTimeout       uint32               `json:"shutdownTimeout,omitempty" yaml:"shutdownTimeout,omitempty"`             // 优雅关闭超时时间（毫秒）
	TrustedProxies        []string             `json:"trustedProxies,omitempty" yaml:"trustedProxies,omitempty"`               // 可信代理CIDR列表
	RemoteIPHeaders       []string             `json:"remoteIPHeaders,omitempty" yaml:"remoteIPHeaders,omitempty"`             // 真实客户端IP解析头
	CORSPolicy            *com.CORSPolicy      `json:"corsPolicy,omitempty" yaml:"corsPolicy,omitempty"`                       // CORS 策略（nil 表示使用默认策略）
	logger                *logr.Logger         `json:"-" yaml:"-"`                                                             // 日志记录器
	accessLogEventFunc    com.LogEventFunc     `json:"-" yaml:"-"`                                                             // 访问日志事件处理函数
	recoveryLogEventFunc  com.LogEventFunc     `json:"-" yaml:"-"`                                                             // 恢复日志事件处理函数
	prometheusRegistry    *prometheus.Registry `json:"-" yaml:"-"`                                                             // Prometheus注册表
}

// 创建并返回一个新的默认配置实例
func NewConfig() *Config {
	return &Config{
		Address:               defaultHttpListenAddress,
		Port:                  defaultHttpListenPort,
		ReleaseMode:           false,
		HttpReadTimeout:       defaultIdleTimeout,
		HttpWriteTimeout:      defaultIdleTimeout,
		HttpReadHeaderTimeout: defaultIdleTimeout,
		HttpIdleTimeout:       defaultIdleTimeout,
		MaxHeaderBytes:        uint32(defaultMaxHeaderBytes),
		ShutdownTimeout:       uint32(com.DefaultShutdownTimeoutSeconds * 1000),
		TrustedProxies:        slices.Clone(defaultTrustedProxies),
		RemoteIPHeaders:       slices.Clone(defaultRemoteIPHeaders),
		CORSPolicy:            cloneCORSPolicyPtr(&defaultCORSPolicy),
		logger:                &com.DefaultLogrLogger,
		accessLogEventFunc:    log.DefaultAccessEventFunc,
		recoveryLogEventFunc:  log.DefaultRecoveryEventFunc,
		prometheusRegistry:    defaultPrometheusRegistry(),
	}
}

// defaultPrometheusRegistry 返回全局默认注册表。
// DefaultRegisterer 被宿主替换为非 *prometheus.Registry 的自定义 Registerer
// 实现时，回退为独立新建 Registry，确保 NewConfig 不因硬类型断言 panic；
// 回退实例与全局注册状态隔离，指标默认行为不受影响。
func defaultPrometheusRegistry() *prometheus.Registry {
	if registry, ok := prometheus.DefaultRegisterer.(*prometheus.Registry); ok {
		return registry
	}
	return prometheus.NewRegistry()
}

// 设置日志记录器
func (c *Config) WithLogger(logger *logr.Logger) *Config {
	c.logger = logger
	return c
}

// 设置HTTP监听地址
func (c *Config) WithAddress(address string) *Config {
	c.Address = address
	return c
}

// 设置HTTP监听端口
func (c *Config) WithPort(port uint16) *Config {
	c.Port = port
	return c
}

// 启用发布模式
func (c *Config) WithRelease() *Config {
	c.ReleaseMode = true
	return c
}

// 设置HTTP读取超时时间
func (c *Config) WithHttpReadTimeout(timeout uint32) *Config {
	c.HttpReadTimeout = timeout
	return c
}

// 设置HTTP写入超时时间
func (c *Config) WithHttpWriteTimeout(timeout uint32) *Config {
	c.HttpWriteTimeout = timeout
	return c
}

// 设置HTTP读取头部超时时间
func (c *Config) WithHttpReadHeaderTimeout(timeout uint32) *Config {
	c.HttpReadHeaderTimeout = timeout
	return c
}

// 设置HTTP空闲超时时间
func (c *Config) WithHttpIdleTimeout(timeout uint32) *Config {
	c.HttpIdleTimeout = timeout
	return c
}

// 设置HTTP最大头部字节数
func (c *Config) WithMaxHeaderBytes(bytes uint32) *Config {
	c.MaxHeaderBytes = bytes
	return c
}

// 设置优雅关闭超时时间（毫秒）
func (c *Config) WithShutdownTimeout(timeout uint32) *Config {
	c.ShutdownTimeout = timeout
	return c
}

// 设置信任的代理CIDR列表
func (c *Config) WithTrustedProxies(proxies []string) *Config {
	c.TrustedProxies = slices.Clone(proxies)
	return c
}

// 设置用于解析真实客户端IP的HTTP头部列表
func (c *Config) WithRemoteIPHeaders(headers []string) *Config {
	c.RemoteIPHeaders = slices.Clone(headers)
	return c
}

// 设置 CORS 策略
func (c *Config) WithCORSPolicy(policy com.CORSPolicy) *Config {
	c.CORSPolicy = cloneCORSPolicyPtr(&policy)
	return c
}

// 设置访问日志事件处理函数
//
// 同步契约：fn 必须同步消费 event，不得滞留 event 或 event.ReqBody 的引用——
// event 来自对象池，fn 返回后会立即被 Reset 并回池；ReqBody 是池化请求体缓冲区的
// 零拷贝别名，缓冲区同样在 fn 返回后立即回池。滞留引用会导致跨请求数据竞争与内容串改。
func (c *Config) WithAccessLogEventFunc(fn com.LogEventFunc) *Config {
	c.accessLogEventFunc = fn
	return c
}

// 设置恢复日志事件处理函数
//
// 同步契约：fn 必须同步消费 event，不得滞留 event 或 event.ReqBody 的引用——
// event 来自对象池，fn 返回后会立即被 Reset 并回池；ReqBody 是池化请求体缓冲区的
// 零拷贝别名，缓冲区同样在 fn 返回后立即回池。滞留引用会导致跨请求数据竞争与内容串改。
func (c *Config) WithRecoveryLogEventFunc(fn com.LogEventFunc) *Config {
	c.recoveryLogEventFunc = fn
	return c
}

// 设置Prometheus注册表
func (c *Config) WithPrometheusRegistry(registry *prometheus.Registry) *Config {
	c.prometheusRegistry = registry
	return c
}

// 返回默认配置实例
func DefaultConfig() *Config {
	return NewConfig()
}

// 验证配置的有效性，并设置默认值
func isConfigValid(conf *Config) *Config {
	// 如果配置为空，返回默认配置
	if conf == nil {
		return DefaultConfig()
	}

	// 使用默认配置作为基准进行比较和设置
	defaultConf := DefaultConfig()

	// 验证并设置基本网络配置
	if strings.TrimSpace(conf.Address) == "" {
		conf.Address = defaultConf.Address
	}
	if conf.Port == 0 {
		conf.Port = defaultConf.Port
	}

	// 验证并设置超时配置
	if conf.HttpReadTimeout == 0 {
		conf.HttpReadTimeout = defaultConf.HttpReadTimeout
	}
	if conf.HttpWriteTimeout == 0 {
		conf.HttpWriteTimeout = defaultConf.HttpWriteTimeout
	}
	if conf.HttpReadHeaderTimeout == 0 {
		conf.HttpReadHeaderTimeout = defaultConf.HttpReadHeaderTimeout
	}
	if conf.HttpIdleTimeout == 0 {
		conf.HttpIdleTimeout = defaultConf.HttpIdleTimeout
	}
	if conf.MaxHeaderBytes == 0 {
		conf.MaxHeaderBytes = defaultConf.MaxHeaderBytes
	}
	if conf.ShutdownTimeout == 0 {
		conf.ShutdownTimeout = defaultConf.ShutdownTimeout
	}
	if conf.TrustedProxies == nil {
		conf.TrustedProxies = slices.Clone(defaultConf.TrustedProxies)
	} else {
		conf.TrustedProxies = slices.Clone(conf.TrustedProxies)
	}
	if conf.RemoteIPHeaders == nil {
		conf.RemoteIPHeaders = slices.Clone(defaultConf.RemoteIPHeaders)
	} else {
		conf.RemoteIPHeaders = slices.Clone(conf.RemoteIPHeaders)
	}
	conf.CORSPolicy = normalizeCORSPolicy(conf.CORSPolicy, defaultConf.CORSPolicy)

	// 验证并设置日志和事件处理配置
	if conf.logger == nil {
		conf.logger = defaultConf.logger
	}
	if conf.accessLogEventFunc == nil {
		conf.accessLogEventFunc = defaultConf.accessLogEventFunc
	}
	if conf.recoveryLogEventFunc == nil {
		conf.recoveryLogEventFunc = defaultConf.recoveryLogEventFunc
	}

	// 验证并设置监控配置
	if conf.prometheusRegistry == nil {
		conf.prometheusRegistry = defaultConf.prometheusRegistry
	}

	return conf
}

// cloneCORSPolicy 复制 CORS 策略结构体
// 返回一个独立的副本，避免共享引用
func cloneCORSPolicy(policy com.CORSPolicy) com.CORSPolicy {
	policy.AllowedOrigins = slices.Clone(policy.AllowedOrigins)
	policy.AllowedMethods = slices.Clone(policy.AllowedMethods)
	policy.AllowedHeaders = slices.Clone(policy.AllowedHeaders)
	policy.ExposeHeaders = slices.Clone(policy.ExposeHeaders)
	return policy
}

// cloneCORSPolicyPtr 复制 CORS 策略指针
// 返回一个新的指针，指向复制后的 CORS 策略
func cloneCORSPolicyPtr(policy *com.CORSPolicy) *com.CORSPolicy {
	if policy == nil {
		return nil
	}
	cp := cloneCORSPolicy(*policy)
	return &cp
}

// normalizeCORSPolicy 规范化 CORS 策略
// 合并当前策略和备用策略，使用备用策略填充空缺字段
func normalizeCORSPolicy(current, fallback *com.CORSPolicy) *com.CORSPolicy {
	if fallback == nil {
		return cloneCORSPolicyPtr(current)
	}
	if current == nil {
		return cloneCORSPolicyPtr(fallback)
	}

	merged := cloneCORSPolicy(*current)
	def := cloneCORSPolicy(*fallback)

	if len(merged.AllowedMethods) == 0 {
		merged.AllowedMethods = def.AllowedMethods
	}
	if len(merged.AllowedHeaders) == 0 {
		merged.AllowedHeaders = def.AllowedHeaders
	}
	if len(merged.ExposeHeaders) == 0 {
		merged.ExposeHeaders = def.ExposeHeaders
	}
	if merged.MaxAgeSeconds <= 0 {
		merged.MaxAgeSeconds = def.MaxAgeSeconds
	}

	return &merged
}
