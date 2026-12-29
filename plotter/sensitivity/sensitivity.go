// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sensitivity implements flow-based and generalized sensitivity
// scatterplots.
//
// A sensitivity scatterplot adds the local trend of the data to each point
// of a scatterplot. The trend at a point is found by regression over the
// point's neighbors. When neighbors are found using only the two plotted
// variables the result is a flow-based scatterplot. When neighbors are found
// in a space that includes other, hidden, variables the result is a generalized
// sensitivity scatterplot, which can show trends that overlap in the plotted
// projection but are separate in the larger space.
//
// An Estimator calculates sensitivities, giving a Field. Fields are rendered by
// Lines, which shows the direction of the trend in a single Field, and by Fan
// and Star which respectively show the directions and magnitudes of trends in a
// collection of Fields. A Field is a plotter.XYer, so the points themselves can
// be rendered with a plotter.Scatter.
//
// The methods are described in
//   - Chan, Correa and Ma, "Flow-based Scatterplots for Sensitivity Analysis",
//     IEEE VAST 2010, and
//   - Chan, Correa and Ma, "The Generalized Sensitivity Scatterplot",
//     IEEE Transactions on Visualization and Computer Graphics.
package sensitivity // import "gonum.org/v1/plot/plotter/sensitivity"

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"gonum.org/v1/gonum/mat"
	"gonum.org/v1/plot/plotter"
)

// Regression is a method for fitting local trends.
type Regression int

const (
	// Orthogonal minimizes the distance perpendicular to the trend line.
	// It treats the variables symmetrically, so it can represent trends
	// that are not functions of the reference variable.
	Orthogonal Regression = iota

	// Vertical minimizes the distance along the dependent variable for a
	// trend line passing through the point being examined.
	Vertical
)

// Estimator estimates local sensitivities. The zero value uses orthogonal
// regression over all points.
//
// Variables are scaled to have unit variance before distances are calculated
// and regressions are performed. In all cases, the contribution of a neighbor
// at a scaled distance d is weighted by exp(-d²).
type Estimator struct {
	// Regression is the method used to fit local trends.
	Regression Regression

	// K is the maximum number of nearest neighbors to include in a
	// neighborhood. If K is zero, the number is not limited.
	K int

	// Radius is the distance, in standard deviations, within which points
	// are included in a neighborhood. If Radius is zero, the distance is
	// not limited.
	Radius float64
}

// EstimateEach returns a Field for each of the hidden variables, z, estimated in
// the space of x, y and z. The result is suitable for use with NewFan and NewStar.
// See Estimate for details of the parameters.
func (e Estimator) EstimateEach(data Table, x, y, ref int, hidden ...int) ([]*Field, error) {
	fields := make([]*Field, len(hidden))
	for i, z := range hidden {
		var err error
		fields[i], err = e.Estimate(data, x, y, ref, z)
		if err != nil {
			return nil, err
		}
	}
	return fields, nil
}

// Estimate returns the sensitivities of the variables in columns x and y of data
// to the variable in column ref. Usually ref will be x, giving the trend of y with
// respect to x.
//
// Neighborhoods are found in the space of x, y and the hidden variables. If there
// are no hidden variables, the result describes a flow-based scatterplot.
//
// The time taken by Estimate is at least quadratic in the number of observations.
func (e Estimator) Estimate(data Table, x, y, ref int, hidden ...int) (*Field, error) {
	if e.Regression != Orthogonal && e.Regression != Vertical {
		return nil, fmt.Errorf("sensitivity: unknown regression: %d", e.Regression)
	}
	if e.K < 0 {
		return nil, fmt.Errorf("sensitivity: negative neighbor count: %d", e.K)
	}
	if e.Radius < 0 || math.IsNaN(e.Radius) || math.IsInf(e.Radius, 1) {
		return nil, fmt.Errorf("sensitivity: invalid radius: %v", e.Radius)
	}
	rows, _ := data.Dims()
	if rows < 3 {
		return nil, errors.New("sensitivity: too few observations")
	}

	cols := append([]int{x, y}, hidden...)
	vars := make([]variable, len(cols))
	for i, c := range cols {
		if slices.Contains(cols[:i], c) {
			return nil, fmt.Errorf("sensitivity: repeated variable: column %d", c)
		}
		var err error
		vars[i], err = newVariable(data, c)
		if err != nil {
			return nil, err
		}
	}
	refVar, err := newVariable(data, ref)
	if err != nil {
		return nil, err
	}

	f := &Field{
		XYs:      make(plotter.XYs, rows),
		Trends:   make([]Trend, rows),
		est:      e,
		points:   make([][]float64, rows),
		tangents: make([][]float64, rows),
		mean:     plotter.XY{X: vars[0].mean, Y: vars[1].mean},
		scale:    plotter.XY{X: vars[0].scale, Y: vars[1].scale},
	}
	for i := range f.points {
		f.XYs[i] = plotter.XY{X: data.At(i, x), Y: data.At(i, y)}
		p := make([]float64, len(vars))
		for j, v := range vars {
			p[j] = v.values[i]
		}
		f.points[i] = p
	}
	for i, p := range f.points {
		neighborhood := e.neighbors(f.points, p, i)
		f.Trends[i].Density = e.density(neighborhood, len(cols))
		dx, okX := 1.0, true
		if ref != x {
			dx, okX = e.slope(refVar, vars[0], ref == y, neighborhood, i)
		}
		dy, okY := 1.0, true
		if ref != y {
			dy, okY = e.slope(refVar, vars[1], ref == x, neighborhood, i)
		}
		if !okX || !okY {
			continue
		}
		f.Trends[i].U = dx * vars[0].scale / refVar.scale
		f.Trends[i].V = dy * vars[1].scale / refVar.scale
		f.Trends[i].Mag = math.Hypot(dx, dy)
		f.tangents[i] = tangent(f.points, neighborhood, dx, dy)
	}
	return f, nil
}

