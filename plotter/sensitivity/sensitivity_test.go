// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sensitivity_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"gonum.org/v1/gonum/mat"

	"gonum.org/v1/plot/cmpimg"
	"gonum.org/v1/plot/plotter/sensitivity"
)

func TestLines(t *testing.T) {
	cmpimg.CheckPlotApprox(ExampleLines, t, 0.01, "lines.png")
}

func TestFan(t *testing.T) {
	cmpimg.CheckPlotApprox(ExampleFan, t, 0.01, "fan.png")
}

func TestStar(t *testing.T) {
	cmpimg.CheckPlotApprox(ExampleStar, t, 0.01, "star.png")
}

func TestStreamline(t *testing.T) {
	cmpimg.CheckPlotApprox(ExampleField_Streamline, t, 0.01, "streamline.png")
}

// TestEstimateLinear checks that derivatives are exact and in the units of
// the data for linear relationships.
func TestEstimateLinear(t *testing.T) {
	const tol = 1e-9
	data := mat.NewDense(50, 3, nil)
	for i := range 50 {
		x := float64(i)
		data.SetRow(i, []float64{x, 3 - 200*x, 0.5 * x})
	}
	for _, test := range estimators {
		for _, ref := range []struct {
			col  int
			u, v float64
		}{
			{col: 0, u: 1, v: -200},
			{col: 1, u: -1. / 200, v: 1},
			{col: 2, u: 2, v: -400},
		} {
			f, err := test.est.Estimate(data, 0, 1, ref.col, 2)
			if err != nil {
				t.Errorf("%s: unexpected error: %v", test.name, err)
				continue
			}
			for i, got := range f.Trends {
				if math.Abs(got.U/ref.u-1) > tol || math.Abs(got.V/ref.v-1) > tol {
					t.Errorf("%s: trend %d for reference %d = (%v, %v); want (%v, %v)",
						test.name, i, ref.col, got.U, got.V, ref.u, ref.v)
				}
				if math.Abs(got.Mag-math.Sqrt2) > tol {
					t.Errorf("%s: magnitude %d for reference %d = %v; want √2",
						test.name, i, ref.col, got.Mag)
				}
			}
		}
	}
}

var estimators = []struct {
	name string
	est  sensitivity.Estimator
}{
	{name: "orthogonal", est: sensitivity.Estimator{}},
	{name: "orthogonal_K", est: sensitivity.Estimator{K: 5}},
	{name: "orthogonal_radius", est: sensitivity.Estimator{Radius: 0.5}},
	{name: "vertical", est: sensitivity.Estimator{Regression: sensitivity.Vertical}},
	{name: "vertical_K", est: sensitivity.Estimator{Regression: sensitivity.Vertical, K: 5}},
	{name: "vertical_radius", est: sensitivity.Estimator{Regression: sensitivity.Vertical, Radius: 0.5}},
}

// TestEstimateHidden checks that crossing trends that are separated by a hidden
// variable are resolved only when that variable is included.
func TestEstimateHidden(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 1))
	data := mat.NewDense(400, 3, nil)
	want := make([]float64, 400)
	for i := range want {
		want[i] = float64(1 - 2*(i%2))
		x := 2*rnd.Float64() - 1
		data.SetRow(i, []float64{x, want[i] * x, want[i]})
	}
	est := sensitivity.Estimator{K: 20}
	wrong := func(hidden ...int) int {
		f, err := est.Estimate(data, 0, 1, 0, hidden...)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var n int
		for i, trend := range f.Trends {
			if math.Abs(trend.V-want[i]) > 1e-6 {
				n++
			}
		}
		return n
	}
	if got := wrong(2); got != 0 {
		t.Errorf("number of incorrect trends with hidden variable = %d; want 0", got)
	}
	if got := wrong(); got == 0 {
		t.Error("crossing trends unexpectedly resolved without hidden variable")
	}
}

