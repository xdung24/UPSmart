package desktop

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

func TestCoreTempSharedDataLayout(t *testing.T) {
	var data coreTempSharedDataEx
	if got := unsafe.Sizeof(data); got != 4740 {
		t.Fatalf("shared data size = %d, want 4740", got)
	}
	if got := unsafe.Offsetof(data.StructVersion); got != 2688 {
		t.Fatalf("structure version offset = %d, want 2688", got)
	}
}

func TestTemperaturesFromCoreTempDataConvertsDistanceAndFahrenheit(t *testing.T) {
	data := coreTempSharedDataEx{
		CPUCount:      1,
		CoreCount:     2,
		StructVersion: 2,
		TjMax:         [128]uint32{100},
		Temp:          [256]float32{20, 10},
		DeltaToTjMax:  1,
		Fahrenheit:    1,
	}

	readings, err := temperaturesFromCoreTempData(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(readings) != 2 || readings[0].CPU != 0 || readings[0].Core != 0 {
		t.Fatalf("unexpected core readings: %+v", readings)
	}
	if got := readings[0].Celsius; math.Abs(got-26.666667) > 0.001 {
		t.Errorf("first temperature = %.6f C, want 26.666667 C", got)
	}
	if got := readings[1].Celsius; math.Abs(got-32.222222) > 0.001 {
		t.Errorf("second temperature = %.6f C, want 32.222222 C", got)
	}
}

func TestTemperaturesFromCoreTempDataRejectsInvalidCountsAndMissingTjMax(t *testing.T) {
	tests := []struct {
		name string
		data coreTempSharedDataEx
	}{
		{name: "missing structure version"},
		{name: "zero CPU count", data: coreTempSharedDataEx{StructVersion: 2, CoreCount: 1}},
		{name: "zero core count", data: coreTempSharedDataEx{StructVersion: 2, CPUCount: 1}},
		{name: "missing TjMax", data: coreTempSharedDataEx{
			StructVersion: 2, CPUCount: 1, CoreCount: 1, DeltaToTjMax: 1,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := temperaturesFromCoreTempData(tt.data); err == nil {
				t.Fatal("expected invalid Core Temp data to be rejected")
			}
		})
	}
}

func TestCoreTemperatureSummaryAndCellsStayCompact(t *testing.T) {
	sampledAt := time.Date(2026, time.December, 1, 1, 2, 3, 0, time.UTC)
	readings := []coreTemperature{
		{CPU: 0, Core: 0, Celsius: 42.25},
		{CPU: 0, Core: 1, Celsius: 51.5},
	}
	got := formatCoreTemperatureSummary(readings, nil, sampledAt)
	if !strings.Contains(got, "Sampled 2026-12-01 01:02:03 UTC") ||
		!strings.Contains(got, "Max 51.5 C") ||
		strings.Contains(got, "CPU0") {
		t.Fatalf("unexpected temperature display: %q", got)
	}
	if got := formatCoreTemperatureCell(readings[0]); got != "Core 00  42.2 C" {
		t.Fatalf("unexpected compact core cell: %q", got)
	}
	if got := formatCoreTemperatureSummary(nil, context.Canceled, sampledAt); !strings.Contains(got, "context canceled") {
		t.Fatalf("read error was not disclosed: %q", got)
	}
}

func TestCoreTemperatureReadingsGridUsesFewerAdaptiveRows(t *testing.T) {
	readings := make([]coreTemperature, 18)
	for core := range readings {
		readings[core] = coreTemperature{CPU: 0, Core: core, Celsius: 37.5}
	}
	grid := newCoreTempCoreGrid(readings)
	if len(grid.Objects) != len(readings) {
		t.Fatalf("grid has %d core cells, want %d", len(grid.Objects), len(readings))
	}

	size := fyne.NewSize(coreTempReadingCellWidth*7, coreTempReadingCellHeight*3)
	grid.Layout.Layout(grid.Objects, size)
	firstRowY := grid.Objects[0].Position().Y
	if grid.Objects[5].Position().Y != firstRowY ||
		grid.Objects[6].Position().Y <= firstRowY ||
		grid.Objects[12].Position().Y <= grid.Objects[6].Position().Y {
		t.Fatal("18 core readings did not wrap into compact rows at six columns")
	}
}

func TestCoreTemperatureReadingsHaveOneHeadingPerCPU(t *testing.T) {
	readings := []coreTemperature{
		{CPU: 1, Core: 0, Celsius: 48},
		{CPU: 0, Core: 1, Celsius: 42},
		{CPU: 0, Core: 0, Celsius: 41},
	}
	groups := groupCoreTemperatures(readings)
	if len(groups) != 2 || groups[0].CPU != 0 || groups[1].CPU != 1 {
		t.Fatalf("CPU groups are not sorted or grouped: %+v", groups)
	}
	if len(groups[0].Cores) != 2 || groups[0].Cores[0].Core != 0 || groups[0].Cores[1].Core != 1 {
		t.Fatalf("CPU 0 cores are not sorted/grouped: %+v", groups[0].Cores)
	}

	view := newCoreTempReadingsView()
	updateCoreTempReadingsView(view, readings, nil)
	if len(view.Objects) != 1 {
		t.Fatalf("view has %d group rows, want one row of CPU groups", len(view.Objects))
	}
	cpuColumns, ok := view.Objects[0].(*fyne.Container)
	if !ok || len(cpuColumns.Objects) != 2 {
		t.Fatal("view does not show one column for each CPU")
	}
	for index, cpuID := range []int{0, 1} {
		groupView, ok := cpuColumns.Objects[index].(*fyne.Container)
		if !ok || len(groupView.Objects) != 2 {
			t.Fatalf("CPU %d group is missing its title or core grid", cpuID)
		}
		title, ok := groupView.Objects[0].(*widget.Label)
		if !ok || title.Text != fmt.Sprintf("CPU %d", cpuID) {
			t.Fatalf("CPU %d heading = %v", cpuID, groupView.Objects[0])
		}
		grid, ok := groupView.Objects[1].(*fyne.Container)
		if !ok {
			t.Fatalf("CPU %d core readings are not in a grid", cpuID)
		}
		for _, cell := range grid.Objects {
			label, ok := cell.(*widget.Label)
			if !ok || strings.Contains(label.Text, "CPU") {
				t.Fatalf("core cell repeats CPU heading: %v", cell)
			}
		}
	}
}

func TestCoreTempPollingStopsReadingWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	calls := make(chan struct{}, 10)
	published := make(chan struct{}, 10)
	read := func() ([]coreTemperature, error) {
		calls <- struct{}{}
		return nil, nil
	}
	go func() {
		defer close(done)
		pollCoreTemperatures(ctx, time.Hour, read, func([]coreTemperature, error) {
			published <- struct{}{}
		})
	}()

	select {
	case <-calls:
	case <-time.After(time.Second):
		t.Fatal("poller did not read an initial sample")
	}
	select {
	case <-published:
	case <-time.After(time.Second):
		t.Fatal("poller did not publish its initial sample")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("poller did not stop after cancellation")
	}
	select {
	case <-calls:
		t.Fatal("poller performed an extra read after the initial sample")
	default:
	}
}
