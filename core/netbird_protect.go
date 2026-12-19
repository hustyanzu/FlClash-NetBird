package core

import (
	"sync"

	"core/netbird"
)

var (
	netBirdProtectMu      sync.Mutex
	netBirdProcessProtect func(fd int) bool
	netBirdTunProtect     func(fd int) bool
)

func SetNetBirdProcessProtect(protect func(fd int) bool) {
	netBirdProtectMu.Lock()
	netBirdProcessProtect = protect
	active := netBirdTunProtect
	if active == nil {
		active = netBirdProcessProtect
	}
	netBirdProtectMu.Unlock()
	applyNetBirdProtect(active)
	netbirdRuntime.networkChanged()
}

func applyNetBirdProtect(protect func(fd int) bool) {
	if protect == nil {
		netbird.SetProtectSocket(nil)
		return
	}
	netbird.SetProtectSocket(func(fd int32) bool {
		return protect(int(fd))
	})
}

func setNetBirdTunProtect(protect func(fd int) bool) {
	netBirdProtectMu.Lock()
	netBirdTunProtect = protect
	active := protect
	if active == nil {
		active = netBirdProcessProtect
	}
	netBirdProtectMu.Unlock()
	applyNetBirdProtect(active)
}