// neighbors returns the neighborhood of p in points, omitting the point with
// index self. Weights are relative to the weight of the nearest neighbor so that
// they do not all underflow when p is remote.
func (e Estimator) neighbors(points [][]float64, p []float64, self int) []neighbor {
	neighborhood := make([]neighbor, 0, len(points))
	nearest := math.Inf(1)
	for i, q := range points {
		if i == self {
			continue
		}
		var d float64
		for j := range p {
			d += (p[j] - q[j]) * (p[j] - q[j])
		}
		if e.Radius != 0 && d >= e.Radius*e.Radius {
			continue
		}
		nearest = min(nearest, d)
		neighborhood = append(neighborhood, neighbor{index: i, sqDist: d})
	}
	if e.K != 0 && e.K < len(neighborhood) {
		slices.SortFunc(neighborhood, func(a, b neighbor) int {
			return cmp.Or(cmp.Compare(a.sqDist, b.sqDist), cmp.Compare(a.index, b.index))
		})
		neighborhood = neighborhood[:e.K]
	}
	for i := range neighborhood {
		neighborhood[i].weight = math.Exp(nearest - neighborhood[i].sqDist)
	}
	return neighborhood
}

// density returns an estimate of the density of points in a neighborhood
// in a space with the given number of dimensions.
func (e Estimator) density(neighborhood []neighbor, dims int) float64 {
	r := e.Radius
	if r == 0 || len(neighborhood) == e.K {
		var d float64
		for _, n := range neighborhood {
			d = max(d, n.sqDist)
		}
		r = math.Sqrt(d)
	}
	return float64(len(neighborhood)) / math.Pow(r, float64(dims))
}

// slope returns the slope of v with respect to ref at the point with index i. It
// returns false if there is no defined slope. The plotted parameter indicates that
// ref is one of the plotted variables.
func (e Estimator) slope(ref, v variable, plotted bool, neighborhood []neighbor, i int) (slope float64, ok bool) {
	if e.Regression == Vertical {
		return verticalSlope(ref.values, v.values, neighborhood, i)
	}
	// If the reference is not plotted and does not vary there is
	// no information about the direction of the trend in the plot.
	return orthogonalSlope(ref.values, v.values, neighborhood, plotted)
}

// verticalSlope returns the slope of the weighted least squares fit of y to x over
// the neighborhood, for a line passing through the point with index i.
func verticalSlope(x, y []float64, neighborhood []neighbor, i int) (slope float64, ok bool) {
	var sxx, sxy float64
	for _, n := range neighborhood {
		dx := x[n.index] - x[i]
		dy := y[n.index] - y[i]
		sxx += n.weight * dx * dx
		sxy += n.weight * dx * dy
	}
	if sxx == 0 {
		return 0, false
	}
	return sxy / sxx, true
}

