//go:build !windows

package desktop

import "fmt"

func readCoreTemperatures() ([]coreTemperature, error) {
	return nil, fmt.Errorf("CPU core temperature reading is supported on Windows only")
}
