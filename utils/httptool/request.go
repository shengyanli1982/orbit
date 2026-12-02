package httptool

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	com "github.com/shengyanli1982/orbit/common"
)

// 定义错误变量
var (
	ErrorContextIsNil       = errors.New("context is nil")
	ErrorValueIsNil         = errors.New("value is nil")
	ErrorContentTypeIsEmpty = errors.New("content type is empty")
	ErrorBindRequestBody    = errors.New("failed to bind request body")
	ErrorGenerateBody       = errors.New("failed to generate request body")
)

// contentTypes 包含支持的内容类型列表
var contentTypes = []string{
	com.HttpHeaderJSONContentTypeValue,
	com.HttpHeaderJavascriptContentTypeValue,
	com.HttpHeaderTextContentTypeValue,
	com.HttpHeaderXMLContentTypeValue,
	com.HttpHeaderPXMLContentTypeValue,
	com.HttpHeaderYAMLContentTypeValue,
	com.HttpHeaderTOMLContentTypeValue,
}

// 计算HTTP请求的总大小（以字节为单位）
func CalcRequestSize(request *http.Request) int64 {
	if request == nil {
		return 0
	}

	size := int64(len(request.Method) + len(request.Proto) + len(request.Host))

	// 计算 URL 大小
	if url := request.URL; url != nil {
		size += int64(len(url.Scheme) + len(url.Host) + len(url.Path) +
			len(url.RawQuery) + len(url.Fragment))
	}

	// 优化 header 大小计算
	if headers := request.Header; len(headers) > 0 {
		headerSize := 0
		for name, values := range headers {
			headerSize += len(name)
			for _, value := range values {
				headerSize += len(value) + 2 // 2 为 ": " 分隔符的长度
			}
		}
		size += int64(headerSize)
	}

	if cl := request.ContentLength; cl > 0 {
		size += cl
	}

	return size
}

// 从内容类型字符串中过滤掉标志
func StringFilterFlags(content string) string {
	if i := strings.IndexAny(content, "; "); i >= 0 {
		return content[:i]
	}
	return content
}

// 检查是否可以记录请求体
func CanRecordContextBody(header http.Header) bool {
	contentType := StringFilterFlags(header.Get(com.HttpHeaderContentType))
	if contentType == "" || !strings.Contains(contentType, "/") {
		return false
	}

	// 等值匹配：StringFilterFlags 已剥离 charset 参数，等值比较不损失
	// "application/json; charset=utf-8" 合法场景，同时避免 "application/jsonx"
	// 之类的前缀伪命中
	return slices.ContainsFunc(contentTypes, func(ct string) bool {
		return contentType == ct
	})
}

// 生成请求路径
func GenerateRequestPath(context *gin.Context) string {
	if len(context.Request.URL.RawQuery) > 0 {
		return context.Request.URL.Path + "?" + context.Request.URL.RawQuery
	}
	return context.Request.URL.Path
}

// 生成请求体
func GenerateRequestBody(context *gin.Context) ([]byte, error) {
	if context.Request.Body == nil {
		// 返回字面量拷贝而非字符串常量的只读别名，保证调用方可安全写入
		return []byte("request body is nil"), nil
	}

	// 尝试从上下文获取已存在的缓冲区
	var reqBodyBuffer *bytes.Buffer
	if buffer, exists := context.Get(com.RequestBodyBufferKey); exists {
		if buf, ok := buffer.(*bytes.Buffer); ok {
			if buf.Len() > 0 {
				return buf.Bytes(), nil
			}
			reqBodyBuffer = buf
			reqBodyBuffer.Reset()
		}
	}

	// 如果没有现有缓冲区，从池中获取一个
	if reqBodyBuffer == nil {
		reqBodyBuffer = com.RequestBodyBufferPool.Get()
		reqBodyBuffer.Reset()
		defer func() {
			context.Set(com.RequestBodyBufferKey, reqBodyBuffer)
		}()
	}

	// 读取请求体
	_, err := io.Copy(reqBodyBuffer, context.Request.Body)
	if err != nil {
		// 读取失败时重置缓冲区，避免残缺数据被后续调用当作完整请求体
		reqBodyBuffer.Reset()
		// 请求体重置为空 reader，避免后续 handler 读到部分消耗的残缺 body
		context.Request.Body = io.NopCloser(bytes.NewReader(nil))
		// 错误不得伪装成请求体内容
		return nil, err
	}

	// 重置请求体以供后续读取
	bodyData := reqBodyBuffer.Bytes()
	context.Request.Body = io.NopCloser(bytes.NewReader(bodyData))

	return bodyData, nil
}

// 解析请求体
func ParseRequestBody(context *gin.Context, value any, emptyRequestBodyContent bool) error {
	// 快速参数验证
	if value == nil {
		return ErrorValueIsNil
	}

	if context == nil {
		return ErrorContextIsNil
	}

	// 获取并验证内容类型
	contentType := context.Request.Header.Get(com.HttpHeaderContentType)
	if contentType == "" {
		return ErrorContentTypeIsEmpty
	}

	// 尝试直接绑定请求体到目标结构
	if err := context.ShouldBind(value); err == nil {
		return nil
	}

	// 仅在需要处理空请求体时执行以下逻辑
	if !emptyRequestBodyContent {
		return ErrorBindRequestBody
	}

	// 检查请求体是否为空
	if context.Request.ContentLength == 0 {
		return nil
	}

	// 生成请求体（仅在必要时）
	body, err := GenerateRequestBody(context)
	if err != nil {
		// 包装原始错误，保留 ErrorGenerateBody 哨兵语义供 errors.Is 判定
		return fmt.Errorf("%w: %w", ErrorGenerateBody, err)
	}

	// 如果请求体为空，返回成功
	if len(body) == 0 {
		return nil
	}

	return ErrorBindRequestBody
}
