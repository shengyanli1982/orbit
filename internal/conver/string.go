package conver

import "unsafe"

// StringToBytes 将字符串转换为字节切片
// 使用 unsafe.Slice 进行零拷贝转换，提高性能。
// 边界约束：返回值底层指向原字符串内存，只读不可写，
// 不得扩容或修改，不得跨 goroutine 长期持有；
// 适用场景：日志/中间件等 handler 执行期间的临时只读拼接
func StringToBytes(s string) []byte {
	// 快速路径：空字符串直接返回空切片
	if len(s) == 0 {
		return []byte{}
	}

	return unsafe.Slice(unsafe.StringData(s), len(s))
}
