package desktop

import (
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

func TestCoreTempChartRetainsOnlyRecentSamplesAndCopiesReadings(t *testing.T) {
	chart := newCoreTempChart()
	start := time.Date(2026, time.December, 1, 1, 0, 0, 0, time.UTC)
	readings := []coreTemperature{{CPU: 0, Core: 0, Celsius: 45}}
	chart.AddSample(start, readings)
	readings[0].Celsius = 99
	chart.AddSample(start.Add(30*time.Second), []coreTemperature{{CPU: 0, Core: 0, Celsius: 50}})
	chart.AddSample(start.Add(61*time.Second), []coreTemperature{{CPU: 0, Core: 1, Celsius: 55}})

	if len(chart.samples) != 2 {
		t.Fatalf("chart kept %d samples, want only the last-minute samples", len(chart.samples))
	}
	if chart.samples[0].Readings[0].Celsius != 50 {
		t.Fatal("chart history retained an externally modified readings slice")
	}
	keys := chart.series()
	if len(keys) != 2 || keys[0] != (coreTempKey{cpu: 0, core: 0}) || keys[1] != (coreTempKey{cpu: 0, core: 1}) {
		t.Fatalf("chart series are not sorted by CPU/core: %+v", keys)
	}
}

func TestCoreTempChartKeepsPlotReadableWithManyCores(t *testing.T) {
	chart := newCoreTempChart()
	readings := make([]coreTemperature, 64)
	for core := range readings {
		readings[core] = coreTemperature{CPU: 0, Core: core, Celsius: 45}
	}
	chart.AddSample(time.Now(), readings)
	minimum := chart.MinSize()
	legendRows := (len(readings) + 3) / 4
	plotHeight := minimum.Height - 12 - float32(legendRows)*coreTempLegendGap - 28
	if plotHeight < 180 {
		t.Fatalf("plot height = %v with %d cores; want at least 180", plotHeight, len(readings))
	}
}

func TestCoreTempChartRendererBuildsLegendAxesAndTrend(t *testing.T) {
	chart := newCoreTempChart()
	start := time.Date(2026, time.December, 1, 1, 0, 0, 0, time.UTC)
	chart.AddSample(start, []coreTemperature{{CPU: 0, Core: 0, Celsius: 45}})
	chart.AddSample(start.Add(time.Second), []coreTemperature{{CPU: 0, Core: 0, Celsius: 51}})
	chart.Resize(fyne.NewSize(700, 300))
	renderer := chart.CreateRenderer()
	renderer.Layout(chart.Size())
	defer renderer.Destroy()

	labels, lines := inspectCoreTempChartObjects(renderer.Objects())
	for _, expected := range []string{"CPU0 Core0", "60s ago", "Now"} {
		if !containsString(labels, expected) {
			t.Errorf("chart is missing %q in labels %v", expected, labels)
		}
	}
	if lines != 8 {
		t.Fatalf("chart rendered %d lines, want legend, grid, axis and one trend segment", lines)
	}

	gapChart := newCoreTempChart()
	gapChart.AddSample(start, []coreTemperature{{CPU: 0, Core: 0, Celsius: 45}})
	gapChart.AddSample(start.Add(5*time.Second), []coreTemperature{{CPU: 0, Core: 0, Celsius: 52}})
	gapRenderer := gapChart.CreateRenderer()
	defer gapRenderer.Destroy()
	gapRenderer.Layout(fyne.NewSize(700, 300))
	_, lines = inspectCoreTempChartObjects(gapRenderer.Objects())
	if lines != 7 {
		t.Fatalf("chart bridged an inactive/missing interval: got %d lines, want no trend segment", lines)
	}

	inactiveChart := newCoreTempChart()
	inactiveChart.AddSample(start, []coreTemperature{{CPU: 0, Core: 0, Celsius: 45}})
	inactiveChart.Break()
	inactiveChart.AddSample(start.Add(time.Second), []coreTemperature{{CPU: 0, Core: 0, Celsius: 52}})
	inactiveRenderer := inactiveChart.CreateRenderer()
	defer inactiveRenderer.Destroy()
	inactiveRenderer.Layout(fyne.NewSize(700, 300))
	_, lines = inspectCoreTempChartObjects(inactiveRenderer.Objects())
	if lines != 7 {
		t.Fatalf("chart bridged a tab-inactive interval: got %d lines, want no trend segment", lines)
	}
}

func inspectCoreTempChartObjects(objects []fyne.CanvasObject) ([]string, int) {
	var labels []string
	var lines int
	for _, object := range objects {
		switch value := object.(type) {
		case *canvas.Text:
			labels = append(labels, value.Text)
		case *canvas.Line:
			lines++
		}
	}
	return labels, lines
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
