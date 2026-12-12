package gliffy

import (
	"strconv"
	"strings"
	"testing"
)

var benchmarkResult Result

func BenchmarkConvertGliffyV2(b *testing.B) {
	const objectCount = 1000
	var input strings.Builder
	input.Grow(objectCount * 120)
	input.WriteString(`{"version":"2.0","defaultPage":"page","pages":[{"id":"page","scene":{"background":"#FFFFFF","objects":[`)
	for i := range objectCount {
		if i > 0 {
			input.WriteByte(',')
		}
		input.WriteString(`{"id":"node-`)
		input.WriteString(strconv.Itoa(i))
		input.WriteString(`","width":20,"height":10,"graphic":{"type":"Shape","Shape":{"strokeColor":"#000000","fillColor":"#FFFFFF"}}}`)
	}
	input.WriteString(`]}}]}`)
	data := []byte(input.String())

	b.ReportAllocs()
	for b.Loop() {
		result, err := Convert(data)
		if err != nil {
			b.Fatal(err)
		}
		benchmarkResult = result
	}
}
