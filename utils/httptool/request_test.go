package httptool

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/assert"
)

// errReader 先返回部分数据再返回错误，用于模拟 io.Copy 读取请求体失败的场景
type errReader struct {
	data []byte
	err  error
}

func (r *errReader) Read(p []byte) (int, error) {
	if len(r.data) > 0 {
		n := copy(p, r.data)
		r.data = r.data[n:]
		return n, nil
	}
	return 0, r.err
}

func TestGenerateRequestBody(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个带示例请求体的请求
	requestBody := []byte("test body")
	request := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBuffer(requestBody))
	context.Request = request

	// 重复读取请求体 100 次
	for range 100 {
		// 调用 GenerateRequestBody 函数
		body, err := GenerateRequestBody(context)

		// 断言没有错误
		assert.NoError(t, err)

		// 断言返回的请求体与原始请求体一致
		assert.Equal(t, requestBody, body)
	}

	// 断言请求体已被替换为缓冲区内容
	bufferedBody, _ := io.ReadAll(context.Request.Body)
	assert.Equal(t, requestBody, bufferedBody)
}

func TestParseRequestBodyJSON(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个带示例请求体的请求
	requestBody := []byte(`{"test": "body"}`)
	request := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBuffer(requestBody))
	request.Header.Set("Content-Type", binding.MIMEJSON)
	context.Request = request

	// 调用 ParseRequestBody 函数
	var value any
	err := ParseRequestBody(context, &value, false)

	// 断言没有错误
	assert.NoError(t, err)
	assert.NotNil(t, value)

	// 断言返回的请求体与原始请求体一致
	assert.Equal(t, map[string]any{"test": "body"}, value)
}

func TestParseRequestBodyYAML(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个带示例请求体的请求
	requestBody := []byte("test: body")
	request := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBuffer(requestBody))
	request.Header.Set("Content-Type", binding.MIMEYAML)
	context.Request = request

	// 调用 ParseRequestBody 函数
	var value any
	err := ParseRequestBody(context, &value, false)

	// 断言没有错误
	assert.NoError(t, err)
	assert.NotNil(t, value)

	// 断言返回的请求体与原始请求体一致
	assert.Equal(t, map[string]any{"test": "body"}, value)
}

type testXmlStruct struct {
	XMLName xml.Name `xml:"block"`
	Test    string   `xml:"test"`
}

func TestParseRequestBodyXML(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个带示例请求体的请求
	requestBody := []byte(`<block><test>body</test></block>`)
	request := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBuffer(requestBody))
	request.Header.Set("Content-Type", binding.MIMEXML)
	context.Request = request

	// 调用 ParseRequestBody 函数
	var value testXmlStruct
	err := ParseRequestBody(context, &value, false)

	// 断言没有错误
	assert.NoError(t, err)
	assert.NotNil(t, value)

	// 断言返回的请求体与原始请求体一致
	assert.Equal(t, testXmlStruct{XMLName: xml.Name{Space: "", Local: "block"}, Test: "body"}, value)
}

type testFormStruct struct {
	Test string `form:"test"`
}

func TestParseRequestBodyForm(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个带示例请求体的请求
	requestBody := []byte("test=body")
	request := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBuffer(requestBody))
	request.Header.Set("Content-Type", binding.MIMEPOSTForm)
	context.Request = request

	// 调用 ParseRequestBody 函数
	var value testFormStruct
	err := ParseRequestBody(context, &value, false)

	// 断言没有错误
	assert.NoError(t, err)
	assert.NotNil(t, value)

	// 断言返回的请求体与原始请求体一致
	assert.Equal(t, testFormStruct{Test: "body"}, value)
}

func TestParseRequestBodyProtoBuf(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个带示例请求体的请求
	requestBody := []byte{0x0A, 0x04, 0x74, 0x65, 0x73, 0x74}
	request := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBuffer(requestBody))
	request.Header.Set("Content-Type", binding.MIMEPROTOBUF)
	context.Request = request

	// 调用 ParseRequestBody 函数
	var value TestProtoBufStruct
	err := ParseRequestBody(context, &value, false)

	// 断言没有错误
	assert.NoError(t, err)
	assert.NotNil(t, &value)

	// 断言返回的请求体与原始请求体一致
	assert.Equal(t, "test", value.Test)
}

