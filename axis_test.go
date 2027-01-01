// Copyright ©2015 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package plot

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"gonum.org/v1/plot/cmpimg"
	"gonum.org/v1/plot/vg"
)

var axisSmallTickTests = []struct {
	min, max   float64
	wantValues []float64
	wantLabels []string
}{
	{
		min:        -1.9846500878911073,
		max:        0.4370974820125605,
		wantValues: []float64{-1.75, -0.75, 0.25},
		wantLabels: []string{"-1.75", "-0.75", "0.25"},
	},
	{
		min:        -1.985e15,
		max:        0.4371e15,
		wantValues: []float64{-1.75e15, -7.5e14, 2.5e14},
		wantLabels: []string{"-1.75e+15", "-7.5e+14", "2.5e+14"},
	},
	{
		min:        -1.985e-15,
		max:        0.4371e-15,
		wantValues: []float64{-1.985e-15, -7.739500000000001e-16, 4.3709999999999994e-16},
		wantLabels: []string{"-1.985e-15", "-7.7395e-16", "4.371e-16"},
	},
	{
		min:        math.MaxFloat64 / 4,
		max:        math.MaxFloat64 / 3,
		wantValues: []float64{4.4942328371557893e+307, 5.243271643348421e+307, 5.992310449541053e+307},
		wantLabels: []string{"4e+307", "5e+307", "6e+307"},
	},
	{
		min:        0.00010,
		max:        0.00015,
		wantValues: []float64{0.0001, 0.00012, 0.00014000000000000001},
		wantLabels: []string{"0.0001", "0.00012", "0.00014"},
	},
	{
		min:        555.6545,
		max:        21800.9875,
		wantValues: []float64{4000, 12000, 20000},
		wantLabels: []string{"4000", "12000", "20000"},
	},
	{
		min:        555.6545,
		max:        27800.9875,
		wantValues: []float64{5000, 15000, 25000},
		wantLabels: []string{"5000", "15000", "25000"},
	},
	{
		min:        55.6545,
		max:        1555.9875,
		wantValues: []float64{300, 900, 1500},
		wantLabels: []string{"300", "900", "1500"},
	},
	{
		min:        3.096916 - 0.125,
		max:        3.096916 + 0.125,
		wantValues: []float64{3, 3.1, 3.2},
		wantLabels: []string{"3.0", "3.1", "3.2"},
	},
}

func TestAxisSmallTick(t *testing.T) {
	d := DefaultTicks{}
	for i, test := range axisSmallTickTests {
		ticks := d.Ticks(test.min, test.max)
		gotLabels := labelsOf(ticks)
		gotValues := valuesOf(ticks)
		if !reflect.DeepEqual(gotValues, test.wantValues) {
			t.Errorf("tick values mismatch %d:\ngot: %v\nwant:%v", i, gotValues, test.wantValues)
		}
		if !reflect.DeepEqual(gotLabels, test.wantLabels) {
			t.Errorf("tick labels mismatch %d:\ngot: %q\nwant:%q", i, gotLabels, test.wantLabels)
		}
	}
}

func valuesOf(ticks []Tick) []float64 {
	var values []float64
	for _, t := range ticks {
		if t.Label != "" {
			values = append(values, t.Value)
		}
	}
	return values
}

func labelsOf(ticks []Tick) []string {
	var labels []string
	for _, t := range ticks {
		if t.Label != "" {
			labels = append(labels, t.Label)
		}
	}
	return labels
}

