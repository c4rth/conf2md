package gliffy

import (
	"bufio"
	"cmp"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:embed gliffyMapping.properties
var translationProperties string

var cachedTranslations = sync.OnceValues(loadTranslations)

// Result contains the Draw.io graph model and conversion warnings.
type Result struct {
	XML      []byte
	Warnings []string
}

type diagramInput struct {
	objects         []*Object
	layers          []Layer
	background      string
	gridOn          bool
	drawingGuidesOn bool
	resources       []Resource
}

func convertDiagram(input diagramInput) (Result, error) {
	translations, err := cachedTranslations()
	if err != nil {
		return Result{}, err
	}

	converter := converter{
		background:   input.background,
		layers:       input.layers,
		translations: translations,
		resources:    indexResources(input.resources),
		layerIDs:     make(map[string]string),
		vertices:     make(map[string]*Object),
	}
	converter.prepare(input.objects, nil)
	converter.createLayers()
	converter.collect(input.objects, nil)
	sortObjects(input.objects)
	converter.assignObjectIDs(input.objects)
	rootParent := "2"
	if len(input.layers) == 0 {
		rootParent = "1"
	}
	for _, obj := range input.objects {
		converter.addObject(obj, rootParent)
	}

	model := MxGraphModel{
		Background: input.background,
		Grid:       boolString(input.gridOn),
		Guides:     boolString(input.drawingGuidesOn),
		Style:      "default-style2",
		Root:       MxRoot{Cells: converter.cells},
	}
	data, err := xml.Marshal(model)
	if err != nil {
		return Result{}, fmt.Errorf("encode Draw.io graph model: %w", err)
	}
	return Result{XML: data, Warnings: converter.warnings}, nil
}

type converter struct {
	background   string
	layers       []Layer
	translations map[string]string
	resources    map[string]string
	cells        []MxCell
	layerIDs     map[string]string
	nextID       int
	warnings     []string
	vertices     map[string]*Object
}

func loadTranslations() (map[string]string, error) {
	translations := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(translationProperties))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		separator := strings.IndexAny(line, "=:")
		if separator < 0 {
			continue
		}
		translations[strings.TrimSpace(line[:separator])] = strings.TrimSpace(line[separator+1:])
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("load Gliffy translations: %w", err)
	}
	return translations, nil
}

func indexResources(resources []Resource) map[string]string {
	if len(resources) == 0 {
		return nil
	}
	index := make(map[string]string, len(resources))
	for _, resource := range resources {
		// Preserve the first match, as with the previous linear lookup.
		if _, exists := index[resource.ID]; !exists {
			index[resource.ID] = resource.Data
		}
	}
	return index
}

func (c *converter) prepare(objects []*Object, parent *Object) {
	for _, obj := range objects {
		if obj == nil {
			c.warnings = append(c.warnings, "null Gliffy object ignored")
			continue
		}
		obj.parent = parent
		c.prepare(obj.Children, obj)
		if obj.Graphic != nil && obj.Graphic.Text != nil {
			txt := obj.Graphic.Text
			matches := alignmentPattern.FindAllStringSubmatch(txt.HTML, -1)
			if len(matches) > 0 {
				txt.halign = matches[len(matches)-1][1]
			}
			txt.HTML = textHTML(txt.HTML)
		}
		if obj.isGroup() {
			obj.normalizeGroup()
		}
	}
}

func sortObjects(objects []*Object) {
	slices.SortStableFunc(objects, func(left, right *Object) int {
		if left == nil || right == nil {
			switch {
			case left == nil && right == nil:
				return 0
			case left == nil:
				return 1
			default:
				return -1
			}
		}
		lraw, rraw := rawOrder(left.Order), rawOrder(right.Order)
		if lraw == "" || lraw == "null" {
			if rraw == "" || rraw == "null" {
				return 0
			}
			return 1
		}
		if rraw == "" || rraw == "null" {
			return -1
		}
		leftOrder, leftOK := objectOrder(left.Order)
		rightOrder, rightOK := objectOrder(right.Order)
		if leftOK && rightOK {
			return cmp.Compare(leftOrder, rightOrder)
		}
		return cmp.Compare(lraw, rraw)
	})
}

func objectOrder(raw json.RawMessage) (float64, bool) {
	value := strings.Trim(string(raw), `" `)
	number, err := strconv.ParseFloat(value, 64)
	return number, err == nil
}

func rawOrder(raw json.RawMessage) string {
	return strings.Trim(string(raw), `" `)
}

func (c *converter) createLayers() {
	layers := append([]Layer(nil), c.layers...)
	slices.SortStableFunc(layers, func(left, right Layer) int {
		return cmp.Compare(left.Order, right.Order)
	})
	c.cells = append(c.cells, MxCell{ID: "0"})
	if len(layers) == 0 {
		c.cells = append(c.cells, MxCell{ID: "1", Parent: "0"})
		c.nextID = 2
		return
	}
	c.nextID = 2
	for _, layer := range layers {
		id := c.id()
		style := ""
		if layer.Locked {
			style = "locked=1;"
		}
		c.layerIDs[layer.GUID] = id
		c.cells = append(c.cells, MxCell{
			ID: id, Parent: "0", Value: layer.Name, HasValue: true,
			Style: style, Visible: boolString(layer.Visible), HasVisible: true,
		})
	}
}

func (c *converter) assignObjectIDs(objects []*Object) {
	for _, obj := range objects {
		if obj == nil {
			continue
		}
		if obj.cell != nil {
			obj.cellID = c.id()
			obj.cell.ID = obj.cellID
		}
		c.assignObjectIDs(obj.importChildren)
	}
}

