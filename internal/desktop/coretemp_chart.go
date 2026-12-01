package desktop

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	coreTempChartWindow = time.Minute
	coreTempChartMaxGap = 1500 * time.Millisecond
	coreTempChartWidth  = float32(520)
	coreTempLegendWidth = float32(112)
	coreTempLegendGap   = float32(18)
)

type coreTempPoint struct {
	at    time.Time
	value float64
}

type coreTempKey struct {
	cpu  int
	core int
}

type coreTempChart struct {
	widget.BaseWidget
	samples      []coreTempSample
	now          time.Time
	breakPending bool
}

func newCoreTempChart() *coreTempChart {
	chart := &coreTempChart{now: time.Now().UTC()}
	chart.ExtendBaseWidget(chart)
	return chart
}

func (c *coreTempChart) AddSample(at time.Time, readings []coreTemperature) {
	if len(readings) == 0 {
		c.SetNow(at)
		return
	}
	copyOfReadings := append([]coreTemperature(nil), readings...)
	c.samples = append(c.samples, coreTempSample{
		At: at.UTC(), Readings: copyOfReadings, BreakBefore: c.breakPending,
	})
	c.breakPending = false
	c.prune(at)
	c.Refresh()
}

func (c *coreTempChart) Break() {
	c.breakPending = true
	c.Refresh()
}

func (c *coreTempChart) SetNow(now time.Time) {
	c.prune(now)
	c.Refresh()
}

func (c *coreTempChart) prune(now time.Time) {
	c.now = now.UTC()
	cutoff := c.now.Add(-coreTempChartWindow)
	first := 0
	for first < len(c.samples) && c.samples[first].At.Before(cutoff) {
		first++
	}
	if first > 0 {
		c.samples = append([]coreTempSample(nil), c.samples[first:]...)
	}
}

func (c *coreTempChart) series() []coreTempKey {
	found := make(map[coreTempKey]struct{})
	for _, sample := range c.samples {
		for _, reading := range sample.Readings {
			found[coreTempKey{cpu: reading.CPU, core: reading.Core}] = struct{}{}
		}
	}
	keys := make([]coreTempKey, 0, len(found))
	for key := range found {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].cpu != keys[j].cpu {
			return keys[i].cpu < keys[j].cpu
		}
		return keys[i].core < keys[j].core
	})
	return keys
}

func (c *coreTempChart) CreateRenderer() fyne.WidgetRenderer {
	renderer := &coreTempChartRenderer{chart: c}
	renderer.rebuild(c.Size())
	return renderer
}

func (c *coreTempChart) MinSize() fyne.Size {
	columns := int(coreTempChartWidth) / int(coreTempLegendWidth)
	rows := (len(c.series()) + columns - 1) / columns
	return fyne.NewSize(coreTempChartWidth, 250+float32(rows)*coreTempLegendGap)
}

type coreTempChartRenderer struct {
	chart   *coreTempChart
	size    fyne.Size
	objects []fyne.CanvasObject
}

func (r *coreTempChartRenderer) Layout(size fyne.Size) {
	r.rebuild(size)
}

func (r *coreTempChartRenderer) MinSize() fyne.Size { return r.chart.MinSize() }

func (r *coreTempChartRenderer) Refresh() {
	r.rebuild(r.size)
	for _, object := range r.objects {
		canvas.Refresh(object)
	}
}

func (r *coreTempChartRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *coreTempChartRenderer) Destroy()                     {}

