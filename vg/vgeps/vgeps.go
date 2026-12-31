// Copyright ©2015 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package vgeps implements the vg.Canvas interface using
// encapsulated postscript.
package vgeps // import "gonum.org/v1/plot/vg/vgeps"

import (
	"bufio"
	"bytes"
	"encoding/ascii85"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"strings"
	"time"

	"gonum.org/v1/plot/font"
	"gonum.org/v1/plot/vg"
	"gonum.org/v1/plot/vg/draw"
)

func init() {
	draw.RegisterFormat("eps", func(w, h vg.Length) vg.CanvasWriterTo {
		return New(w, h)
	})
}

// DPI is the nominal resolution of drawing in EPS.
const DPI = 72

type Canvas struct {
	headerEnd  int // Offset of %%EndComments until the first WriteTo.
	imageLevel int // Highest language level needed by raster images.
	stack      []context
	w, h       vg.Length
	buf        *bytes.Buffer
}

type context struct {
	color  color.Color
	width  vg.Length
	dashes []vg.Length
	offs   vg.Length
	font   string
	fsize  vg.Length
}

// pr is the amount of precision to use when outputting float64s.
const pr = 5

// New returns a new Canvas.
func New(w, h vg.Length) *Canvas {
	return NewTitle(w, h, "")
}

// NewTitle returns a new Canvas with the given title string.
func NewTitle(w, h vg.Length, title string) *Canvas {
	c := &Canvas{
		stack: []context{{}},
		w:     w,
		h:     h,
		buf:   new(bytes.Buffer),
	}
	c.buf.WriteString("%%!PS-Adobe-3.0 EPSF-3.0\n")
	c.buf.WriteString("%%Creator gonum.org/v1/plot/vg/vgeps\n")
	c.buf.WriteString("%%Title: " + title + "\n")
	c.buf.WriteString(fmt.Sprintf("%%%%BoundingBox: 0 0 %.*g %.*g\n",
		pr, w.Dots(DPI),
		pr, h.Dots(DPI)))
	c.buf.WriteString(fmt.Sprintf("%%%%CreationDate: %s\n", time.Now()))
	c.buf.WriteString("%%Orientation: Portrait\n")
	c.headerEnd = c.buf.Len()
	c.buf.WriteString("%%EndComments\n")
	c.buf.WriteString("\n")
	vg.Initialize(c)
	return c
}

func (c *Canvas) Size() (w, h vg.Length) {
	return c.w, c.h
}

// context returns the top context on the stack.
func (e *Canvas) context() *context {
	return &e.stack[len(e.stack)-1]
}

func (e *Canvas) SetLineWidth(w vg.Length) {
	if e.context().width != w {
		e.context().width = w
		fmt.Fprintf(e.buf, "%.*g setlinewidth\n", pr, w.Dots(DPI))
	}
}

func (e *Canvas) SetLineDash(dashes []vg.Length, o vg.Length) {
	cur := e.context().dashes
	dashEq := len(dashes) == len(cur)
	for i := 0; dashEq && i < len(dashes); i++ {
		if dashes[i] != cur[i] {
			dashEq = false
		}
	}
	if !dashEq || e.context().offs != o {
		e.context().dashes = dashes
		e.context().offs = o
		e.buf.WriteString("[")
		for _, d := range dashes {
			fmt.Fprintf(e.buf, " %.*g", pr, d.Dots(DPI))
		}
		e.buf.WriteString(" ] ")
		fmt.Fprintf(e.buf, "%.*g setdash\n", pr, o.Dots(DPI))
	}
}

func (e *Canvas) SetColor(c color.Color) {
	if c == nil {
		c = color.Black
	}
	if e.context().color != c {
		e.context().color = c
		r, g, b, _ := c.RGBA()
		mx := float64(math.MaxUint16)
		fmt.Fprintf(e.buf, "%.*g %.*g %.*g setrgbcolor\n", pr, float64(r)/mx,
			pr, float64(g)/mx, pr, float64(b)/mx)
	}
}

func (e *Canvas) Rotate(r float64) {
	fmt.Fprintf(e.buf, "%.*g rotate\n", pr, r*180/math.Pi)
}

func (e *Canvas) Translate(pt vg.Point) {
	fmt.Fprintf(e.buf, "%.*g %.*g translate\n",
		pr, pt.X.Dots(DPI), pr, pt.Y.Dots(DPI))
}

func (e *Canvas) Scale(x, y float64) {
	fmt.Fprintf(e.buf, "%.*g %.*g scale\n", pr, x, pr, y)
}

