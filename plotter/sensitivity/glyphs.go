// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sensitivity

import (
	"cmp"
	"errors"
	"image/color"
	"math"
	"slices"

	"gonum.org/v1/plot"
	"gonum.org/v1/plot/plotter"
	"gonum.org/v1/plot/vg"
	"gonum.org/v1/plot/vg/draw"
)

var (
	_ plot.Plotter     = (*Lines)(nil)
	_ plot.DataRanger  = (*Lines)(nil)
	_ plot.GlyphBoxer  = (*Lines)(nil)
	_ plot.Thumbnailer = (*Lines)(nil)

	_ plot.Plotter    = (*Fan)(nil)
	_ plot.DataRanger = (*Fan)(nil)
	_ plot.GlyphBoxer = (*Fan)(nil)

	_ plot.Plotter    = (*Star)(nil)
	_ plot.DataRanger = (*Star)(nil)
	_ plot.GlyphBoxer = (*Star)(nil)
)

// Lines implements the plot.Plotter interface, drawing a line centered on each
// point in the direction of the trend at the point. Lines have the same length
// on the canvas irrespective of the magnitude of the trend. Points without a
// trend are not drawn.
type Lines struct {
	Field *Field

	// Length is the length of the lines.
	Length vg.Length

	// LineStyle is the style of the lines.
	LineStyle draw.LineStyle

	// LineStyleFunc, if not nil, specifies the styles
	// of lines for individual points.
	LineStyleFunc func(int) draw.LineStyle
}

// NewLines returns a Lines that uses the default line style.
func NewLines(f *Field) *Lines {
	return &Lines{
		Field:     f,
		Length:    vg.Points(12),
		LineStyle: plotter.DefaultLineStyle,
	}
}

// Plot implements the plot.Plotter interface.
func (l *Lines) Plot(c draw.Canvas, plt *plot.Plot) {
	trX, trY := plt.Transforms(&c)
	for i, p := range l.Field.XYs {
		pt := vg.Point{X: trX(p.X), Y: trY(p.Y)}
		theta, ok := heading(&c, plt, p, l.Field.Trends[i])
		if !ok || !c.Contains(pt) {
			continue
		}
		sty := l.LineStyle
		if l.LineStyleFunc != nil {
			sty = l.LineStyleFunc(i)
		}
		d := polar(l.Length/2, theta)
		c.StrokeLines(sty, []vg.Point{pt.Sub(d), pt.Add(d)})
	}
}

// DataRange implements the plot.DataRanger interface.
func (l *Lines) DataRange() (xmin, xmax, ymin, ymax float64) {
	return plotter.XYRange(l.Field)
}

// GlyphBoxes implements the plot.GlyphBoxer interface.
func (l *Lines) GlyphBoxes(plt *plot.Plot) []plot.GlyphBox {
	return glyphBoxes(plt, l.Field, l.Length/2)
}

// Thumbnail implements the plot.Thumbnailer interface.
func (l *Lines) Thumbnail(c *draw.Canvas) {
	lineThumbnail(l.LineStyle).Thumbnail(c)
}

// Fan implements the plot.Plotter interface, drawing a fan at each point. Each
// fan has a ray for each Field in the direction of the trend in that Field. A
// closed fan shows that the trend does not depend on which hidden variable is
// considered. Rays have the same length on the canvas irrespective of the
// magnitude of the trend. A Fan must be created with NewFan.
type Fan struct {
	// Fields holds the sensitivities to render.
	// All fields must have the same points.
	Fields []*Field

	// Length is the length of the rays.
	Length vg.Length

	// LineStyles holds the styles of the rays for the
	// corresponding elements of Fields. It must have
	// the same length as Fields.
	LineStyles []draw.LineStyle

	// FillColor, if not nil, returns the color used
	// to fill the fan for an individual point.
	FillColor func(int) color.Color
}

// NewFan returns a Fan that uses the default line style for all rays.
// It returns an error if the fields do not all have the same points.
func NewFan(fields ...*Field) (*Fan, error) {
	if len(fields) == 0 {
		return nil, plotter.ErrNoData
	}
	err := checkPoints(fields)
	if err != nil {
		return nil, err
	}
	return &Fan{
		Fields:     fields,
		Length:     vg.Points(12),
		LineStyles: slices.Repeat([]draw.LineStyle{plotter.DefaultLineStyle}, len(fields)),
	}, nil
}