// TestEstimateVerticalTrend checks that orthogonal regression recovers trends that
// are not functions of x.
func TestEstimateVerticalTrend(t *testing.T) {
	data := mat.NewDense(41, 2, nil)
	for i := range 40 {
		data.SetRow(i, []float64{0, float64(i)})
	}
	data.SetRow(40, []float64{1, 1000}) // Make x vary, away from other points.

	f, err := sensitivity.Estimator{K: 5}.Estimate(data, 0, 1, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, got := range f.Trends[:40] {
		if math.IsInf(got.V, 0) || math.Abs(got.V) < 1e9 {
			t.Errorf("trend %d = (%v, %v); want finite vertical", i, got.U, got.V)
		}
	}

	f, err = sensitivity.Estimator{K: 5, Regression: sensitivity.Vertical}.Estimate(data, 0, 1, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, got := range f.Trends[:40] {
		if got.U != 0 || got.V != 0 || got.Mag != 0 {
			t.Errorf("trend %d = %+v; want no trend", i, got)
		}
	}
}

func TestDensity(t *testing.T) {
	// The points have unit variance in both dimensions.
	data := mat.NewDense(4, 2, []float64{
		-1, -1,
		-1, 1,
		1, -1,
		1, 1,
	})
	for _, test := range []struct {
		est  sensitivity.Estimator
		want float64
	}{
		{est: sensitivity.Estimator{}, want: 3. / 8},
		{est: sensitivity.Estimator{Radius: 4}, want: 3. / 16},
		{est: sensitivity.Estimator{Radius: 4, K: 2}, want: 2. / 4},
	} {
		// Use an asymmetric fit so that there is a trend.
		test.est.Regression = sensitivity.Vertical
		f, err := test.est.Estimate(data, 0, 1, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for i, got := range f.Trends {
			if math.Abs(got.Density-test.want) > 1e-12 {
				t.Errorf("density %d for %+v = %v; want %v", i, test.est, got.Density, test.want)
			}
		}
	}
}

func TestEstimateErrors(t *testing.T) {
	good := mat.NewDense(4, 3, []float64{
		0, 1, 5,
		1, 3, 5,
		2, 2, 5,
		3, 7, 5,
	})
	bad := mat.DenseCopyOf(good)
	bad.Set(1, 1, math.NaN())
	for _, test := range []struct {
		name      string
		est       sensitivity.Estimator
		data      mat.Matrix
		x, y, ref int
		hidden    []int
	}{
		{name: "negative_K", est: sensitivity.Estimator{K: -1}, data: good, y: 1},
		{name: "negative_radius", est: sensitivity.Estimator{Radius: -1}, data: good, y: 1},
		{name: "infinite_radius", est: sensitivity.Estimator{Radius: math.Inf(1)}, data: good, y: 1},
		{name: "underflow", data: scaled(good, 1e-170), y: 1},
		{name: "overflow", data: scaled(good, 1e160), y: 1},
		{name: "regression", est: sensitivity.Estimator{Regression: 2}, data: good, y: 1},
		{name: "too_few", data: good.Slice(0, 2, 0, 3), y: 1},
		{name: "repeated", data: good, y: 1, hidden: []int{1}},
		{name: "constant", data: good, y: 1, hidden: []int{2}},
		{name: "constant_reference", data: good, y: 1, ref: 2},
		{name: "out_of_range", data: good, y: 3},
		{name: "NaN", data: bad, y: 1},
	} {
		_, err := test.est.Estimate(test.data, test.x, test.y, test.ref, test.hidden...)
		if err == nil {
			t.Errorf("%s: expected error", test.name)
		}
	}
	_, err := sensitivity.Estimator{}.EstimateEach(good, 0, 1, 0, 2)
	if err == nil {
		t.Error("expected error for EstimateEach with constant variable")
	}
}

func scaled(m mat.Matrix, f float64) mat.Matrix {
	var s mat.Dense
	s.Scale(f, m)
	return &s
}

// TestEstimateTied checks that rounding error is not interpreted as a trend when
// neighbours have tied values.
func TestEstimateTied(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 1))
	coincident := mat.NewDense(80, 2, nil)
	var x, y float64
	for i := range 80 {
		if i%8 == 0 {
			x, y = rnd.Float64(), rnd.Float64()
		}
		coincident.SetRow(i, []float64{x, y})
	}
	blocks := mat.NewDense(90, 3, nil)
	for i := range 90 {
		blocks.SetRow(i, []float64{rnd.Float64(), rnd.Float64(), 0.1 + 10*float64(i/30)})
	}
	for _, test := range []struct {
		name   string
		data   mat.Matrix
		ref    int
		hidden []int
	}{
		{name: "coincident_points", data: coincident},
		{name: "constant_hidden_reference", data: blocks, ref: 2, hidden: []int{2}},
	} {
		for _, r := range []sensitivity.Regression{sensitivity.Orthogonal, sensitivity.Vertical} {
			for k := 1; k <= 7; k++ {
				// The blocks are more than one standard deviation apart,
				// so neighbourhoods do not include points from others.
				f, err := sensitivity.Estimator{Regression: r, K: k, Radius: 1}.Estimate(test.data, 0, 1, test.ref, test.hidden...)
				if err != nil {
					t.Fatalf("%s: unexpected error: %v", test.name, err)
				}
				for i, got := range f.Trends {
					if got.U != 0 || got.V != 0 || got.Mag != 0 {
						t.Errorf("%s: regression %d with K=%d: trend %d = %+v; want none", test.name, r, k, i, got)
					}
				}
			}
		}
	}
}

// TestStreamlineOscillating checks that long streamlines are not truncated
// and do not turn back at the end of the data.
func TestStreamlineOscillating(t *testing.T) {
	const n = 500
	data := mat.NewDense(n, 2, nil)
	for i := range n {
		x := float64(i) / n
		data.SetRow(i, []float64{x, math.Sin(2 * math.Pi * 4 * x)})
	}
	f, err := sensitivity.Estimator{K: 5}.Estimate(data, 0, 1, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := f.Streamline(0, 0.01)
	if got := s.XYs[len(s.XYs)-1].X; math.Abs(got-1) > 0.02 {
		t.Errorf("streamline ends at x=%v; want 1", got)
	}
}

func TestStreamlinePanic(t *testing.T) {
	f, err := sensitivity.Estimator{}.Estimate(mixture(10), 0, 1, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, step := range []float64{0, -1, math.NaN()} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("expected panic for step=%v", step)
				}
			}()
			f.Streamline(0, step)
		}()
	}
}