func (e *Canvas) Push() {
	e.stack = append(e.stack, *e.context())
	e.buf.WriteString("gsave\n")
}

func (e *Canvas) Pop() {
	e.stack = e.stack[:len(e.stack)-1]
	e.buf.WriteString("grestore\n")
}

func (e *Canvas) Stroke(path vg.Path) {
	if e.context().width <= 0 {
		return
	}
	e.trace(path)
	e.buf.WriteString("stroke\n")
}

func (e *Canvas) Fill(path vg.Path) {
	e.trace(path)
	e.buf.WriteString("fill\n")
}

func (e *Canvas) trace(path vg.Path) {
	e.buf.WriteString("newpath\n")
	for _, comp := range path {
		switch comp.Type {
		case vg.MoveComp:
			fmt.Fprintf(e.buf, "%.*g %.*g moveto\n", pr, comp.Pos.X, pr, comp.Pos.Y)
		case vg.LineComp:
			fmt.Fprintf(e.buf, "%.*g %.*g lineto\n", pr, comp.Pos.X, pr, comp.Pos.Y)
		case vg.ArcComp:
			end := comp.Start + comp.Angle
			arcOp := "arc"
			if comp.Angle < 0 {
				arcOp = "arcn"
			}
			fmt.Fprintf(e.buf, "%.*g %.*g %.*g %.*g %.*g %s\n", pr, comp.Pos.X, pr, comp.Pos.Y,
				pr, comp.Radius, pr, comp.Start*180/math.Pi, pr,
				end*180/math.Pi, arcOp)
		case vg.CurveComp:
			var p1, p2 vg.Point
			switch len(comp.Control) {
			case 1:
				p1 = comp.Control[0]
				p2 = p1
			case 2:
				p1 = comp.Control[0]
				p2 = comp.Control[1]
			default:
				panic("vgeps: invalid number of control points")
			}
			fmt.Fprintf(e.buf, "%.*g %.*g %.*g %.*g %.*g %.*g curveto\n",
				pr, p1.X, pr, p1.Y, pr, p2.X, pr, p2.Y, pr, comp.Pos.X, pr, comp.Pos.Y)
		case vg.CloseComp:
			e.buf.WriteString("closepath\n")
		default:
			panic(fmt.Sprintf("Unknown path component type: %d\n", comp.Type))
		}
	}
}

func (e *Canvas) FillString(fnt font.Face, pt vg.Point, str string) {
	if e.context().font != fnt.Name() || e.context().fsize != fnt.Font.Size {
		e.context().font = fnt.Name()
		e.context().fsize = fnt.Font.Size
		fmt.Fprintf(e.buf, "/%s findfont %.*g scalefont setfont\n",
			fnt.Name(), pr, fnt.Font.Size)
	}
	fmt.Fprintf(e.buf, "%.*g %.*g moveto\n", pr, pt.X.Dots(DPI), pr, pt.Y.Dots(DPI))
	fmt.Fprintf(e.buf, "(%s) show\n", str)
}