func TestParseRequestBodyInvalidContentType(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个带示例请求体的请求
	requestBody := []byte("test body")
	request := httptest.NewRequest(http.MethodPost, "/test", bytes.NewBuffer(requestBody))
	request.Header.Set("Content-Type", "invalid")
	context.Request = request

	// 调用 ParseRequestBody 函数
	var value any
	err := ParseRequestBody(context, &value, false)

	// 断言没有错误
	assert.NoError(t, err)
	assert.Nil(t, value)
}

func TestParseRequestBodyEmptyBody(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个空请求体的请求
	request := httptest.NewRequest(http.MethodPost, "/test", nil)
	context.Request = request

	// 调用 ParseRequestBody 函数，并将 emptyRequestBodyContent 设为 true
	var value any
	err := ParseRequestBody(context, &value, true)

	// 断言没有错误
	assert.Equal(t, err, ErrorContentTypeIsEmpty)

	// 断言请求体已被替换为缓冲区内容
	bufferedBody, _ := io.ReadAll(context.Request.Body)
	assert.Equal(t, []byte{}, bufferedBody)
}

func TestGenerateRequestPath(t *testing.T) {
	// 创建一个新的 Gin 上下文
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())

	// 创建一个空请求体的请求
	request := httptest.NewRequest(http.MethodPost, "/test", nil)
	context.Request = request

	// 调用 GenerateRequestPath 函数
	path := GenerateRequestPath(context)

	// 断言返回的路径与预期路径一致
	assert.Equal(t, "/test", path)

	// 为请求 URL 设置查询字符串
	context.Request.URL.RawQuery = "param=value"

	// 调用 GenerateRequestPath 函数
	path = GenerateRequestPath(context)

	// 断言返回的路径与带查询字符串的预期路径一致
	assert.Equal(t, "/test?param=value", path)
}

func TestStringFilterFlags(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Test case 1",
			input:    "abc; def",
			expected: "abc",
		},
		{
			name:     "Test case 2",
			input:    "xyz",
			expected: "xyz",
		},
		{
			name:     "Test case 3",
			input:    "",
			expected: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := StringFilterFlags(tc.input)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestCalcRequestSize(t *testing.T) {
	// 创建一个新的请求
	request, _ := http.NewRequest(http.MethodGet, "/ping", nil)

	// 计算请求大小
	size := CalcRequestSize(request)

	// 断言大小正确
	assert.Equal(t, int64(16), size)
}

func TestGenerateRequestBodyCopyFailureDoesNotLeakPartialBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	request := httptest.NewRequest(http.MethodPost, "/test", nil)
	// 注入读取失败的 Body：io.Copy 先拷入 "partial" 再报错
	request.Body = io.NopCloser(&errReader{data: []byte("partial"), err: errors.New("read failure")})
	context.Request = request

	// 第一次调用：io.Copy 失败，返回错误
	body, err := GenerateRequestBody(context)
	assert.Error(t, err)
	assert.Equal(t, []byte("failed to get request body"), body)

	// 第二次调用：换上正常请求体，不得把上次失败的残缺数据当作完整请求体返回
	request.Body = io.NopCloser(strings.NewReader("complete"))
	body, err = GenerateRequestBody(context)
	assert.NoError(t, err)
	assert.Equal(t, []byte("complete"), body)
}

func TestGenerateRequestBodyErrorPathReturnsWritableBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	request := httptest.NewRequest(http.MethodPost, "/test", nil)
	request.Body = nil
	context.Request = request

	body, err := GenerateRequestBody(context)
	assert.NoError(t, err)
	assert.Equal(t, []byte("request body is nil"), body)

	// 返回的切片必须可写：若别名字符串常量的只读数据段，此处写入会 segfault
	body[0] = 'x'
	assert.Equal(t, byte('x'), body[0])
}
