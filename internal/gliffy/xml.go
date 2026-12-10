package gliffy

import (
	"encoding/xml"
)

// MarshalXML used by xml marshalling
func (c MxCell) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	if c.UserObject != nil {
		wrapper := xml.StartElement{Name: xml.Name{Local: "UserObject"},
			Attr: []xml.Attr{{Name: xml.Name{Local: "id"}, Value: c.ID}}}
		for _, attr := range []struct{ key, value string }{
			{"link", c.UserObject.Link}, {"label", c.UserObject.Label}, {"tooltip", c.UserObject.Tooltip},
		} {
			if attr.value != "" {
				wrapper.Attr = append(wrapper.Attr, xml.Attr{Name: xml.Name{Local: attr.key}, Value: attr.value})
			}
		}
		if err := encoder.EncodeToken(wrapper); err != nil {
			return err
		}
		c.UserObject, c.ID, c.Value, c.HasValue = nil, "", "", false
		if err := c.MarshalXML(encoder, xml.StartElement{}); err != nil {
			return err
		}
		return encoder.EncodeToken(wrapper.End())
	}
	start.Name.Local = "mxCell"
	if c.ID != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "id"}, Value: c.ID})
	}
	if c.Parent != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "parent"}, Value: c.Parent})
	}
	if c.Style != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "style"}, Value: c.Style})
	}
	if c.HasValue || c.Value != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "value"}, Value: c.Value})
	}
	if c.HasVertex {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "vertex"}, Value: c.Vertex})
	}
	if c.HasEdge {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "edge"}, Value: c.Edge})
	}
	if c.HasVisible {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "visible"}, Value: c.Visible})
	}
	start.Attr = append(start.Attr, c.Extra...)
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if c.Geometry != nil {
		if err := encoder.EncodeElement(c.Geometry, xml.StartElement{Name: xml.Name{Local: "mxGeometry"}}); err != nil {
			return err
		}
	}
	return encoder.EncodeToken(start.End())
}

// MarshalXML encodes the geometry with its route points.
func (g MxGeometry) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "mxGeometry"
	start.Attr = []xml.Attr{
		{Name: xml.Name{Local: "as"}, Value: g.As},
	}
	for _, attr := range []struct{ name, value string }{
		{"x", g.X}, {"y", g.Y}, {"width", g.Width}, {"height", g.Height}, {"relative", g.Relative},
	} {
		if attr.value != "" {
			start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: attr.name}, Value: attr.value})
		}
	}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	if g.Points != nil {
		if err := encoder.EncodeElement(g.Points, xml.StartElement{Name: xml.Name{Local: "Array"}}); err != nil {
			return err
		}
	}
	for _, point := range []*MxPoint{g.SourcePoint, g.TargetPoint, g.Offset} {
		if point != nil {
			if err := encoder.EncodeElement(point, xml.StartElement{Name: xml.Name{Local: "mxPoint"}}); err != nil {
				return err
			}
		}
	}
	return encoder.EncodeToken(start.End())
}

// MarshalXML encodes the points as an mxPoint array.
func (p MxPointArray) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "Array"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "as"}, Value: p.As}}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	for _, point := range p.Points {
		if err := encoder.EncodeElement(point, xml.StartElement{Name: xml.Name{Local: "mxPoint"}}); err != nil {
			return err
		}
	}
	return encoder.EncodeToken(start.End())
}

// MarshalXML encodes the point as an mxPoint element.
func (p MxPoint) MarshalXML(encoder *xml.Encoder, start xml.StartElement) error {
	start.Name.Local = "mxPoint"
	start.Attr = []xml.Attr{{Name: xml.Name{Local: "x"}, Value: p.X}, {Name: xml.Name{Local: "y"}, Value: p.Y}}
	if p.As != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "as"}, Value: p.As})
	}
	return encoder.EncodeElement(struct{}{}, start)
}
