package checks

import (
	"encoding/xml"
	"strings"
	"testing"
)

// The builder is pure: synthetic latencies, no database, no wall clock (§0).

func TestSparklineWellFormed(t *testing.T) {
	svg := string(SparklineSVG([]int{5, 12, 8, 30, 3, 11}))
	if err := xml.Unmarshal([]byte(svg), &xml.Name{}); err != nil {
		t.Fatalf("sparkline is not well-formed XML: %v\n%s", err, svg)
	}
	if !strings.Contains(svg, `class="spark"`) {
		t.Errorf("sparkline is missing its class:\n%s", svg)
	}
	// One point per latency, inside the polyline's points attribute.
	points := svg[strings.Index(svg, "points=")+8:]
	points = points[:strings.Index(points, `"/>`)]
	// Each point is one "x,y" pair, so the comma count is the point count.
	if n := strings.Count(points, ","); n != 6 {
		t.Errorf("sparkline has %d points, want 6:\n%s", n, svg)
	}
	for _, bad := range []string{"NaN", "Inf"} {
		if strings.Contains(svg, bad) {
			t.Errorf("sparkline contains %q:\n%s", bad, svg)
		}
	}
}

func TestSparklineTooFewPoints(t *testing.T) {
	// A line needs two points: fewer produce "" and the row renders no
	// sparkline element.
	for _, lats := range [][]int{nil, {7}} {
		if got := SparklineSVG(lats); got != "" {
			t.Errorf("SparklineSVG(%d points) = %q, want empty", len(lats), got)
		}
	}
}

func TestSparklineFlatAndZeroStaysFinite(t *testing.T) {
	// All-zero latencies (or a flat line) must not divide by zero: the 1 ms
	// floor keeps every coordinate a finite number.
	for _, lats := range [][]int{{0, 0, 0}, {4, 4, 4}} {
		svg := string(SparklineSVG(lats))
		if err := xml.Unmarshal([]byte(svg), &xml.Name{}); err != nil {
			t.Fatalf("sparkline is not well-formed XML: %v\n%s", err, svg)
		}
		for _, bad := range []string{"NaN", "Inf"} {
			if strings.Contains(svg, bad) {
				t.Errorf("sparkline contains %q:\n%s", bad, svg)
			}
		}
	}
}