func TestStreamlineNear(t *testing.T) {
	// Two parallel lines separated by a hidden variable.
	data := mat.NewDense(100, 3, nil)
	for i := range 100 {
		x := float64(i / 2)
		data.SetRow(i, []float64{x, x, float64(i % 2)})
	}
	f, err := sensitivity.Estimator{K: 10}.Estimate(data, 0, 1, 0, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	s := f.Streamline(50, 0.05)
	near := s.Near(0.1)
	if len(near) != 50 {
		t.Errorf("number of near points = %d; want 50", len(near))
	}
	for _, i := range near {
		if i%2 != 0 {
			t.Errorf("point %d is on the wrong line", i)
		}
	}
	for i, p := range s.XYs {
		if math.Abs(p.X-p.Y) > 1e-9 {
			t.Errorf("streamline point %d = %v; want on y=x", i, p)
		}
		if i != 0 && p.X <= s.XYs[i-1].X {
			t.Errorf("streamline doubles back at point %d", i)
		}
	}
}

// TestStreamlineCircular checks that streamlines around closed paths terminate.
func TestStreamlineCircular(t *testing.T) {
	data := mat.NewDense(100, 2, nil)
	for i := range 100 {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / 100)
		data.SetRow(i, []float64{cos, sin})
	}
	f, err := sensitivity.Estimator{K: 6}.Estimate(data, 0, 1, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i := range f.XYs {
		s := f.Streamline(i, 0.05)
		// The standard deviation of each variable is 1/√2, so
		// the scaled circumference is 2√2π.
		if n := len(s.XYs); float64(n)*0.05 < 2*math.Sqrt2*math.Pi {
			t.Errorf("streamline from %d does not complete circle: %d points", i, n)
		}
		for _, p := range s.XYs {
			if r := math.Hypot(p.X, p.Y); math.Abs(r-1) > 0.05 {
				t.Errorf("streamline from %d leaves circle: radius = %v", i, r)
				break
			}
		}
	}
}

// TestStreamlineUnrelated checks that streamlines are not diverted by a hidden
// variable that is independent of the plotted variables, wherever they start.
func TestStreamlineUnrelated(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 1))
	data := mat.NewDense(200, 3, nil)
	for i := range 200 {
		x := rnd.Float64()
		data.SetRow(i, []float64{x, x, rnd.Float64()})
	}
	f, err := sensitivity.Estimator{K: 20}.Estimate(data, 0, 1, 0, 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i := range f.XYs {
		s := f.Streamline(i, 0.05)
		first, last := s.XYs[0].X, s.XYs[len(s.XYs)-1].X
		if first > 0.05 || last < 0.95 {
			t.Errorf("streamline from %d covers x in [%v, %v]; want [0, 1]", i, first, last)
		}
	}
}

