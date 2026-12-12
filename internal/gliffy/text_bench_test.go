package gliffy

import (
	"strings"
	"testing"
)

func BenchmarkTextHTML(b *testing.B) {
	value := strings.Repeat(`<p style="text-align: left;"><span style="font-size: 12px;">text</span><span style="color:red;">more</span></p>`, 500)
	b.ReportAllocs()
	for b.Loop() {
		_ = textHTML(value)
	}
}

func TestTextHTMLAddsLineHeightToSpans(t *testing.T) {
	got := textHTML(`<span style="a:b;"><span style="c:d;">x</span></span><SPAN style="e:f;">`)
	want := `<span style="a:b; line-height: 0;"><span style="c:d; line-height: normal;">x</span></span><SPAN style="e:f;">`
	if got != want {
		t.Errorf("textHTML() = %q, want %q", got, want)
	}
}