// Plot implements the plot.Plotter interface.
func (f *Fan) Plot(c draw.Canvas, plt *plot.Plot) {
	trX, trY := plt.Transforms(&c)
	for i, p := range f.Fields[0].XYs {
		pt := vg.Point{X: trX(p.X), Y: trY(p.Y)}
		if !c.Contains(pt) {
			continue
		}

		var rays []ray
		for j, field := range f.Fields {
			theta, ok := heading(&c, plt, p, field.Trends[i])
			if ok {
				rays = append(rays, ray{theta: theta, sty: f.LineStyles[j]})
			}
		}
		orient(rays)

		if f.FillColor != nil && len(rays) > 1 {
			// Order the outline by angle so that it does not cross itself.
			sorted := slices.Clone(rays)
			slices.SortStableFunc(sorted, func(a, b ray) int {
				return cmp.Compare(a.theta, b.theta)
			})
			outline := []vg.Point{pt}
			for _, r := range sorted {
				outline = append(outline, pt.Add(polar(f.Length, r.theta)))
			}
			c.FillPolygon(f.FillColor(i), outline)
		}
		for _, r := range rays {
			c.StrokeLines(r.sty, []vg.Point{pt, pt.Add(polar(f.Length, r.theta))})
		}
	}
}

// heading returns the angle on the canvas of the trend, t, at p. It returns
// false if there is no trend.
func heading(c *draw.Canvas, plt *plot.Plot, p plotter.XY, t Trend) (theta float64, ok bool) {
	if t.U == 0 && t.V == 0 {
		return 0, false
	}
	size := c.Rectangle.Size()
	dx := t.U * gradient(plt.X, p.X) * float64(size.X)
	dy := t.V * gradient(plt.Y, p.Y) * float64(size.Y)
	return math.Atan2(dy, dx), true
}

// gradient returns the rate of change of the normalized position on the axis at v.
// This accounts for nonlinear and inverted axes.
func gradient(a plot.Axis, v float64) float64 {
	// Always step up from v to remain in the domain of logarithmic axes. The
	// step is relative to v for those axes, but needs to be large enough to
	// give an accurate change on linear axes when v is close to zero.
	h := max(1e-6*math.Abs(v), 1e-11*math.Abs(a.Max-a.Min))
	return (a.Norm(v+h) - a.Norm(v)) / h
}

// ray is a line in a fan.
type ray struct {
	theta float64
	sty   draw.LineStyle
}

// orient reverses rays where necessary so that they all point to the same side
// as their mean axis. Without this, trends just either side of vertical would be
// drawn as an open fan. The mean axis points to the right.
func orient(rays []ray) {
	// Double the angles so that opposite directions are equivalent.
	var sin, cos float64
	for _, r := range rays {
		s, c := math.Sincos(2 * r.theta)
		sin += s
		cos += c
	}
	axis := math.Atan2(sin, cos) / 2
	for i := range rays {
		// Remainder gives the offset from the axis in [-π/2, π/2].
		rays[i].theta = axis + math.Remainder(rays[i].theta-axis, math.Pi)
	}
}

// DataRange implements the plot.DataRanger interface.
func (f *Fan) DataRange() (xmin, xmax, ymin, ymax float64) {
	return plotter.XYRange(f.Fields[0])
}

// GlyphBoxes implements the plot.GlyphBoxer interface.
func (f *Fan) GlyphBoxes(plt *plot.Plot) []plot.GlyphBox {
	return glyphBoxes(plt, f.Fields[0], f.Length)
}

// Thumbnailers returns a plot.Thumbnailer for each of the Fields in f, showing the
// style of its ray.
func (f *Fan) Thumbnailers() []plot.Thumbnailer {
	thumbs := make([]plot.Thumbnailer, len(f.Fields))
	for i := range f.Fields {
		thumbs[i] = lineThumbnail(f.LineStyles[i])
	}
	return thumbs
}

// lineThumbnail is a plot.Thumbnailer that draws a horizontal line.
type lineThumbnail draw.LineStyle

func (t lineThumbnail) Thumbnail(c *draw.Canvas) {
	y := c.Center().Y
	c.StrokeLine2(draw.LineStyle(t), c.Min.X, y, c.Max.X, y)
}

// Star implements the plot.Plotter interface, drawing a star glyph at each point.
// Each star is a polygon with a vertex for each Field. Vertices are spaced evenly
// around the point, at a distance proportional to the magnitude of the trend in the
// corresponding Field. Points without a trend in any Field are not drawn. A Star must
// be created with NewStar.
type Star struct {
	// Fields holds the sensitivities to render.
	// All fields must have the same points.
	Fields []*Field

	// Radius is the distance from a point to a vertex
	// for a trend with magnitude Max. Trends with greater
	// magnitudes are also drawn at Radius. Max must be
	// greater than zero.
	Radius vg.Length
	Max    float64

	// Angle is the angle in radians, counterclockwise from
	// the X axis, of the vertex for the first Field.
	Angle float64

	// LineStyle is the style of the edges of the polygon.
	LineStyle draw.LineStyle

	// FillColor, if not nil, returns the color used
	// to fill the star for an individual point.
	FillColor func(int) color.Color
}