func TestLogTicksLabels(t *testing.T) {
	for _, test := range []struct {
		min, max float64
		prec     int
		want     []string
	}{
		// Y range from issue #747, rounded to two decimal places.
		{1.83, 5.88, 0, []string{"2", "3", "4", "5"}},
		{0.183, 0.588, 0, []string{"0.2", "0.3", "0.4", "0.5"}},
		{0.2, 0.3, -1, []string{"0.2", "0.3"}},
		{1.83e-300, 5.88e-300, 0, []string{"2e-300", "3e-300", "4e-300", "5e-300"}},
		// A range between adjacent minor ticks.
		{1.21, 1.29, 0, []string{"1.21", "1.29"}},
		{1.213, 1.286, 3, []string{"1.21", "1.29"}},
		// A visible power of ten keeps the usual major ticks.
		{0.1, 0.85, 0, []string{"0.1"}},
		{0.0001, 0.00085, 0, []string{"0.0001"}},
		{1e30, 8.5e30, 0, []string{"1e+30"}},
		// The logarithm can round across a power of ten in either direction.
		{1e-29, 3e-29, 0, []string{"1e-29"}},
		{math.Nextafter(1e15, math.Inf(1)), 3e15, 0, []string{"2e+15", "3e+15"}},
		{0.09999999999999998, 0.09999999999999999, 0, []string{"0.09999999999999998", "0.09999999999999999"}},
		{1.2e37, 1e38, 0, []string{"1e+38"}},
		{1, 5.88, 0, []string{"1"}},
		{1.83, 10, -1, []string{"10"}},
		{1, 100, -1, []string{"1", "10", "100"}},
	} {
		ticks := LogTicks{Prec: test.prec}.Ticks(test.min, test.max)
		var got []string
		for _, tick := range ticks {
			if test.min <= tick.Value && tick.Value <= test.max && !tick.IsMinor() {
				got = append(got, tick.Label)
			}
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("visible labels for [%g, %g]: got %q, want %q", test.min, test.max, got, test.want)
		}
	}
}

func TestLogTicksAutoRescale(t *testing.T) {
	for _, test := range []struct {
		min, max, wantMin, wantMax float64
	}{
		{1.83, 5.88, 1, 10},
		{0.183, 0.588, 0.183, 1},
		{0.1, 0.85, 0.1, 1},
		{0.0001, 0.00085, 0.0001, 0.001},
	} {
		a := Axis{Min: test.min, Max: test.max, AutoRescale: true}
		a.Tick.Marker = LogTicks{}
		a.sanitizeRange()
		if a.Min != test.wantMin || a.Max != test.wantMax {
			t.Errorf("got range [%g, %g], want [%g, %g]", a.Min, a.Max, test.wantMin, test.wantMax)
		}
	}
}

func TestTickerFunc_Ticks(t *testing.T) {
	type args struct {
		min float64
		max float64
	}
	tests := []struct {
		name string
		args args
		want []Tick
		f    TickerFunc
	}{
		{
			name: "return exactly the same ticks as the function passed to TickerFunc",
			args: args{0, 3},
			want: []Tick{{1, "a"}, {2, "b"}},
			f: func(min, max float64) []Tick {
				return []Tick{{1, "a"}, {2, "b"}}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.f.Ticks(tt.args.min, tt.args.max); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("TickerFunc.Ticks() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInvertedScale_Normalize(t *testing.T) {
	inverter := InvertedScale{Normalizer: LinearScale{}}
	if got := inverter.Normalize(0, 1, 1); got != 0.0 {
		t.Errorf("Expected a normalization inversion %f->%f not %f", 1.0, 0.0, got)
	}
	if got := inverter.Normalize(0, 1, .5); got != 0.5 {
		t.Errorf("Expected a normalization inversion %f->%f not %f", 0.5, 0.5, got)
	}
	if got := inverter.Normalize(0, 1, 0); got != 1.0 {
		t.Errorf("Expected a normalization inversion %f->%f not %f", 0.0, 1.0, got)
	}
}

func TestAxisPadding(t *testing.T) {
	for _, padding := range []int{0, 5, 10} {
		t.Run(fmt.Sprintf("padding-%d", padding), func(t *testing.T) {
			cmpimg.CheckPlot(func() {
				p := New()
				p.Title.Text = fmt.Sprintf("padding=%d", padding)
				p.X.Label.Text = "X-Axis"
				p.X.Label.Padding = vg.Points(float64(padding))
				p.Y.Label.Text = "Y-Axis"
				p.Y.Label.Padding = vg.Points(float64(padding))

				const size = 5 * vg.Centimeter
				err := p.Save(size, size, fmt.Sprintf("testdata/axis_padding_%02d.png", padding))
				if err != nil {
					t.Fatalf("error: %+v", err)
				}
			}, t, fmt.Sprintf("axis_padding_%02d.png", padding))
		})
	}
}
