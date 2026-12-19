//go:build !android

package netbird

func SetProtectSocket(protect func(fd int32) bool) {}
