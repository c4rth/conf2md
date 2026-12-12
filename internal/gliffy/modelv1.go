package gliffy

import (
	"encoding/json"
	"fmt"
)

// diagramV1 Gliffy version 1.x JSON diagrams
type diagramV1 struct {
	ContentType       string            `json:"contentType,omitempty"`
	Version           string            `json:"version,omitempty"`
	Metadata          Metadata          `json:"metadata"`
	EmbeddedResources EmbeddedResources `json:"embeddedResources"`
	Stage             Stage             `json:"stage"`
}

//

// Metadata is the diagram metadata.
type Metadata struct {
	Title string `json:"title,omitempty"`
}

// EmbeddedResources lists the resources embedded in a diagram.
type EmbeddedResources struct {
	Resources []Resource `json:"resources,omitempty"`
}

// Resource is an embedded resource such as an SVG.
type Resource struct {
	ID       string `json:"id,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Data     string `json:"data,omitempty"`
}

// Stage is the drawing area of a diagram.
type Stage struct {
	Background      string     `json:"background,omitempty"`
	Width           float64    `json:"width,omitempty"`
	Height          float64    `json:"height,omitempty"`
	AutoFit         bool       `json:"autoFit,omitempty"`
	GridOn          bool       `json:"gridOn,omitempty"`
	DrawingGuidesOn bool       `json:"drawingGuidesOn,omitempty"`
	Objects         []*Object  `json:"objects,omitempty"`
	Layers          []Layer    `json:"layers,omitempty"`
	TextStyles      TextStyles `json:"textStyles"`
}

// TextStyles holds the text styles of a diagram.
type TextStyles struct {
	Global *GlobalTextStyles `json:"global,omitempty"`
}

// GlobalTextStyles holds the default text styles.
type GlobalTextStyles struct {
	Size  string `json:"size,omitempty"`
	Color string `json:"color,omitempty"`
}

// Layer is a layer of objects.
type Layer struct {
	GUID    string `json:"guid,omitempty"`
	Order   int    `json:"order,omitempty"`
	Name    string `json:"name,omitempty"`
	Active  bool   `json:"active,omitempty"`
	Locked  bool   `json:"locked,omitempty"`
	Visible bool   `json:"visible,omitempty"`
}

// Object is a shape, line, text or image of a diagram.
type Object struct {
	X              float64         `json:"x,omitempty"`
	Y              float64         `json:"y,omitempty"`
	ID             string          `json:"id,omitempty"`
	Width          float64         `json:"width,omitempty"`
	Height         float64         `json:"height,omitempty"`
	Rotation       float64         `json:"rotation,omitempty"`
	UID            string          `json:"uid,omitempty"`
	TID            string          `json:"tid,omitempty"`
	Order          json.RawMessage `json:"order,omitempty"`
	LayerID        string          `json:"layerId,omitempty"`
	Graphic        *Graphic        `json:"graphic,omitempty"`
	Children       []*Object       `json:"children,omitempty"`
	Constraints    *Constraints    `json:"constraints,omitempty"`
	LockShape      bool            `json:"lockshape,omitempty"`
	parent         *Object
	cellID         string
	cell           *MxCell
	importChildren []*Object
}

// GraphicType is the kind of a graphic.
type GraphicType string

const (
	GraphicTypeShape     GraphicType = "Shape"
	GraphicTypeLine      GraphicType = "Line"
	GraphicTypeText      GraphicType = "Text"
	GraphicTypeImage     GraphicType = "Image"
	GraphicTypeSVG       GraphicType = "Svg"
	GraphicTypeLink      GraphicType = "Link"
	GraphicTypePopupNote GraphicType = "PopupNote"
	GraphicTypeMindmap   GraphicType = "Mindmap"
)

// Graphic is the visual definition of an object.
type Graphic struct {
	Type      GraphicType `json:"type,omitempty"`
	Text      *Text       `json:"Text,omitempty"`
	Line      *Line       `json:"Line,omitempty"`
	Link      *Link       `json:"Link,omitempty"`
	Shape     *Shape      `json:"Shape,omitempty"`
	Image     *Image      `json:"Image,omitempty"`
	SVG       *SVG        `json:"Svg,omitempty"`
	Mindmap   *Shape      `json:"Mindmap,omitempty"`
	PopupNote *PopupNote  `json:"PopupNote,omitempty"`
}

// Shape is the graphic of a shape object.
type Shape struct {
	StrokeColor string  `json:"strokeColor,omitempty"`
	FillColor   string  `json:"fillColor,omitempty"`
	DashStyle   string  `json:"dashStyle,omitempty"`
	StrokeWidth float64 `json:"strokeWidth,omitempty"`
	TID         string  `json:"tid,omitempty"`
	Gradient    bool    `json:"gradient,omitempty"`
	DropShadow  bool    `json:"dropShadow,omitempty"`
	Opacity     float64 `json:"opacity,omitempty"`
}

// Line is the graphic of a line object.
type Line struct {
	StrokeColor       string      `json:"strokeColor,omitempty"`
	FillColor         string      `json:"fillColor,omitempty"`
	DashStyle         string      `json:"dashStyle,omitempty"`
	StrokeWidth       float64     `json:"strokeWidth,omitempty"`
	StartArrow        *int        `json:"startArrow,omitempty"`
	EndArrow          *int        `json:"endArrow,omitempty"`
	InterpolationType string      `json:"interpolationType,omitempty"`
	CornerRadius      *float64    `json:"cornerRadius,omitempty"`
	ControlPath       [][]float64 `json:"controlPath,omitempty"`
}

// Image is the graphic of an image object.
type Image struct {
	URL string `json:"url,omitempty"`
}

// SVG is the graphic of an SVG object.
type SVG struct {
	EmbeddedResourceID *string `json:"embeddedResourceId,omitempty"`
}

// PopupNote is a note attached to an object.
type PopupNote struct {
	Text string `json:"text,omitempty"`
}

// Link is a hyperlink attached to an object.
type Link struct {
	Href       string `json:"href,omitempty"`
	RenderIcon bool   `json:"renderIcon,omitempty"`
}

// Text is the graphic of a text object.
type Text struct {
	LineTValue           *float64 `json:"lineTValue,omitempty"`
	LinePerpValue        *float64 `json:"linePerpValue,omitempty"`
	CardinalityType      string   `json:"cardinalityType,omitempty"`
	Overflow             string   `json:"overflow,omitempty"`
	HTML                 string   `json:"html,omitempty"`
	Valign               string   `json:"valign,omitempty"`
	VPosition            string   `json:"vposition,omitempty"`
	HPosition            string   `json:"hposition,omitempty"`
	PaddingLeft          *float64 `json:"paddingLeft,omitempty"`
	PaddingRight         *float64 `json:"paddingRight,omitempty"`
	PaddingBottom        *float64 `json:"paddingBottom,omitempty"`
	PaddingTop           *float64 `json:"paddingTop,omitempty"`
	halign               string
	forceTopPaddingShift bool
}

// Constraints holds the connections of a line.
type Constraints struct {
	StartConstraint *Constraint `json:"startConstraint,omitempty"`
	EndConstraint   *Constraint `json:"endConstraint,omitempty"`
}

// Constraint binds one end of a line to a node.
type Constraint struct {
	Start *ConstraintData `json:"StartPositionConstraint,omitempty"`
	End   *ConstraintData `json:"EndPositionConstraint,omitempty"`
}

// ConstraintData identifies the node a constraint binds to.
type ConstraintData struct {
	NodeID string  `json:"nodeId,omitempty"`
	PX     float64 `json:"px,omitempty"`
	PY     float64 `json:"py,omitempty"`
}

// Gliffy exports use both UUID strings and numeric node identifiers.
func identifier(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var value string
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &value); err != nil {
			return "", err
		}
		return value, nil
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err != nil {
		return "", fmt.Errorf("decode Gliffy identifier %s: %w", raw, err)
	}
	return number.String(), nil
}

// UnmarshalJSON decodes a resource.
func (r *Resource) UnmarshalJSON(data []byte) error {
	type plain Resource
	var decoded struct {
		*plain
		ID json.RawMessage `json:"id"`
	}
	decoded.plain = (*plain)(r)
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("decode Gliffy resource: %w", err)
	}
	id, err := identifier(decoded.ID)
	if err != nil {
		return fmt.Errorf("decode resource id: %w", err)
	}
	r.ID = id
	return nil
}

// UnmarshalJSON decodes an SVG, accepting a string or number resource ID.
func (s *SVG) UnmarshalJSON(data []byte) error {
	type plain SVG
	var decoded struct {
		*plain
		EmbeddedResourceID json.RawMessage `json:"embeddedResourceId"`
	}
	decoded.plain = (*plain)(s)
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("decode Gliffy SVG: %w", err)
	}
	s.EmbeddedResourceID = nil
	if len(decoded.EmbeddedResourceID) == 0 || string(decoded.EmbeddedResourceID) == "null" {
		return nil
	}
	id, err := identifier(decoded.EmbeddedResourceID)
	if err != nil {
		return fmt.Errorf("decode SVG embeddedResourceId: %w", err)
	}
	s.EmbeddedResourceID = &id
	return nil
}

// UnmarshalJSON decodes an object, accepting a string or number ID.
func (o *Object) UnmarshalJSON(data []byte) error {
	type plain Object
	var decoded struct {
		*plain
		ID json.RawMessage `json:"id"`
	}
	decoded.plain = (*plain)(o)
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("decode Gliffy object: %w", err)
	}
	id, err := identifier(decoded.ID)
	if err != nil {
		return fmt.Errorf("decode object id: %w", err)
	}
	o.ID = id
	return nil
}

// UnmarshalJSON decodes constraint data, accepting a string or number node ID.
func (c *ConstraintData) UnmarshalJSON(data []byte) error {
	type plain ConstraintData
	var decoded struct {
		*plain
		NodeID json.RawMessage `json:"nodeId"`
	}
	decoded.plain = (*plain)(c)
	if err := json.Unmarshal(data, &decoded); err != nil {
		return fmt.Errorf("decode Gliffy constraint: %w", err)
	}
	id, err := identifier(decoded.NodeID)
	if err != nil {
		return fmt.Errorf("decode constraint nodeId: %w", err)
	}
	c.NodeID = id
	return nil
}