// orthogonalSlope returns the slope of the weighted total least squares fit of y to x
// over the neighborhood. If allowVertical is false, there is no slope when x is constant.
func orthogonalSlope(x, y []float64, neighborhood []neighbor, allowVertical bool) (slope float64, ok bool) {
	if len(neighborhood) == 0 {
		return 0, false
	}
	// Work relative to a neighbor so that tied values have exactly
	// zero variance, rather than rounding error from the mean.
	x0 := x[neighborhood[0].index]
	y0 := y[neighborhood[0].index]
	var sw, mx, my float64
	for _, n := range neighborhood {
		sw += n.weight
		mx += n.weight * (x[n.index] - x0)
		my += n.weight * (y[n.index] - y0)
	}
	mx /= sw
	my /= sw
	var sxx, syy, sxy float64
	for _, n := range neighborhood {
		dx := x[n.index] - x0 - mx
		dy := y[n.index] - y0 - my
		sxx += n.weight * dx * dx
		syy += n.weight * dy * dy
		sxy += n.weight * dx * dy
	}
	if sxy == 0 && sxx == syy {
		return 0, false
	}
	if sxx == 0 && !allowVertical {
		return 0, false
	}
	// Chan et al. give the slope as a root of β²+Cβ-1. The root that minimizes
	// the residual is the slope of the major axis of the local covariance.
	// The tangent is finite since π/2 is not exactly representable.
	return math.Tan(math.Atan2(2*sxy, sxx-syy) / 2), true
}

// tangent returns the unit vector in the direction of the trend, given its slopes
// in the first two dimensions, the plotted variables. The remaining elements are the
// least squares slopes of the hidden variables with respect to position along the plotted
// trend. Orthogonal regression is not used for these since its slope is arbitrary, and
// often large, when a hidden variable is not related to the plotted variables.
// It returns nil if both slopes are zero.
func tangent(points [][]float64, neighborhood []neighbor, dx, dy float64) []float64 {
	mag := math.Hypot(dx, dy)
	if mag == 0 {
		return nil
	}
	t := make([]float64, len(points[0]))
	t[0] = dx / mag
	t[1] = dy / mag

	// Work relative to a neighbor for the reason given in orthogonalSlope.
	origin := points[neighborhood[0].index]
	var sw float64
	mean := make([]float64, len(t))
	for _, n := range neighborhood {
		sw += n.weight
		for j, v := range points[n.index] {
			mean[j] += n.weight * (v - origin[j])
		}
	}
	for j := range mean {
		mean[j] /= sw
	}
	var spp float64
	for _, n := range neighborhood {
		q := points[n.index]
		pos := (q[0]-origin[0]-mean[0])*t[0] + (q[1]-origin[1]-mean[1])*t[1]
		spp += n.weight * pos * pos
		for j := 2; j < len(t); j++ {
			t[j] += n.weight * pos * (q[j] - origin[j] - mean[j])
		}
	}
	if spp != 0 {
		for j := 2; j < len(t); j++ {
			t[j] /= spp
		}
	}
	normalize(t) // The plotted elements ensure that t has a direction.
	return t
}

// Table is a table of observations. Rows are observations and columns are
// variables. Table is satisfied by the Gonum mat.Matrix types.
type Table interface {
	// Dims returns the number of rows and columns in the table.
	Dims() (r, c int)

	// At returns the value of variable j in observation i.
	At(i, j int) float64
}

// Field is a set of points and their sensitivities.
type Field struct {
	// XYs holds the locations of the points.
	plotter.XYs

	// Trends holds the sensitivity at each of the points.
	Trends []Trend

	est Estimator

	// points holds the scaled observations. The first two
	// elements of each point are the x and y values.
	points [][]float64
	// tangents holds the unit vectors in the direction of
	// the trend for each element of points. It is nil for
	// points without a trend.
	tangents [][]float64

	// mean and scale map scaled points to the plotted data.
	mean, scale plotter.XY
}