// NewStar returns a Star that uses the default line style. Max is set to the 95th
// percentile of the magnitudes in fields, since magnitudes can be extreme where
// trends are close to vertical. NewStar returns an error if there are fewer than
// three fields or the fields do not all have the same points.
func NewStar(fields ...*Field) (*Star, error) {
	if len(fields) < 3 {
		return nil, errors.New("sensitivity: too few fields for star")
	}
	err := checkPoints(fields)
	if err != nil {
		return nil, err
	}
	var mags []float64
	for _, f := range fields {
		for _, t := range f.Trends {
			if t.Mag != 0 {
				mags = append(mags, t.Mag)
			}
		}
	}
	limit := 1.0
	if len(mags) != 0 {
		slices.Sort(mags)
		limit = mags[(len(mags)-1)*95/100]
	}
	return &Star{
		Fields:    fields,
		Radius:    vg.Points(8),
		Max:       limit,
		Angle:     math.Pi / 2,
		LineStyle: plotter.DefaultLineStyle,
	}, nil
}

// checkPoints returns an error if fields do not all have the same points.
func checkPoints(fields []*Field) error {
	for _, f := range fields[1:] {
		if !slices.Equal(f.XYs, fields[0].XYs) {
			return errors.New("sensitivity: mismatched points")
		}
	}
	return nil
}

// Plot implements the plot.Plotter interface.
func (s *Star) Plot(c draw.Canvas, plt *plot.Plot) {
	trX, trY := plt.Transforms(&c)
	vertices := make([]vg.Point, len(s.Fields))
	for i, p := range s.Fields[0].XYs {
		pt := vg.Point{X: trX(p.X), Y: trY(p.Y)}
		if !c.Contains(pt) {
			continue
		}
		var hasTrend bool
		for j, f := range s.Fields {
			hasTrend = hasTrend || f.Trends[i].Mag != 0
			r := s.Radius * vg.Length(min(f.Trends[i].Mag/s.Max, 1))
			vertices[j] = pt.Add(polar(r, s.angle(j)))
		}
		if !hasTrend {
			continue
		}
		if s.FillColor != nil {
			c.FillPolygon(s.FillColor(i), vertices)
		}
		strokePolygon(&c, s.LineStyle, vertices)
	}
}

// angle returns the angle of the vertex for the field with index i.
func (s *Star) angle(i int) float64 {
	return s.Angle + 2*math.Pi*float64(i)/float64(len(s.Fields))
}

// DataRange implements the plot.DataRanger interface.
func (s *Star) DataRange() (xmin, xmax, ymin, ymax float64) {
	return plotter.XYRange(s.Fields[0])
}

// GlyphBoxes implements the plot.GlyphBoxer interface.
func (s *Star) GlyphBoxes(plt *plot.Plot) []plot.GlyphBox {
	return glyphBoxes(plt, s.Fields[0], s.Radius)
}

// glyphBoxes returns boxes for glyphs that extend r from each point.
func glyphBoxes(plt *plot.Plot, xys plotter.XYer, r vg.Length) []plot.GlyphBox {
	boxes := make([]plot.GlyphBox, xys.Len())
	for i := range boxes {
		x, y := xys.XY(i)
		boxes[i] = plot.GlyphBox{
			X: plt.X.Norm(x),
			Y: plt.Y.Norm(y),
			Rectangle: vg.Rectangle{
				Min: vg.Point{X: -r, Y: -r},
				Max: vg.Point{X: +r, Y: +r},
			},
		}
	}
	return boxes
}

// Thumbnailers returns a plot.Thumbnailer for each of the Fields in s, showing the
// direction of its vertex.
func (s *Star) Thumbnailers() []plot.Thumbnailer {
	thumbs := make([]plot.Thumbnailer, len(s.Fields))
	for i := range s.Fields {
		thumbs[i] = starThumbnail{star: s, index: i}
	}
	return thumbs
}

// starThumbnail is a plot.Thumbnailer that draws the outline of a
// star with a spoke to the vertex with the given index.
type starThumbnail struct {
	star  *Star
	index int
}

func (t starThumbnail) Thumbnail(c *draw.Canvas) {
	size := c.Rectangle.Size()
	r := min(size.X, size.Y) / 2
	vertices := make([]vg.Point, len(t.star.Fields))
	for i := range vertices {
		vertices[i] = c.Center().Add(polar(r, t.star.angle(i)))
	}
	strokePolygon(c, t.star.LineStyle, vertices)
	spoke := t.star.LineStyle
	spoke.Width *= 3
	c.StrokeLines(spoke, []vg.Point{c.Center(), vertices[t.index]})
}

// polar returns the point at the given polar coordinates.
func polar(r vg.Length, theta float64) vg.Point {
	sin, cos := math.Sincos(theta)
	return vg.Point{X: r * vg.Length(cos), Y: r * vg.Length(sin)}
}

func strokePolygon(c *draw.Canvas, sty draw.LineStyle, vertices []vg.Point) {
	var pa vg.Path
	pa.Move(vertices[0])
	for _, v := range vertices[1:] {
		pa.Line(v)
	}
	pa.Close()
	c.SetLineStyle(sty)
	c.Stroke(pa)
}
