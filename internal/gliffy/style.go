package gliffy

import (
	"fmt"
	"strconv"
	"strings"
)

type arrowDef struct {
	name string
	fill bool
	size int
}

var arrowDefinitions = [20]arrowDef{
	0: {"none", false, 6}, 1: {"open", false, 6}, 2: {"block", true, 6},
	3: {"block", false, 6}, 4: {"block", false, 10}, 5: {"diamond", false, 12},
	6: {"open", false, 10}, 7: {"diamond", true, 12}, 8: {"classic", true, 6},
	9: {"ERzeroToMany", true, 10}, 10: {"ERoneToMany", true, 10},
	11: {"ERmandOne", true, 10}, 12: {"ERone", true, 10},
	13: {"ERzeroToOne", true, 10}, 14: {"ERmany", true, 10},
	15: {"oval", false, 10}, 16: {"dash", false, 6}, 17: {"block", true, 6},
	18: {"classic", true, 6}, 19: {"openAsync", false, 10},
}

func arrowStyle(id *int, start bool) string {
	value := arrowDefinitions[0]
	if id != nil && *id >= 0 && *id < len(arrowDefinitions) {
		value = arrowDefinitions[*id]
	}
	prefix := "end"
	if start {
		prefix = "start"
	}
	fill := "0"
	if value.fill {
		fill = "1"
	}
	style := fmt.Sprintf("%sArrow=%s;%sFill=%s;%sSize=%d;", prefix, value.name, prefix, fill, prefix, value.size)
	if id != nil && *id == 15 {
		terminal := "target"
		if start {
			terminal = "source"
		}
		style += terminal + "PerimeterSpacing=6;"
	}
	return style
}

func dashStyle(value string, width float64) string {
	if value == "" {
		return ""
	}
	parts := strings.Split(value, ",")
	for i, part := range parts {
		if number, err := strconv.ParseFloat(strings.TrimSpace(part), 64); err == nil {
			parts[i] = format(number * width)
		}
	}
	return "dashed=1;fixDash=1;dashPattern=" + strings.Join(parts, " ") + ";"
}

func lineStyle(value string) string {
	switch value {
	case "orthogonal":
		return "edgeStyle=orthogonal;"
	case "quadratic":
		return "curved=1;edgeStyle=orthogonalEdgeStyle;"
	default:
		return ""
	}
}