// Streamline returns the path that follows the trend forwards and backwards
// from the point with index i. The path is found in the complete space used to
// estimate f, including hidden variables. It passes through the starting point
// and is drawn towards the local mean of the data as it moves away.
//
// The path ends when, in the plot, it is further from the data than the largest
// gap in the data, when it is more than 5% beyond the range of the plotted data, or when
// it rejoins itself. The largest gap is the greatest distance that must be
// crossed to connect all the observations in the complete space, so paths cross gaps but may go beyond
// the end of a trend if there are outliers. The step parameter is the distance between points on the path in
// standard deviations. A value around 0.05 is usually suitable, but it must
// be small compared to bends in the trend.
//
// Streamlines follow smoothed trends, so they may cut across bends that are
// not large compared to the neighborhoods used to estimate f.
//
// Streamline will panic if step is not positive.
func (f *Field) Streamline(i int, step float64) *Streamline {
	if !(step > 0) { // Catch NaN too.
		panic("sensitivity: invalid step")
	}

	s := &Streamline{field: f, path: [][]float64{f.points[i]}}
	if f.tangents[i] != nil {
		back := slices.Clone(f.tangents[i])
		for j := range back {
			back[j] = -back[j]
		}
		gap := largestGap(f.points)
		s.path = f.follow(f.points[i], back, step, gap)
		slices.Reverse(s.path)
		s.path = append(s.path, f.points[i])
		s.path = append(s.path, f.follow(f.points[i], f.tangents[i], step, gap)...)
	}

	s.XYs = make(plotter.XYs, len(s.path))
	for j, p := range s.path {
		s.XYs[j] = plotter.XY{
			X: f.mean.X + p[0]*f.scale.X,
			Y: f.mean.Y + p[1]*f.scale.Y,
		}
	}
	return s
}

// largestGap returns the length of the longest edge in the minimum spanning
// tree of points.
func largestGap(points [][]float64) float64 {
	// Use Prim's algorithm. Elements of dist are the squared distances to the
	// tree, or -1 for points that are in the tree.
	dist := make([]float64, len(points))
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	var (
		gap  float64
		next int
	)
	for range points {
		curr := next
		dist[curr] = -1
		nearest := math.Inf(1)
		for i, q := range points {
			if dist[i] < 0 {
				continue
			}
			var d float64
			for j, v := range points[curr] {
				d += (q[j] - v) * (q[j] - v)
			}
			dist[i] = min(dist[i], d)
			if dist[i] < nearest {
				nearest = dist[i]
				next = i
			}
		}
		if !math.IsInf(nearest, 1) {
			gap = max(gap, nearest)
		}
	}
	return math.Sqrt(gap)
}

// follow returns the path from, but not including, p that starts in the
// direction dir. The path ends when it is further than gap from the data
// in the plotted variables.
func (f *Field) follow(p, dir []float64, step, gap float64) [][]float64 {
	// Allow paths to go slightly beyond the data so that
	// they are able to follow trends around its edges.
	const margin = 0.05
	xmin, xmax, ymin, ymax := f.bounds()
	dx := margin * (xmax - xmin)
	dy := margin * (ymax - ymin)
	inBounds := func(p []float64) bool {
		return xmin-dx <= p[0] && p[0] <= xmax+dx && ymin-dy <= p[1] && p[1] <= ymax+dy
	}
	// A path is always able to move a step away from the data.
	gap = max(gap, step)

	// Paths end when they rejoin themselves, but limit the length in case
	// that is not detected. This allows trends with many oscillations.
	limit := int(math.Ceil(50 * (xmax - xmin + ymax - ymin) / step))
	path := [][]float64{p}
	dirs := [][]float64{dir}
	for range limit {
		// Use the midpoint method.
		var (
			vel []float64
			ok  bool
		)
		dir, vel, ok = f.velocityAt(p, dir, step, gap)
		if !ok {
			break
		}
		dir, vel, ok = f.velocityAt(advance(p, vel, step/2), dir, step, gap)
		if !ok {
			break
		}
		p = advance(p, vel, step)
		if !inBounds(p) || rejoins(path, dirs, p, dir, step) {
			break
		}
		path = append(path, p)
		dirs = append(dirs, dir)
	}
	return path[1:]
}

// bounds returns the range of the scaled plotted variables.
func (f *Field) bounds() (xmin, xmax, ymin, ymax float64) {
	xmin, xmax = math.Inf(1), math.Inf(-1)
	ymin, ymax = math.Inf(1), math.Inf(-1)
	for _, p := range f.points {
		xmin, xmax = min(xmin, p[0]), max(xmax, p[0])
		ymin, ymax = min(ymin, p[1]), max(ymax, p[1])
	}
	return xmin, xmax, ymin, ymax
}

// velocityAt returns the interpolated unit tangent at p, and the unit velocity
// of a streamline there. The velocity is the tangent with the addition of a pull
// towards the data, without which errors in the tangents would accumulate along
// the streamline. It returns false if there is no trend at p or p is further than
// gap from the data in the plotted variables.
func (f *Field) velocityAt(p, dir []float64, step, gap float64) (tangent, velocity []float64, ok bool) {
	neighborhood := f.est.neighbors(f.points, p, -1)
	// Only consider the plotted variables since sparse data may
	// have holes in the hidden variables that are not gaps in the plot.
	nearest := math.Inf(1)
	for _, n := range neighborhood {
		q := f.points[n.index]
		nearest = min(nearest, math.Hypot(q[0]-p[0], q[1]-p[1]))
	}
	if nearest > gap {
		return nil, nil, false
	}
	tangent, ok = f.tangentAt(neighborhood, dir)
	if !ok {
		return nil, nil, false
	}
	velocity = slices.Clone(tangent)
	x, y := f.pull(neighborhood, p, tangent, step)
	velocity[0] += x
	velocity[1] += y
	return tangent, velocity, normalize(velocity)
}

