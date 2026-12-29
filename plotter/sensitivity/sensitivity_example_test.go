// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sensitivity_test

import (
	"image/color"
	"log"
	"math"
	"math/rand/v2"
	"os"

	"gonum.org/v1/gonum/mat"

	"gonum.org/v1/plot"
	"gonum.org/v1/plot/palette/moreland"
	"gonum.org/v1/plot/plotter"
	"gonum.org/v1/plot/plotter/sensitivity"
	"gonum.org/v1/plot/vg"
	"gonum.org/v1/plot/vg/draw"
	"gonum.org/v1/plot/vg/vgimg"
)

// This example compares a flow-based scatterplot, which only considers the plotted
// variables, with a generalized sensitivity scatterplot of the same data. The color
// of each line is given by the value of the hidden variable.
func ExampleLines() {
	data := mixture(400)
	const x, y, z = 0, 1, 2

	est := sensitivity.Estimator{K: 20}
	flow, err := est.Estimate(data, x, y, x)
	if err != nil {
		log.Panic(err)
	}
	general, err := est.Estimate(data, x, y, x, z)
	if err != nil {
		log.Panic(err)
	}

	colors := moreland.SmoothBlueRed()
	colors.SetMin(0)
	colors.SetMax(1)

	img := vgimg.New(18*vg.Centimeter, 8*vg.Centimeter)
	tiles := draw.Tiles{Rows: 1, Cols: 2, PadX: vg.Centimeter / 2}
	for i, panel := range []struct {
		title string
		field *sensitivity.Field
	}{
		{title: "Flow-based", field: flow},
		{title: "Generalized", field: general},
	} {
		lines := sensitivity.NewLines(panel.field)
		lines.LineStyleFunc = func(i int) draw.LineStyle {
			col, err := colors.At(data.At(i, z))
			if err != nil {
				log.Panic(err)
			}
			return draw.LineStyle{Color: col, Width: vg.Points(0.75)}
		}

		p := plot.New()
		p.Title.Text = panel.title
		p.X.Label.Text = "x"
		p.Y.Label.Text = "y"
		p.Add(lines)
		p.Draw(tiles.At(draw.New(img), i, 0))
	}
	save(img, "testdata/lines.png")
}

// This example shows the direction of the relationship between acceleration
// and fuel economy when considered with each of three other variables.
func ExampleFan() {
	est := sensitivity.Estimator{K: 60}
	fields, err := est.EstimateEach(carData, acceleration, mpg, acceleration,
		displacement, horsepower, weight,
	)
	if err != nil {
		log.Panic(err)
	}

	fan, err := sensitivity.NewFan(fields...)
	if err != nil {
		log.Panic(err)
	}
	for i, col := range []color.Color{
		color.RGBA{R: 213, G: 94, A: 255},
		color.RGBA{G: 114, B: 178, A: 255},
		color.RGBA{G: 158, B: 115, A: 255},
	} {
		fan.LineStyles[i] = draw.LineStyle{Color: col, Width: vg.Points(0.75)}
	}
	fan.FillColor = func(int) color.Color { return color.NRGBA{A: 40} }

	p := plot.New()
	p.X.Label.Text = "Acceleration (0-60 mph, s)"
	p.Y.Label.Text = "Miles per gallon"
	p.Add(fan)
	thumbs := fan.Thumbnailers()
	for i, name := range []string{"displacement", "horsepower", "weight"} {
		p.Legend.Add(name, thumbs[i])
	}
	p.Legend.Top = true
	p.Legend.Left = true

	img := vgimg.New(15*vg.Centimeter, 12*vg.Centimeter)
	p.Draw(draw.New(img))
	save(img, "testdata/fan.png")
}

// This example shows the magnitude of the relationship between acceleration
// and fuel economy when considered with each of three other variables.
func ExampleStar() {
	est := sensitivity.Estimator{K: 60}
	fields, err := est.EstimateEach(carData, acceleration, mpg, acceleration,
		displacement, horsepower, weight,
	)
	if err != nil {
		log.Panic(err)
	}

	star, err := sensitivity.NewStar(fields...)
	if err != nil {
		log.Panic(err)
	}
	star.LineStyle.Width = vg.Points(0.5)
	star.LineStyle.Color = color.RGBA{G: 114, B: 178, A: 255}
	star.FillColor = func(int) color.Color {
		return color.NRGBA{G: 114, B: 178, A: 60}
	}

	p := plot.New()
	p.X.Label.Text = "Acceleration (0-60 mph, s)"
	p.Y.Label.Text = "Miles per gallon"
	p.Add(star)
	thumbs := star.Thumbnailers()
	for i, name := range []string{"displacement", "horsepower", "weight"} {
		p.Legend.Add(name, thumbs[i])
	}
	p.Legend.Top = true
	p.Legend.Left = true

	img := vgimg.New(15*vg.Centimeter, 12*vg.Centimeter)
	p.Draw(draw.New(img))
	save(img, "testdata/star.png")
}

// Columns of carData.
const (
	displacement = iota
	horsepower
	weight
	acceleration
	mpg
)

// This example selects observations that are close to the streamline passing
// through one of the points. The distance includes the hidden variable, so points
// that are only close to the streamline in the plotted projection are not selected.
func ExampleField_Streamline() {
	data := mixture(1500)
	const x, y, z = 0, 1, 2

	field, err := sensitivity.Estimator{K: 20}.Estimate(data, x, y, x, z)
	if err != nil {
		log.Panic(err)
	}

	// Start from an observation that is mostly sinusoidal.
	var seed int
	for i := range field.XYs {
		if math.Abs(data.At(i, z)-0.25) < math.Abs(data.At(seed, z)-0.25) {
			seed = i
		}
	}
	stream := field.Streamline(seed, 0.05)
	selected := make(map[int]bool)
	for _, i := range stream.Near(0.3) {
		selected[i] = true
	}

	lines := sensitivity.NewLines(field)
	lines.LineStyleFunc = func(i int) draw.LineStyle {
		sty := draw.LineStyle{Color: color.Gray{Y: 180}, Width: vg.Points(0.75)}
		if selected[i] {
			sty.Color = color.RGBA{R: 213, G: 94, A: 255}
		}
		return sty
	}
	path, err := plotter.NewLine(stream)
	if err != nil {
		log.Panic(err)
	}
	path.Color = color.RGBA{G: 114, B: 178, A: 255}
	path.Width = vg.Points(2)

	p := plot.New()
	p.X.Label.Text = "x"
	p.Y.Label.Text = "y"
	p.Add(lines, path)

	img := vgimg.New(10*vg.Centimeter, 8*vg.Centimeter)
	p.Draw(draw.New(img))
	save(img, "testdata/streamline.png")
}

// mixture returns samples of a function of x and z that changes smoothly from
// a sine to a line as z increases. The columns are x, y and z.
func mixture(n int) *mat.Dense {
	rnd := rand.New(rand.NewPCG(1, 1))
	data := mat.NewDense(n, 3, nil)
	for i := range n {
		x, z := rnd.Float64(), rnd.Float64()
		y := (1-z)*math.Sin(2*math.Pi*x) + z*(2*x-1)
		data.SetRow(i, []float64{x, y, z})
	}
	return data
}

func save(img *vgimg.Canvas, path string) {
	w, err := os.Create(path)
	if err != nil {
		log.Panic(err)
	}
	_, err = vgimg.PngCanvas{Canvas: img}.WriteTo(w)
	if err != nil {
		log.Panic(err)
	}
	err = w.Close()
	if err != nil {
		log.Panic(err)
	}
}
