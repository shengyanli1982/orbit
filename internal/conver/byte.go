package conver

import "unsafe"

// BytesToString 将字节切片转换为字符串
// 使用 unsafe.String 进行零拷贝转换，提高性能
func BytesToString(b []byte) string {
	return unsafe.String(unsafe.SliceData(b), len(b))
}
