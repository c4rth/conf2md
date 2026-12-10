package gliffy

import (
	"fmt"
	"regexp"
	"strings"
)

func objectText(textObject *Object) string {
	if textObject.Graphic == nil || textObject.Graphic.Text == nil {
		return ""
	}
	width := textObject.Width
	if textObject.Graphic.Text.Overflow == "none" {
		width -= 3
	} else {
		width += 6
	}
	return fmt.Sprintf("<div style='width: %spx;height:auto;word-break: break-word;'>%s</div>", javaDecimal(width), textObject.Graphic.Text.HTML)
}

var alignmentPattern = regexp.MustCompile(`text-align: ?(left|center|right);`)
var alignmentStylePattern = regexp.MustCompile(`style="text-align:\s?(left|center|right);"`)
var spanPattern = regexp.MustCompile(`<span style="([^"]*)">`)

func writeStrings(builder *strings.Builder, values ...string) {
	for _, value := range values {
		builder.WriteString(value)
	}
}

func textHTML(value string) string {
	value = alignmentStylePattern.ReplaceAllString(value, `align="$1"`)
	var html strings.Builder
	html.Grow(len(value) + len(value)/8)
	last := 0
	for _, match := range spanPattern.FindAllStringSubmatchIndex(value, -1) {
		writeStrings(&html, value[last:match[3]])
		if !strings.Contains(value[match[2]:match[3]], "line-height:") {
			lineHeight := "normal"
			// Gliffy relies on quirks-mode sizing for spans containing another span.
			if rest := value[match[1]:]; len(rest) >= len("<span") && strings.EqualFold(rest[:len("<span")], "<span") {
				lineHeight = "0"
			}
			writeStrings(&html, " line-height: ", lineHeight, ";")
		}
		last = match[3]
	}
	writeStrings(&html, value[last:])
	value = html.String()
	value = strings.ReplaceAll(value, "<p ", "<div ")
	value = strings.ReplaceAll(value, "<p>", "<div>")
	value = strings.ReplaceAll(value, "</p>", "</div>")
	return value
}

func textStyle(text *Text, x, y float64) string {
	var style strings.Builder
	switch text.VPosition {
	case "above":
		writeStrings(&style, "verticalLabelPosition=top;verticalAlign=bottom;")
	case "below":
		writeStrings(&style, "verticalLabelPosition=bottom;verticalAlign=top;")
	case "none":
		writeStrings(&style, "verticalAlign=", nonempty(text.Valign, "middle"), ";")
	}
	switch text.HPosition {
	case "left":
		writeStrings(&style, "labelPosition=left;align=right;")
	case "right":
		writeStrings(&style, "labelPosition=right;align=left;")
	case "none", "":
		writeStrings(&style, "align=", nonempty(text.halign, "center"), ";")
		if text.halign == "right" {
			x = 0
		}
	}
	left, right := numeric(text.PaddingLeft), numeric(text.PaddingRight)
	top, bottom := numeric(text.PaddingTop), numeric(text.PaddingBottom)
	writeStrings(&style, "spacingLeft=", format(max(0, left-2)+x), ";")
	writeStrings(&style, "spacingRight=", format(max(0, right-2)), ";")
	if text.forceTopPaddingShift || text.Valign != "middle" {
		writeStrings(&style, "spacingTop=", format(top-7+y), ";spacingBottom=", format(bottom), ";")
	}
	if text.Overflow == "none" {
		writeStrings(&style, "whiteSpace=wrap;")
	}
	return style.String()
}

func javaDecimal(v float64) string {
	s := format(v)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}