// tangentAt returns the unit tangent interpolated over the neighborhood. Trends do
// not distinguish forwards from backwards, so dir is used to orient them.
func (f *Field) tangentAt(neighborhood []neighbor, dir []float64) (tangent []float64, ok bool) {
	tangent = make([]float64, len(dir))
	for _, n := range neighborhood {
		t := f.tangents[n.index]
		if t == nil {
			continue
		}
		var dot float64
		for j := range t {
			dot += t[j] * dir[j]
		}
		w := math.Copysign(n.weight, dot)
		for j := range t {
			tangent[j] += w * t[j]
		}
	}
	return tangent, normalize(tangent)
}

// pull returns the velocity in the plotted variables, perpendicular to the tangent,
// that draws p towards the data. It acts over a distance similar to the size of the
// neighborhood, but no less than step. There is no pull if the tangent does not have
// a direction in the plot or all neighbors are at p.
//
// The distance to the data is the prediction at p of a linear fit to the neighborhood.
// Fitting the hidden variables avoids treating a difference in their values as a
// displacement. There is no pull in the hidden variables themselves since that would
// move p towards their local mean, and so onto a different trend.
func (f *Field) pull(neighborhood []neighbor, p, tangent []float64, step float64) (x, y float64) {
	mag := math.Hypot(tangent[0], tangent[1])
	if mag == 0 {
		return 0, 0
	}
	tx, ty := tangent[0]/mag, tangent[1]/mag

	// The rows of vars are the distances from p along the tangent and
	// in the hidden variables. The elements of perp are the distances
	// perpendicular to the tangent.
	cols := len(p) - 1
	vars := mat.NewDense(len(neighborhood), cols, nil)
	perp := make([]float64, len(neighborhood))
	mean := mat.NewVecDense(cols, nil)
	var sw, ss, meanPerp float64
	for i, n := range neighborhood {
		q := f.points[n.index]
		dx, dy := q[0]-p[0], q[1]-p[1]
		row := vars.RawRowView(i)
		row[0] = dx*tx + dy*ty
		for j := range row[1:] {
			row[j+1] = q[j+2] - p[j+2]
		}
		perp[i] = dy*tx - dx*ty

		sw += n.weight
		ss += n.weight * n.sqDist
		meanPerp += n.weight * perp[i]
		mean.AddScaledVec(mean, n.weight, vars.RowView(i))
	}
	if ss == 0 {
		return 0, 0
	}
	meanPerp /= sw
	mean.ScaleVec(1/sw, mean)

	// Regularize the fit so that there is a solution when there are few
	// neighbors or a variable is constant in the neighborhood. The value
	// is small enough to have little effect on well determined fits.
	const ridge = 1e-2
	cov := mat.NewSymDense(cols, nil)
	for j := range cols {
		cov.SetSym(j, j, ridge*ss)
	}
	rhs := mat.NewVecDense(cols, nil)
	var v mat.VecDense
	for i, n := range neighborhood {
		v.SubVec(vars.RowView(i), mean)
		cov.SymRankOne(cov, n.weight, &v)
		rhs.AddScaledVec(rhs, n.weight*(perp[i]-meanPerp), &v)
	}
	dist := meanPerp
	var (
		chol   mat.Cholesky
		slopes mat.VecDense
	)
	if chol.Factorize(cov) && chol.SolveVecTo(&slopes, rhs) == nil {
		dist -= mat.Dot(&slopes, mean)
	}
	dist /= max(math.Sqrt(ss/sw), step)
	return -dist * ty, dist * tx
}

// normalize scales v to unit length. It returns false if v has no direction.
func normalize(v []float64) bool {
	var n float64
	for _, e := range v {
		n = math.Hypot(n, e)
	}
	if n == 0 {
		return false
	}
	for i := range v {
		v[i] /= n
	}
	return true
}

// advance returns the point a distance d from p in the direction dir.
func advance(p, dir []float64, d float64) []float64 {
	q := make([]float64, len(p))
	for i := range p {
		q[i] = p[i] + d*dir[i]
	}
	return q
}

