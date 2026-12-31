// Copyright ©2026 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package vgeps

import (
	"bytes"
	"encoding/ascii85"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"testing"

	"gonum.org/v1/plot/vg"
)

// offsetImage uses non-zero bounds and exposes only the image.Image methods.
func offsetImage() image.Image {
	img := image.NewNRGBA(image.Rect(7, 5, 10, 7))
	colors := []color.NRGBA{
		{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255},
		{R: 255, G: 255, A: 255}, {R: 255, A: 128}, {G: 135}, // Hidden RGB must not be embedded.
	}
	for i, col := range colors {
		img.SetNRGBA(7+i%3, 5+i/3, col)
	}
	return struct{ image.Image }{img}
}

func TestDrawImageMasked(t *testing.T) {
	img := offsetImage()
	c := New(60, 52)
	c.DrawImage(vg.Rectangle{Min: vg.Point{X: 7, Y: 5}, Max: vg.Point{X: 37, Y: 25}}, img)
	got := imageData(t, c, ">> image")
	want := []byte{
		255, 255, 0, 0, 255, 0, 255, 0, 255, 0, 0, 255, // Top row, mask and RGB.
		255, 255, 255, 0, 255, 255, 0, 0, 0, 0, 0, 0, // Bottom row.
	}
	if !bytes.Equal(got, want) {
		t.Errorf("unexpected masked image: got %v, want %v", got, want)
	}
}

func imageData(t *testing.T, c *Canvas, op string) []byte {
	t.Helper()
	_, tail, ok := bytes.Cut(c.buf.Bytes(), []byte(op+"\n"))
	if !ok {
		t.Fatalf("missing image operator %q", op)
	}
	data, tail, ok := bytes.Cut(tail, []byte("~>\n"))
	if !ok || !bytes.HasPrefix(tail, []byte("grestore\n")) {
		t.Fatal("unterminated image or graphics state")
	}
	for _, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		if len(line) == 0 || line[0] != ' ' {
			t.Fatal("unprotected ASCII85 line")
		}
	}
	got := make([]byte, len(data)*4) // 'z' alone encodes four zero bytes.
	n, _, err := ascii85.Decode(got, data, true)
	if err != nil {
		t.Fatal(err)
	}
	return got[:n]
}

func TestDrawImageOpaque(t *testing.T) {
	// Non-square image; each row is deliberately not a multiple of either
	// the ASCII85 quantum or the line length.
	img := image.NewRGBA(image.Rect(-7, 6, 24, 9))
	var want []byte
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			c := color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255}
			img.SetRGBA(x, y, c)
			want = append(want, c.R, c.G, c.B)
		}
	}
	for _, src := range []image.Image{img, struct{ image.Image }{img}} {
		c := New(60, 52)
		c.DrawImage(vg.Rectangle{Max: vg.Point{X: 60, Y: 52}}, src)
		got := imageData(t, c, "colorimage")
		if !bytes.Equal(got, want) {
			t.Errorf("incorrect opaque image data (%d bytes)", len(got))
		}

	}
}

func TestDrawImageLevel(t *testing.T) {
	rect := vg.Rectangle{Max: vg.Point{X: 10, Y: 10}}
	opaque := image.NewUniform(color.White)
	transparent := image.NewUniform(color.Transparent)
	partial := image.NewUniform(color.NRGBA64{R: 0x8000, A: 1})
	for _, test := range []struct {
		name   string
		images []image.Image
		want   string
	}{
		{"vector", nil, ""},
		{"opaque", []image.Image{opaque}, "%%LanguageLevel: 2\n"},
		{"partial", []image.Image{partial}, "%%LanguageLevel: 2\n"},
		{"masked-first", []image.Image{transparent, opaque}, "%%LanguageLevel: 3\n"},
		{"masked-last", []image.Image{opaque, transparent}, "%%LanguageLevel: 3\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := New(10, 10)
			for _, img := range test.images {
				c.DrawImage(rect, img)
			}
			var buf bytes.Buffer
			if _, err := c.WriteTo(&buf); err != nil {
				t.Fatal(err)
			}
			header, _, ok := bytes.Cut(buf.Bytes(), []byte("%%EndComments\n"))
			if !ok {
				t.Fatal("missing DSC header")
			}
			if test.want == "" {
				if bytes.Contains(header, []byte("%%LanguageLevel:")) {
					t.Error("unnecessary vector language level")
				}
				return
			}
			if !bytes.HasPrefix(header, []byte("%!PS-Adobe-3.0 EPSF-3.0\n")) || bytes.Count(header, []byte("%%LanguageLevel:")) != 1 || !bytes.Contains(header, []byte(test.want)) {
				t.Errorf("bad image header: %s", header)
			}
		})
	}
}