// TestStreamlineAccuracy checks that streamlines remain close to the curve that
// they start on when neighborhoods are large enough to smooth its bends.
func TestStreamlineAccuracy(t *testing.T) {
	const x, y, z = 0, 1, 2
	data := mixture(1500)
	f, err := sensitivity.Estimator{K: 20}.Estimate(data, x, y, x, z)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var sum, n float64
	var complete int
	for i := range 20 {
		w := data.At(i, z)
		s := f.Streamline(i, 0.05)
		if s.XYs[0].X < 0.1 && s.XYs[len(s.XYs)-1].X > 0.9 {
			complete++
		}
		for _, p := range s.XYs {
			d := p.Y - ((1-w)*math.Sin(2*math.Pi*p.X) + w*(2*p.X-1))
			sum += d * d
			n++
		}
	}
	if got := math.Sqrt(sum / n); got > 0.08 {
		t.Errorf("root mean square error = %v; want at most 0.08", got)
	}
	// Some paths follow poorly resolved trends out of the plot.
	if complete < 15 {
		t.Errorf("number of complete streamlines = %d; want at least 15 of 20", complete)
	}
}

// TestStreamlineSpacing checks that streamlines are not ended by irregular
// spacing, repeated observations or gaps in the data.
func TestStreamlineSpacing(t *testing.T) {
	const n = 200
	for _, k := range []int{3, 5, 10} {
		rnd := rand.New(rand.NewPCG(1, 1))
		random := make([]float64, n)
		repeated := make([]float64, n)
		clusters := make([]float64, n)
		for i := range n {
			random[i] = rnd.Float64()
			repeated[i] = random[i-i%k]
			clusters[i] = 0.4*rnd.Float64() + 0.6*float64(i%2)
		}
		for _, test := range []struct {
			name string
			x    []float64
		}{
			{name: "random", x: random},
			{name: "repeated", x: repeated},
			{name: "clusters", x: clusters},
		} {
			data := mat.NewDense(n, 2, nil)
			for i, x := range test.x {
				data.SetRow(i, []float64{x, x})
			}
			f, err := sensitivity.Estimator{K: k}.Estimate(data, 0, 1, 0)
			if err != nil {
				t.Errorf("%s: unexpected error: %v", test.name, err)
				continue
			}
			for i := range 20 {
				s := f.Streamline(i, 0.05)
				if got := s.XYs[len(s.XYs)-1].X - s.XYs[0].X; got < 0.9 {
					t.Errorf("%s: streamline from %d with K=%d covers %v; want at least 0.9", test.name, i, k, got)
				}
			}
		}
	}
}

// TestStreamlineClosed checks that streamlines on noisy closed trends end after
// one circuit, including when they do not return to their start.
func TestStreamlineClosed(t *testing.T) {
	const step = 0.05
	for _, noise := range []float64{0, 0.01, 0.03, 0.1} {
		rnd := rand.New(rand.NewPCG(1, 1))
		data := mat.NewDense(200, 2, nil)
		for i := range 200 {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / 200)
			r := 1 + noise*rnd.NormFloat64()
			data.SetRow(i, []float64{r * cos, r * sin})
		}
		f, err := sensitivity.Estimator{K: 20}.Estimate(data, 0, 1, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// The path makes a circuit in each direction. The
		// scaled circumference is approximately 2√2π.
		circuits := 2 * 2 * math.Sqrt2 * math.Pi / step
		for i := range 20 {
			got := float64(len(f.Streamline(i*10, step).XYs))
			if got < 0.9*circuits || 1.2*circuits < got {
				t.Errorf("streamline from %d with noise=%v has %v points; want about %.0f", i*10, noise, got, circuits)
			}
		}
	}
}