func (r *coreTempChartRenderer) rebuild(size fyne.Size) {
	minimum := r.chart.MinSize()
	if size.Width < minimum.Width {
		size.Width = minimum.Width
	}
	if size.Height < minimum.Height {
		size.Height = minimum.Height
	}
	r.size = size

	background := canvas.NewRectangle(theme.Color(theme.ColorNameBackground))
	background.Resize(size)
	r.objects = []fyne.CanvasObject{background}

	keys := r.chart.series()
	colors := make(map[coreTempKey]color.Color, len(keys))
	columns := int(size.Width / coreTempLegendWidth)
	if columns < 1 {
		columns = 1
	}
	if columns > 6 {
		columns = 6
	}
	legendRows := (len(keys) + columns - 1) / columns
	for index, key := range keys {
		lineColor := coreTempSeriesColor(index)
		colors[key] = lineColor
		column := index % columns
		row := index / columns
		cellWidth := size.Width / float32(columns)
		y := float32(4) + float32(row)*coreTempLegendGap
		legendLine := canvas.NewLine(lineColor)
		legendLine.StrokeWidth = 2
		legendLine.Position1 = fyne.NewPos(float32(column)*cellWidth, y+7)
		legendLine.Position2 = fyne.NewPos(float32(column)*cellWidth+14, y+7)
		label := canvas.NewText(fmt.Sprintf("CPU%d Core%d", key.cpu, key.core), theme.Color(theme.ColorNameForeground))
		label.TextSize = 10
		label.Move(fyne.NewPos(float32(column)*cellWidth+19, y))
		label.Resize(fyne.NewSize(cellWidth-20, coreTempLegendGap))
		r.objects = append(r.objects, legendLine, label)
	}

	plotLeft := float32(52)
	plotRight := size.Width - 12
	plotTop := float32(12) + float32(legendRows)*coreTempLegendGap
	plotBottom := size.Height - 28
	plotWidth := plotRight - plotLeft
	plotHeight := plotBottom - plotTop
	gridColor := coreTempGridColor(theme.Color(theme.ColorNameForeground))
	foreground := theme.Color(theme.ColorNameForeground)

	samples := r.chart.samples
	if len(samples) == 0 {
		message := canvas.NewText("Waiting for CPU temperature samples", foreground)
		message.Alignment = fyne.TextAlignCenter
		message.TextSize = 12
		message.Move(fyne.NewPos(plotLeft, plotTop+plotHeight/2-8))
		message.Resize(fyne.NewSize(plotWidth, 20))
		r.objects = append(r.objects, message)
		return
	}

	minimumValue, maximumValue := coreTempChartRange(samples)
	for tick := 0; tick <= 4; tick++ {
		fraction := float32(tick) / 4
		y := plotTop + plotHeight*fraction
		grid := canvas.NewLine(gridColor)
		grid.StrokeWidth = 1
		grid.Position1 = fyne.NewPos(plotLeft, y)
		grid.Position2 = fyne.NewPos(plotRight, y)
		r.objects = append(r.objects, grid)

		value := maximumValue - (maximumValue-minimumValue)*float64(fraction)
		label := canvas.NewText(fmt.Sprintf("%.0f C", value), foreground)
		label.TextSize = 9
		label.Move(fyne.NewPos(0, y-7))
		label.Resize(fyne.NewSize(plotLeft-5, 14))
		r.objects = append(r.objects, label)
	}
	axis := canvas.NewLine(gridColor)
	axis.StrokeWidth = 1
	axis.Position1 = fyne.NewPos(plotLeft, plotTop)
	axis.Position2 = fyne.NewPos(plotLeft, plotBottom)
	r.objects = append(r.objects, axis)

	oldLabel := canvas.NewText("60s ago", foreground)
	oldLabel.TextSize = 9
	oldLabel.Move(fyne.NewPos(plotLeft, plotBottom+5))
	oldLabel.Resize(fyne.NewSize(70, 14))
	nowLabel := canvas.NewText("Now", foreground)
	nowLabel.Alignment = fyne.TextAlignTrailing
	nowLabel.TextSize = 9
	nowLabel.Move(fyne.NewPos(plotRight-45, plotBottom+5))
	nowLabel.Resize(fyne.NewSize(45, 14))
	r.objects = append(r.objects, oldLabel, nowLabel)

	if plotWidth <= 0 || plotHeight <= 0 || len(keys) == 0 {
		return
	}
	previous := make(map[coreTempKey]coreTempPoint, len(keys))
	for _, sample := range samples {
		if sample.BreakBefore {
			previous = make(map[coreTempKey]coreTempPoint, len(keys))
		}
		for _, reading := range sample.Readings {
			key := coreTempKey{cpu: reading.CPU, core: reading.Core}
			point := coreTempPoint{at: sample.At, value: reading.Celsius}
			if previousPoint, ok := previous[key]; ok {
				gap := point.at.Sub(previousPoint.at)
				if gap > 0 && gap <= coreTempChartMaxGap {
					line := canvas.NewLine(colors[key])
					line.StrokeWidth = 2
					line.Position1 = r.position(previousPoint, minimumValue, maximumValue, plotLeft, plotTop, plotWidth, plotHeight)
					line.Position2 = r.position(point, minimumValue, maximumValue, plotLeft, plotTop, plotWidth, plotHeight)
					r.objects = append(r.objects, line)
				}
			}
			previous[key] = point
		}
	}
	for _, key := range keys {
		point, ok := previous[key]
		if !ok {
			continue
		}
		position := r.position(point, minimumValue, maximumValue, plotLeft, plotTop, plotWidth, plotHeight)
		marker := canvas.NewCircle(colors[key])
		marker.Resize(fyne.NewSize(7, 7))
		marker.Move(fyne.NewPos(position.X-3.5, position.Y-3.5))
		r.objects = append(r.objects, marker)
	}
}

func (r *coreTempChartRenderer) position(
	point coreTempPoint,
	minimum, maximum float64,
	left, top, width, height float32,
) fyne.Position {
	xFraction := float64(point.at.Sub(r.chart.now.Add(-coreTempChartWindow))) / float64(coreTempChartWindow)
	xFraction = math.Max(0, math.Min(1, xFraction))
	yFraction := (maximum - point.value) / (maximum - minimum)
	yFraction = math.Max(0, math.Min(1, yFraction))
	return fyne.NewPos(
		left+width*float32(xFraction),
		top+height*float32(yFraction),
	)
}

func coreTempChartRange(samples []coreTempSample) (float64, float64) {
	minimum, maximum := math.Inf(1), math.Inf(-1)
	for _, sample := range samples {
		for _, reading := range sample.Readings {
			minimum = math.Min(minimum, reading.Celsius)
			maximum = math.Max(maximum, reading.Celsius)
		}
	}
	minimum = math.Floor((minimum-5)/10) * 10
	maximum = math.Ceil((maximum+5)/10) * 10
	if maximum-minimum < 20 {
		center := (maximum + minimum) / 2
		minimum = math.Floor((center-10)/10) * 10
		maximum = minimum + 20
	}
	return minimum, maximum
}

func coreTempSeriesColor(index int) color.Color {
	palette := [...]color.NRGBA{
		{R: 59, G: 130, B: 246, A: 255},
		{R: 34, G: 197, B: 94, A: 255},
		{R: 249, G: 115, B: 22, A: 255},
		{R: 217, G: 70, B: 239, A: 255},
		{R: 20, G: 184, B: 166, A: 255},
		{R: 234, G: 179, B: 8, A: 255},
		{R: 236, G: 72, B: 153, A: 255},
		{R: 132, G: 204, B: 22, A: 255},
	}
	return palette[index%len(palette)]
}

func coreTempGridColor(foreground color.Color) color.Color {
	r, g, b, _ := foreground.RGBA()
	return color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 48}
}
