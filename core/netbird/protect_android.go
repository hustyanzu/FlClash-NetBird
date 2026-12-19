//go:build android

package netbird

import (
	nbnet "github.com/netbirdio/netbird/client/net"
)

func SetProtectSocket(protect func(fd int32) bool) {
	nbnet.SetAndroidProtectSocketFn(protect)
}
