package desktop

import (
	"fmt"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

const (
	coreTempReadingCellWidth  = float32(124)
	coreTempReadingCellHeight = float32(24)
)

type coreTempCPUGroup struct {
	CPU   int
	Cores []coreTemperature
}

func newCoreTempReadingsView() *fyne.Container {
	return container.NewVBox()
}

func updateCoreTempReadingsView(view *fyne.Container, readings []coreTemperature, err error) {
	view.RemoveAll()
	if err == nil {
		groups := groupCoreTemperatures(readings)
		groupViews := make([]fyne.CanvasObject, 0, len(groups))
		for _, group := range groups {
			title := widget.NewLabelWithStyle(fmt.Sprintf("CPU %d", group.CPU), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			groupViews = append(groupViews, container.NewVBox(title, newCoreTempCoreGrid(group.Cores)))
		}
		if len(groupViews) > 0 {
			view.Add(container.NewGridWithColumns(len(groupViews), groupViews...))
		}
	}
	view.Refresh()
}

func groupCoreTemperatures(readings []coreTemperature) []coreTempCPUGroup {
	groupsByCPU := make(map[int][]coreTemperature)
	for _, reading := range readings {
		groupsByCPU[reading.CPU] = append(groupsByCPU[reading.CPU], reading)
	}
	cpuIDs := make([]int, 0, len(groupsByCPU))
	for cpu := range groupsByCPU {
		cpuIDs = append(cpuIDs, cpu)
	}
	sort.Ints(cpuIDs)

	groups := make([]coreTempCPUGroup, 0, len(cpuIDs))
	for _, cpu := range cpuIDs {
		cores := groupsByCPU[cpu]
		sort.Slice(cores, func(i, j int) bool { return cores[i].Core < cores[j].Core })
		groups = append(groups, coreTempCPUGroup{CPU: cpu, Cores: cores})
	}
	return groups
}

func newCoreTempCoreGrid(readings []coreTemperature) *fyne.Container {
	grid := container.NewGridWrap(fyne.NewSize(coreTempReadingCellWidth, coreTempReadingCellHeight))
	updateCoreTempCoreGrid(grid, readings)
	return grid
}

func updateCoreTempCoreGrid(grid *fyne.Container, readings []coreTemperature) {
	grid.RemoveAll()
	for _, reading := range readings {
		cell := widget.NewLabelWithStyle(formatCoreTemperatureCell(reading), fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
		grid.Add(cell)
	}
	grid.Refresh()
}

func formatCoreTemperatureCell(reading coreTemperature) string {
	return fmt.Sprintf("Core %02d  %.1f C", reading.Core, reading.Celsius)
}