// DrawImage draws img scaled to rect. PostScript has no partial opacity:
// fully transparent pixels leave the background untouched, and partially
// transparent pixels are painted in their unpremultiplied color. Precompose
// the image before drawing if a specific background blend is required.
// Opaque images need Level 2 PostScript; images with a mask need Level 3.
func (c *Canvas) DrawImage(rect vg.Rectangle, img image.Image) {
	b := img.Bounds()
	if _, ok := img.(*image.Uniform); ok {
		// A single sample represents the unbounded uniform image.
		b = image.Rect(0, 0, 1, 1)
	}
	size := rect.Size()
	if b.Empty() || size.X == 0 || size.Y == 0 {
		return
	}

	// Preserve straight-alpha input: premultiplying first loses color at low
	// alpha, in particular for NRGBA64 images.
	at := func(x, y int) color.NRGBA64 {
		p := img.At(x, y)
		if v, ok := p.(color.NRGBA); ok {
			return expandNRGBA(v)
		}
		return color.NRGBA64Model.Convert(p).(color.NRGBA64)
	}
	switch m := img.(type) {
	case *image.NRGBA:
		at = func(x, y int) color.NRGBA64 { return expandNRGBA(m.NRGBAAt(x, y)) }
	case *image.NRGBA64:
		at = m.NRGBA64At
	case *image.RGBA, *image.RGBA64:
		// In particular, rasterized heat maps use RGBA64. Keep the image
		// and color accesses concrete instead of allocating per sample.
		rgba := img.(image.RGBA64Image).RGBA64At
		at = func(x, y int) color.NRGBA64 {
			c := rgba(x, y)
			if c.A == 0 || c.A == 0xffff {
				return color.NRGBA64(c)
			}
			a := uint32(c.A)
			return color.NRGBA64{
				R: uint16(uint32(c.R) * 0xffff / a),
				G: uint16(uint32(c.G) * 0xffff / a),
				B: uint16(uint32(c.B) * 0xffff / a),
				A: c.A,
			}
		}
	}
	masked := false
	if o, ok := img.(interface{ Opaque() bool }); ok && o.Opaque() {
		if m, ok := img.(image.RGBA64Image); ok {
			at = func(x, y int) color.NRGBA64 { return color.NRGBA64(m.RGBA64At(x, y)) }
		}
	} else {
		// Only alpha == 0 needs a mask; partial opacity is not representable.
		for y := b.Min.Y; y < b.Max.Y && !masked; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if at(x, y).A == 0 {
					masked = true
					break
				}
			}
		}
	}

	c.Push()
	c.Translate(rect.Min)
	c.Scale(size.X.Dots(DPI), size.Y.Dots(DPI))
	w, h := b.Dx(), b.Dy()
	// Go images start at the top left, PostScript at the bottom left.
	if masked {
		c.imageLevel = 3
		// A Level 3 explicit mask preserves artwork underneath transparent pixels.
		fmt.Fprintf(c.buf, `/DeviceRGB setcolorspace
<< /ImageType 3 /InterleaveType 1
   /DataDict << /ImageType 1 /Width %[1]d /Height %[2]d
      /ImageMatrix [%[1]d 0 0 -%[2]d 0 %[2]d]
      /BitsPerComponent 8 /Decode [0 1 0 1 0 1]
      /DataSource currentfile /ASCII85Decode filter >>
   /MaskDict << /ImageType 1 /Width %[1]d /Height %[2]d
      /ImageMatrix [%[1]d 0 0 -%[2]d 0 %[2]d]
      /BitsPerComponent 8 /Decode [1 0] >>
>> image
`, w, h)
	} else {
		c.imageLevel = max(c.imageLevel, 2)
		fmt.Fprintf(c.buf, "%d %d 8 [%d 0 0 -%d 0 %d] currentfile /ASCII85Decode filter false 3 colorimage\n", w, h, w, h, h)
	}

	// 48 is divisible by both pixel sizes (RGB and mask+RGB) and by
	// the four-byte ASCII85 quantum. Each line has at most 60 encoded bytes.
	var raw [48]byte
	var encoded [60]byte
	n := 0
	flush := func() {
		k := ascii85.Encode(encoded[:], raw[:n])
		c.buf.WriteByte(' ') // Encoded pixels must not start a DSC comment.
		c.buf.Write(encoded[:k])
		c.buf.WriteByte('\n')
		n = 0
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			p := at(x, y)
			if masked {
				if p.A == 0 {
					raw[n] = 0
					p.R, p.G, p.B = 0, 0, 0
				} else {
					raw[n] = 0xff
				}
				n++
			}
			raw[n], raw[n+1], raw[n+2] = byte(p.R>>8), byte(p.G>>8), byte(p.B>>8)
			n += 3
			if n == len(raw) {
				flush()
			}
		}
	}
	if n != 0 {
		flush()
	}
	c.buf.WriteString("~>\n")
	c.Pop()
}

func expandNRGBA(c color.NRGBA) color.NRGBA64 {
	return color.NRGBA64{R: uint16(c.R) * 0x101, G: uint16(c.G) * 0x101, B: uint16(c.B) * 0x101, A: uint16(c.A) * 0x101}
}

// WriteTo writes the canvas to an io.Writer.
func (e *Canvas) WriteTo(w io.Writer) (int64, error) {
	b := bufio.NewWriter(w)
	var src io.Reader = e.buf
	if e.headerEnd != 0 && e.imageLevel != 0 {
		header := e.buf.Next(e.headerEnd)
		// Raster images require a DSC language-level declaration. Start these
		// documents with the EPS magic; leave historical vector output intact.
		level := fmt.Sprintf("%%%%LanguageLevel: %d\n", e.imageLevel)
		src = io.MultiReader(bytes.NewReader(header[1:]), strings.NewReader(level), e.buf)
	}
	e.headerEnd = 0
	n, err := io.Copy(b, src)
	if err != nil {
		return n, err
	}
	m, err := fmt.Fprintln(b, "showpage")
	n += int64(m)
	if err != nil {
		return n, err
	}
	return n, b.Flush()
}
