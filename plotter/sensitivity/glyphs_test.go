// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sensitivity

import (
	"math"
	"testing"

	"gonum.org/v1/plot"
	"gonum.org/v1/plot/plotter"
	"gonum.org/v1/plot/vg"
	"gonum.org/v1/plot/vg/draw"
)

// TestHeading checks that glyphs are tangent to the rendered curve for
// different axis scales and canvas shapes.
func TestHeading(t *testing.T) {
	c := draw.Canvas{Rectangle: vg.Rectangle{Max: vg.Point{X: 200, Y: 100}}}
	axis := func(lo, hi float64, scale plot.Normalizer) plot.Axis {
		return plot.Axis{Min: lo, Max: hi, Scale: scale}
	}
	linear := plot.LinearScale{}
	inverted := plot.InvertedScale{Normalizer: linear}
	for _, test := range []struct {
		name  string
		x, y  plot.Axis
		p     plotter.XY
		trend Trend
		want  float64 // want is the slope on the canvas.
	}{
		{
			name: "linear",
			x:    axis(0, 10, linear), y: axis(0, 1000, linear),
			p: plotter.XY{X: 5, Y: 500}, trend: Trend{U: 1, V: 100},
			want: 0.5,
		},
		{
			name: "linear_at_zero",
			x:    axis(-1, 1, linear), y: axis(-1, 1, linear),
			p: plotter.XY{}, trend: Trend{U: 1, V: 1},
			want: 0.5,
		},
		{
			name: "inverted",
			x:    axis(0, 10, linear), y: axis(0, 1000, inverted),
			p: plotter.XY{X: 5, Y: 500}, trend: Trend{U: 1, V: 100},
			want: -0.5,
		},
		{
			// y = x² has a constant slope on logarithmic axes.
			name: "log_at_axis_minimum",
			x:    axis(1e-2, 1e2, plot.LogScale{}), y: axis(1e-4, 1e4, plot.LogScale{}),
			p: plotter.XY{X: 1e-2, Y: 1e-4}, trend: Trend{U: 1, V: 2e-2},
			want: 0.5,
		},
	} {
		plt := plot.New()
		plt.X, plt.Y = test.x, test.y
		theta, ok := heading(&c, plt, test.p, test.trend)
		if !ok {
			t.Errorf("%s: no heading", test.name)
			continue
		}
		// The gradient is numerical. This is an error of less than 0.05°.
		if got := math.Tan(theta); math.Abs(got-test.want) > 5e-4 {
			t.Errorf("%s: slope = %v; want %v", test.name, got, test.want)
		}
	}
	_, ok := heading(&c, plot.New(), plotter.XY{}, Trend{})
	if ok {
		t.Error("unexpected heading for zero trend")
	}
}

func TestOrient(t *testing.T) {
	const deg = math.Pi / 180
	for _, test := range []struct {
		name   string
		angles []float64
		want   float64 // want is the spread of the fan.
	}{
		{name: "near_vertical", angles: []float64{89, -89, 88}, want: 3},
		{name: "opposite", angles: []float64{10, 190}, want: 0},
		{name: "spread", angles: []float64{0, 80, -80}, want: 100},
		{name: "horizontal", angles: []float64{-5, 5}, want: 10},
	} {
		rays := make([]ray, len(test.angles))
		for i, a := range test.angles {
			rays[i].theta = a * deg
		}
		orient(rays)
		lo, hi := math.Inf(1), math.Inf(-1)
		for i, r := range rays {
			lo = min(lo, r.theta)
			hi = max(hi, r.theta)
			if d := math.Remainder(r.theta-test.angles[i]*deg, math.Pi); math.Abs(d) > 1e-9 {
				t.Errorf("%s: axis of ray %d changed by %v", test.name, i, d)
			}
		}
		if got := (hi - lo) / deg; math.Abs(got-test.want) > 1e-6 {
			t.Errorf("%s: spread = %v; want %v", test.name, got, test.want)
		}
	}
}

func TestGlyphFieldChecks(t *testing.T) {
	a := &Field{XYs: plotter.XYs{{X: 1, Y: 1}}, Trends: make([]Trend, 1)}
	b := &Field{XYs: plotter.XYs{{X: 1, Y: 2}}, Trends: make([]Trend, 1)}
	_, err := NewFan()
	if err == nil {
		t.Error("expected error for fan without fields")
	}
	_, err = NewFan(a, b)
	if err == nil {
		t.Error("expected error for fan with mismatched points")
	}
	_, err = NewStar(a, a)
	if err == nil {
		t.Error("expected error for star with two fields")
	}
	_, err = NewStar(a, a, b)
	if err == nil {
		t.Error("expected error for star with mismatched points")
	}
}