func TestDrawImagePartialAlpha(t *testing.T) {
	straight := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
	straight.SetNRGBA64(0, 0, color.NRGBA64{R: 0x8000, A: 1}) // Premultiplication rounds red down to zero.
	premul := image.NewRGBA(image.Rect(0, 0, 1, 1))
	premul.SetRGBA(0, 0, color.RGBA{R: 64, A: 128}) // 64/128 * 65535 is 32767.
	for _, src := range []image.Image{straight, struct{ image.Image }{straight}, premul} {
		c := New(10, 10)
		c.DrawImage(vg.Rectangle{Max: vg.Point{X: 10, Y: 10}}, src)
		got := imageData(t, c, "colorimage") // None of these pixels requires a mask.
		want := []byte{128, 0, 0}
		if src == premul {
			want[0] = 127
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%T: got %v, want %v", src, got, want)
		}
	}
}

func TestDrawImageUniform(t *testing.T) {
	c := New(10, 10)
	c.DrawImage(vg.Rectangle{Max: vg.Point{X: 10, Y: 10}}, image.NewUniform(color.White))
	if !bytes.Contains(c.buf.Bytes(), []byte("1 1 8 [1 0 0 -1 0 1]")) {
		t.Fatal("expected a single-pixel image for a uniform source")
	}
}

func TestDrawImageEmpty(t *testing.T) {
	c := New(10, 10)
	n := c.buf.Len()
	c.DrawImage(vg.Rectangle{}, offsetImage())
	c.DrawImage(vg.Rectangle{Max: vg.Point{X: 10, Y: 10}}, image.NewRGBA(image.Rectangle{}))
	if got := c.buf.Len(); got != n {
		t.Errorf("empty image or rectangle changed output length from %d to %d", n, got)
	}
}

func TestDrawImageRender(t *testing.T) {
	gs, err := exec.LookPath("gs")
	if err != nil {
		t.Skip("Ghostscript is not installed")
	}
	const w, h = 60, 52
	c := New(w, h)
	background := color.RGBA{R: 31, G: 63, B: 127, A: 255}
	c.SetColor(background)
	c.Fill((vg.Rectangle{Max: vg.Point{X: w, Y: h}}).Path())
	c.Push()
	c.Translate(vg.Point{X: 3, Y: 5})
	c.DrawImage(vg.Rectangle{Min: vg.Point{X: 7, Y: 5}, Max: vg.Point{X: 37, Y: 25}}, offsetImage())
	// Check that DrawImage restores the transform before the following shape.
	c.SetColor(color.Black)
	c.Fill((vg.Rectangle{Min: vg.Point{X: 42, Y: 5}, Max: vg.Point{X: 47, Y: 10}}).Path())
	c.Pop()

	// An embedding document can set a clip before drawing an opaque image.
	opaque := image.NewRGBA(image.Rect(0, 0, 1, 1))
	purple := color.RGBA{R: 145, B: 191, A: 255}
	opaque.SetRGBA(0, 0, purple)
	c.Push()
	c.buf.WriteString("42 32 8 10 rectclip\n")
	c.DrawImage(vg.Rectangle{Min: vg.Point{X: 39, Y: 30}, Max: vg.Point{X: 55, Y: 45}}, opaque)
	c.Pop()

	var eps bytes.Buffer
	_, err = c.WriteTo(&eps)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gs, "-q", "-dSAFER", "-dBATCH", "-dNOPAUSE", "-dEPSCrop", "-sDEVICE=png16m", "-r72", "-sOutputFile=-", "-")
	cmd.Stdin = &eps
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("render failed: %v: %s", err, diagnostic.Bytes())
	}
	rendered, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := rendered.Bounds(); got != image.Rect(0, 0, w, h) {
		t.Fatalf("incorrect EPS bounding box: %v", got)
	}
	for _, p := range []struct {
		x, y int
		want color.RGBA
	}{
		{5, 5, background}, {9, 20, background}, {40, 20, background},
		{15, 30, background}, {15, 9, background},
		{15, 25, color.RGBA{255, 0, 0, 255}}, {25, 25, color.RGBA{0, 255, 0, 255}},
		{35, 25, color.RGBA{0, 0, 255, 255}}, {15, 15, color.RGBA{255, 255, 0, 255}},
		{25, 15, color.RGBA{255, 0, 0, 255}}, {35, 15, background},
		{47, 12, color.RGBA{0, 0, 0, 255}},
		{45, 35, purple}, {41, 35, background}, {50, 35, background},
	} {
		got := color.RGBAModel.Convert(rendered.At(p.x, h-1-p.y)).(color.RGBA)
		if got != p.want {
			t.Errorf("at (%d,%d): got %v, want %v", p.x, p.y, got, p.want)
		}
	}
}