func (c *converter) id() string {
	id := strconv.Itoa(c.nextID)
	c.nextID++
	return id
}

func (c *converter) addObject(obj *Object, inheritedParent string) {
	if obj == nil {
		return
	}
	if obj.cell == nil {
		return
	}

	parentID := inheritedParent
	if obj.parent == nil && obj.LayerID != "" {
		if layerID := c.layerIDs[obj.LayerID]; layerID != "" {
			parentID = layerID
		}
	}

	cell := obj.cell
	cell.Parent = parentID
	if obj.isLine() {
		c.setWaypoints(obj)
	}
	c.cells = append(c.cells, *cell)
	for _, child := range obj.importChildren {
		c.addObject(child, obj.cellID)
	}
}

func (c *converter) collect(objects []*Object, parent *Object) {
	for _, obj := range objects {
		if obj == nil || isLink(obj) || isPopupNote(obj) {
			continue
		}
		obj.parent = parent
		converted := c.convertObject(obj)
		if !converted.vertex && !converted.edge {
			c.warnings = append(c.warnings, fmt.Sprintf("object %s has an unsupported graphic type", obj.ID))
			continue
		}
		cell := &MxCell{Style: converted.style, Value: converted.value, HasValue: converted.value != "",
			Geometry: converted.geometry, Vertex: "1", HasVertex: converted.vertex, Edge: "1", HasEdge: converted.edge}
		obj.cell = cell
		c.decorate(obj)
		if !obj.isLine() {
			c.vertices[obj.ID] = obj
		}
		switch {
		case obj.isSwimlane() && obj.hasChildren():
			c.convertLanes(obj)
		case obj.isGroup() || obj.isSelection() || obj.isLine():
			c.collect(obj.Children, obj)
			sortObjects(obj.Children)
			obj.importChildren = obj.Children
		}
	}
}

func (c *converter) convertObject(obj *Object) objectConversion {
	g := obj.effectiveGraphic()
	shape := (*Shape)(nil)
	if g != nil {
		shape = g.Shape
		if shape == nil {
			shape = g.Mindmap
		}
	}
	geometry := &MxGeometry{As: "geometry", X: format(obj.X), Y: format(obj.Y), Width: format(obj.Width), Height: format(obj.Height)}
	obj.adjustGeometry(geometry)
	translated := ""
	if shape != nil {
		translated = c.translate(obj.UID, shape.TID)
	}
	groupStyle := ""
	if obj.isGroup() && (g == nil || translated == "") {
		groupStyle = "group;"
	}

	var converted objectConversion
	switch {
	case g == nil && obj.isSwimlane() && obj.hasChildren():
		converted = c.convertGraphiclessSwimlane(obj, geometry)
	case g == nil && obj.isMindmap() && obj.hasChildren() && obj.Children[0] != nil && obj.Children[0].Graphic != nil && obj.Children[0].Graphic.Mindmap != nil:
		converted = c.convertGraphiclessMindmap(obj, geometry)
	case g == nil && obj.isGroup():
		converted = objectConversion{geometry: geometry, vertex: true}
	case g == nil:
		return objectConversion{}
	case (g.Type == GraphicTypeShape || g.Type == GraphicTypeMindmap) && shape != nil:
		converted = c.convertShapeObject(obj, shape, translated, geometry)
	case g.Type == GraphicTypeLine && g.Line != nil:
		converted = c.convertLineObject(obj, geometry)
	case g.Type == GraphicTypeText && g.Text != nil:
		converted = c.convertTextObject(obj, g, geometry)
	case g.Type == GraphicTypeImage && g.Image != nil:
		converted = convertImageObject(g, geometry, c.translate(obj.UID, ""))
	case g.Type == GraphicTypeSVG && g.SVG != nil:
		converted = c.convertSVGObject(obj, g, geometry)
	case g.Type == GraphicTypeLink:
		return objectConversion{}
	default:
		return objectConversion{}
	}
	if converted.vertex || converted.edge {
		converted.style = groupStyle + converted.style
		converted = c.finishObjectConversion(obj, converted)
	}
	return converted
}

func (o *Object) hasChildren() bool { return o != nil && len(o.Children) > 0 }

func isLink(o *Object) bool {
	return o != nil && o.Graphic != nil && o.Graphic.Type == GraphicTypeLink
}

func isPopupNote(o *Object) bool {
	return o != nil && o.Graphic != nil && o.Graphic.Type == GraphicTypePopupNote
}

func findText(o *Object) *Object {
	if o.Graphic != nil && o.Graphic.Type == GraphicTypeText && o.Graphic.Text != nil {
		return o
	}
	for _, child := range o.Children {
		if child == nil {
			continue
		}
		if child.Graphic != nil && child.Graphic.Type == GraphicTypeText && child.Graphic.Text != nil {
			return child
		}
		if found := findText(child); found != nil {
			found.X += child.X
			found.Y += child.Y
			return found
		}
	}
	return nil
}

func (c *converter) resourceData(id *string) string {
	if id == nil {
		c.warnings = append(c.warnings, "embedded SVG resource ID is missing")
		return ""
	}
	if data, found := c.resources[*id]; found {
		if data == "" {
			c.warnings = append(c.warnings, fmt.Sprintf("embedded SVG resource %s is empty", *id))
		}
		return data
	}
	c.warnings = append(c.warnings, fmt.Sprintf("embedded SVG resource %s was not found", *id))
	return ""
}

func (c *converter) translate(uid, tid string) string {
	if shape, ok := c.translations[uid]; ok {
		return shape
	}
	if shape, ok := c.translations[tid]; ok {
		return shape
	}
	return ""
}

func numeric(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func nonempty(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func boolString(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func format(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}
