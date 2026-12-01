package conver

import "unsafe"

// StringToBytes 将字符串转换为字节切片
// 使用 unsafe.Slice 进行零拷贝转换，提高性能
func StringToBytes(s string) []byte {
	// 快速路径：空字符串直接返回空切片
	if len(s) == 0 {
		return []byte{}
	}

	return unsafe.Slice(unsafe.StringData(s), len(s))
}
