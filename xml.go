package main

import (
	"bytes"
	"encoding/xml"
	"io"
	"net/http"
	"sort"
)

const (
	davNamespace     = "DAV:"
	caldavNamespace  = "urn:ietf:params:xml:ns:caldav"
	carddavNamespace = "urn:ietf:params:xml:ns:carddav"
	serverNamespace  = "http://calendarserver.org/ns/"
	appleNamespace   = "http://apple.com/ns/ical/"
)

// A response declares these prefixes on its root element.
var prefixes = map[string]string{davNamespace: "D", caldavNamespace: "C", carddavNamespace: "CR", serverNamespace: "CS", appleNamespace: "A"}

type element struct {
	Name       xml.Name
	Attributes map[string]string
	Children   []*element
	Text       string
}

func davName(local string) xml.Name { return xml.Name{Space: davNamespace, Local: local} }

func dav(local string, children ...*element) *element {
	return &element{Name: davName(local), Children: children}
}

func named(name xml.Name, children ...*element) *element {
	return &element{Name: name, Children: children}
}

func (e *element) withText(text string) *element {
	e.Text = text
	return e
}

func (e *element) withAttribute(key, value string) *element {
	if e.Attributes == nil {
		e.Attributes = map[string]string{}
	}
	e.Attributes[key] = value
	return e
}

// child returns the first child with the local name, whatever its namespace, or nil.
func (e *element) child(local string) *element {
	if e == nil {
		return nil
	}
	for _, child := range e.Children {
		if child.Name.Local == local {
			return child
		}
	}
	return nil
}

// parseXML reads one document and returns nil for an empty body.
func parseXML(reader io.Reader) (*element, error) {
	decoder := xml.NewDecoder(reader)
	var root *element
	var open []*element
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return root, nil
		}
		if err != nil {
			return nil, err
		}
		switch token := token.(type) {
		case xml.StartElement:
			started := &element{Name: token.Name, Attributes: map[string]string{}}
			for _, attribute := range token.Attr {
				started.Attributes[attribute.Name.Local] = attribute.Value
			}
			if len(open) == 0 {
				root = started
			} else {
				open[len(open)-1].Children = append(open[len(open)-1].Children, started)
			}
			open = append(open, started)
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.CharData:
			if len(open) > 0 {
				open[len(open)-1].Text += string(token)
			}
		}
	}
}

func writeXML(responseWriter http.ResponseWriter, code int, root *element) {
	var buffer bytes.Buffer
	buffer.WriteString(xml.Header)
	root.write(&buffer, true)
	responseWriter.Header().Set("Content-Type", "application/xml; charset=utf-8")
	responseWriter.WriteHeader(code)
	responseWriter.Write(buffer.Bytes())
}

func (e *element) write(buffer *bytes.Buffer, isRoot bool) {
	tag := e.Name.Local
	prefix, hasPrefix := prefixes[e.Name.Space]
	if hasPrefix {
		tag = prefix + ":" + tag
	}
	buffer.WriteString("<" + tag)
	if !hasPrefix {
		writeAttribute(buffer, "xmlns", e.Name.Space)
	}
	if isRoot {
		namespaces := make([]string, 0, len(prefixes))
		for namespace := range prefixes {
			namespaces = append(namespaces, namespace)
		}
		sort.Strings(namespaces)
		for _, namespace := range namespaces {
			writeAttribute(buffer, "xmlns:"+prefixes[namespace], namespace)
		}
	}
	keys := make([]string, 0, len(e.Attributes))
	for key := range e.Attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		writeAttribute(buffer, key, e.Attributes[key])
	}
	if e.Text == "" && len(e.Children) == 0 {
		buffer.WriteString("/>")
		return
	}
	buffer.WriteString(">")
	xml.EscapeText(buffer, []byte(e.Text))
	for _, child := range e.Children {
		child.write(buffer, false)
	}
	buffer.WriteString("</" + tag + ">")
}

func writeAttribute(buffer *bytes.Buffer, key, value string) {
	buffer.WriteString(" " + key + `="`)
	xml.EscapeText(buffer, []byte(value))
	buffer.WriteString(`"`)
}