// rejoins returns whether p, with the direction dir, continues along an earlier part
// of the path, in either direction. Paths may cross themselves at an angle.
func rejoins(path, dirs [][]float64, p, dir []float64, step float64) bool {
	const (
		recent   = 10  // recent is the number of points that are near p because they lead to it.
		parallel = 0.9 // parallel is the cosine of the angle below which directions agree.
	)
	for i := range len(path) - recent {
		var sqDist, dot float64
		for j, v := range path[i] {
			sqDist += (p[j] - v) * (p[j] - v)
			dot += dir[j] * dirs[i][j]
		}
		if sqDist < step*step && math.Abs(dot) > parallel {
			return true
		}
	}
	return false
}

// Streamline is a path following the trends in a Field. It is a plotter.XYer,
// so it can be rendered by a plotter.Line.
type Streamline struct {
	// XYs is the projection of the path onto the plotted variables.
	plotter.XYs

	field *Field
	path  [][]float64
}

// Near returns the indices of points in the Field that are closer than dist to the
// streamline. Distances are in standard deviations and are measured in the complete
// space used to estimate the Field, including hidden variables.
func (s *Streamline) Near(dist float64) []int {
	var near []int
	for i, p := range s.field.points {
		if s.distance(p) < dist {
			near = append(near, i)
		}
	}
	return near
}

// distance returns the distance from p to the path.
func (s *Streamline) distance(p []float64) float64 {
	if len(s.path) == 1 {
		return segmentDistance(p, s.path[0], s.path[0])
	}
	d := math.Inf(1)
	for i, b := range s.path[1:] {
		d = min(d, segmentDistance(p, s.path[i], b))
	}
	return d
}

// segmentDistance returns the distance from p to the line segment between a and b.
func segmentDistance(p, a, b []float64) float64 {
	var dot, length float64
	for i := range p {
		dot += (p[i] - a[i]) * (b[i] - a[i])
		length += (b[i] - a[i]) * (b[i] - a[i])
	}
	var t float64
	if length != 0 {
		t = min(max(dot/length, 0), 1)
	}
	var d float64
	for i := range p {
		d = math.Hypot(d, p[i]-(a[i]+t*(b[i]-a[i])))
	}
	return d
}

// Trend is the local sensitivity at a point.
type Trend struct {
	// U and V are the partial derivatives of x and y with respect
	// to the reference variable, in the units of the data. U and V
	// are both zero if there is no trend at the point, or if neither
	// variable changes with the reference variable.
	U, V float64

	// Mag is the magnitude of the sensitivity after scaling each
	// variable to unit variance. When the reference variable is x,
	// Mag is at least one and is very large for vertical trends.
	Mag float64

	// Density is the estimated density of observations around the point.
	// It has arbitrary units and is only comparable within a Field. It
	// is zero if there are no neighbors. If Estimator.Radius does not
	// determine the extent of the neighborhood, it is infinite when all
	// neighbors are at the same location as the point.
	Density float64
}

// variable is a column of data scaled to zero mean and unit variance.
type variable struct {
	values      []float64
	mean, scale float64
}

func newVariable(data Table, col int) (variable, error) {
	r, c := data.Dims()
	if col < 0 || c <= col {
		return variable{}, fmt.Errorf("sensitivity: no variable: column %d", col)
	}
	v := variable{values: make([]float64, r)}
	for i := range v.values {
		v.values[i] = data.At(i, col)
		err := plotter.CheckFloats(v.values[i])
		if err != nil {
			return variable{}, fmt.Errorf("sensitivity: row %d column %d: %w", i, col, err)
		}
		v.mean += v.values[i] / float64(r)
	}
	if slices.Min(v.values) == slices.Max(v.values) {
		return variable{}, fmt.Errorf("sensitivity: constant variable: column %d", col)
	}
	var ss float64
	for i := range v.values {
		v.values[i] -= v.mean
		ss += v.values[i] * v.values[i]
	}
	v.scale = math.Sqrt(ss / float64(r))
	if v.scale == 0 || math.IsInf(v.scale, 1) || math.IsNaN(v.scale) {
		return variable{}, fmt.Errorf("sensitivity: variance out of range: column %d", col)
	}
	for i := range v.values {
		v.values[i] /= v.scale
	}
	return v, nil
}

// neighbor is a member of a neighborhood.
type neighbor struct {
	index  int
	sqDist float64
	weight float64
}
