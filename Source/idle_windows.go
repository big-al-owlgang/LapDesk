package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var getLastInputInfo = shellUser.NewProc("GetLastInputInfo")

// Session-wide elapsed time only. No hooks, input contents, mouse positions,
// process names, or window titles are needed.
func sessionIdleAge() (int64, bool) {
	var info struct{ size, tick uint32 }
	info.size = uint32(unsafe.Sizeof(info))
	if getLastInputInfo.Find() != nil {
		return 0, false
	}
	ok, _, _ := getLastInputInfo.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return 0, false
	}
	return inputAge(windows.DurationSinceBoot().Milliseconds(), info.tick)
}
