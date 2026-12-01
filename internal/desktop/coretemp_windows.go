//go:build windows

package desktop

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const coreTempFileMapRead = 0x0004

var (
	coreTempKernel32        = syscall.NewLazyDLL("kernel32.dll")
	coreTempOpenFileMapping = coreTempKernel32.NewProc("OpenFileMappingW")
	coreTempMapViewOfFile   = coreTempKernel32.NewProc("MapViewOfFile")
	coreTempUnmapViewOfFile = coreTempKernel32.NewProc("UnmapViewOfFile")
	coreTempCloseHandle     = coreTempKernel32.NewProc("CloseHandle")
	coreTempReadMemory      = coreTempKernel32.NewProc("ReadProcessMemory")
)

func readCoreTemperatures() ([]coreTemperature, error) {
	data, err := readCoreTempSharedData()
	if err != nil {
		return nil, err
	}
	return temperaturesFromCoreTempData(data)
}

func readCoreTempSharedData() (coreTempSharedDataEx, error) {
	name, err := syscall.UTF16PtrFromString("CoreTempMappingObjectEx")
	if err != nil {
		return coreTempSharedDataEx{}, fmt.Errorf("prepare Core Temp shared memory name: %w", err)
	}

	handle, _, callErr := coreTempOpenFileMapping.Call(
		coreTempFileMapRead,
		0,
		uintptr(unsafe.Pointer(name)),
	)
	runtime.KeepAlive(name)
	if handle == 0 {
		return coreTempSharedDataEx{}, coreTempWindowsCallError("open Core Temp shared memory", callErr)
	}
	defer coreTempCloseHandle.Call(handle)

	size := unsafe.Sizeof(coreTempSharedDataEx{})
	view, _, callErr := coreTempMapViewOfFile.Call(
		handle,
		coreTempFileMapRead,
		0,
		0,
		uintptr(size),
	)
	if view == 0 {
		return coreTempSharedDataEx{}, coreTempWindowsCallError("map Core Temp shared memory", callErr)
	}
	defer coreTempUnmapViewOfFile.Call(view)

	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return coreTempSharedDataEx{}, fmt.Errorf("get current process handle: %w", err)
	}
	buffer := make([]byte, int(size))
	var bytesRead uintptr
	ok, _, callErr := coreTempReadMemory.Call(
		uintptr(process),
		view,
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(size),
		uintptr(unsafe.Pointer(&bytesRead)),
	)
	runtime.KeepAlive(buffer)
	if ok == 0 {
		return coreTempSharedDataEx{}, coreTempWindowsCallError("copy Core Temp shared memory", callErr)
	}
	if bytesRead != size {
		return coreTempSharedDataEx{}, fmt.Errorf("read %d bytes from Core Temp shared memory; expected %d", bytesRead, size)
	}

	var data coreTempSharedDataEx
	if err := binary.Read(bytes.NewReader(buffer), binary.LittleEndian, &data); err != nil {
		return coreTempSharedDataEx{}, fmt.Errorf("decode Core Temp shared memory: %w", err)
	}
	return data, nil
}

func coreTempWindowsCallError(operation string, callErr error) error {
	if errno, ok := callErr.(syscall.Errno); ok && errno != 0 {
		return fmt.Errorf("%s: %w", operation, errno)
	}
	return fmt.Errorf("%s failed", operation)
}
