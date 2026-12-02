// Copyright ©2018 The Gonum Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package plot_test

import (
	"testing"

	"gonum.org/v1/plot/cmpimg"
)

func TestLegend_standalone(t *testing.T) {
	cmpimg.CheckPlot(ExampleLegend_standalone, t, "legend_standalone.png")
}

func TestLegend_outside(t *testing.T) {
	cmpimg.CheckPlot(ExampleLegend_outside, t, "legend_inside.png", "legend_outside.png")
}
