package web

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestSVGDocIsWellFormed(t *testing.T) {
	svg := SVGDoc(100, 40, `<rect x="1" y="2" width="3" height="4"/>`)
	if !strings.Contains(string(svg), `viewBox="0 0 100 40"`) {
		t.Errorf("SVGDoc lost the viewBox: %s", svg)
	}
	// The whole document must parse as XML — the chart is embedded in the
	// page, and a malformed <svg> would break the layout.
	var doc xml.Name
	if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
		t.Fatalf("SVGDoc output is not well-formed XML: %v", err)
	}
	if doc.Local != "svg" {
		t.Errorf("root element = %q, want svg", doc.Local)
	}
}

func TestSVGDocEmpty(t *testing.T) {
	// Empty content (the no-data case) must still be well-formed.
	svg := SVGDoc(100, 40, "")
	var doc xml.Name
	if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
		t.Fatalf("empty SVGDoc is not well-formed XML: %v", err)
	}
	if strings.Contains(string(svg), "<rect") {
		t.Errorf("empty SVGDoc contains bars: %s", svg)
	}
}
