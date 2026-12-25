package main

import (
	"bytes"
	"encoding/xml"
	"io"
	"log"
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

func (xmlElement *element) withText(text string) *element {
	xmlElement.Text = text
	return xmlElement
}

func (xmlElement *element) withAttribute(key, value string) *element {
	if xmlElement.Attributes == nil {
		xmlElement.Attributes = map[string]string{}
	}
	xmlElement.Attributes[key] = value
	return xmlElement
}

// child returns the first child with the local name, whatever its namespace, or nil.
func (xmlElement *element) child(local string) *element {
	if xmlElement == nil {
		return nil
	}
	for _, child := range xmlElement.Children {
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

func writeXMLHeader(responseWriter http.ResponseWriter, code int) {
	responseWriter.Header().Set("Content-Type", "application/xml; charset=utf-8")
	responseWriter.WriteHeader(code)
}

func writeXML(responseWriter http.ResponseWriter, code int, root *element) {
	var buffer bytes.Buffer
	buffer.WriteString(xml.Header)
	root.write(&buffer, true)
	writeXMLHeader(responseWriter, code)
	responseWriter.Write(buffer.Bytes())
}

// writeStart leaves the opening tag without its closing bracket, so the caller chooses between ">" and "/>".
func (xmlElement *element) writeStart(buffer *bytes.Buffer, isRoot bool) string {
	tag := xmlElement.Name.Local
	prefix, hasPrefix := prefixes[xmlElement.Name.Space]
	if hasPrefix {
		tag = prefix + ":" + tag
	}
	buffer.WriteString("<" + tag)
	if !hasPrefix {
		writeAttribute(buffer, "xmlns", xmlElement.Name.Space)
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
	keys := make([]string, 0, len(xmlElement.Attributes))
	for key := range xmlElement.Attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		writeAttribute(buffer, key, xmlElement.Attributes[key])
	}
	return tag
}

func (xmlElement *element) write(buffer *bytes.Buffer, isRoot bool) {
	tag := xmlElement.writeStart(buffer, isRoot)
	if xmlElement.Text == "" && len(xmlElement.Children) == 0 {
		buffer.WriteString("/>")
		return
	}
	buffer.WriteString(">")
	xml.EscapeText(buffer, []byte(xmlElement.Text))
	for _, child := range xmlElement.Children {
		child.write(buffer, false)
	}
	buffer.WriteString("</" + tag + ">")
}

func writeAttribute(buffer *bytes.Buffer, key, value string) {
	buffer.WriteString(" " + key + `="`)
	xml.EscapeText(buffer, []byte(value))
	buffer.WriteString(`"`)
}

// A multistatus collects a few responses at a time and sends them, so memory holds one part of a long reply at once.
type multistatus struct {
	responseWriter http.ResponseWriter
	buffer         bytes.Buffer
	rootTag        string
	isSent         bool
}

func (answer *multistatus) add(response *element) {
	if answer.isEmpty() {
		answer.buffer.WriteString(xml.Header)
		answer.rootTag = dav("multistatus").writeStart(&answer.buffer, true)
		answer.buffer.WriteString(">")
	}
	response.write(&answer.buffer, false)
	if answer.buffer.Len() >= 64<<10 {
		answer.send()
	}
}

func (answer *multistatus) isEmpty() bool { return !answer.isSent && answer.buffer.Len() == 0 }

func (answer *multistatus) send() {
	if !answer.isSent {
		writeXMLHeader(answer.responseWriter, http.StatusMultiStatus)
		answer.isSent = true
	}
	if _, err := answer.responseWriter.Write(answer.buffer.Bytes()); err != nil {
		panic(http.ErrAbortHandler)
	}
	answer.buffer.Reset()
}

// A status can no longer change once it has left, so only an aborted connection tells the client of a later failure.
func (answer *multistatus) failUnlessSent(err error) {
	if !answer.isSent {
		fail(answer.responseWriter, err)
		return
	}
	log.Print(err)
	panic(http.ErrAbortHandler)
}

func (answer *multistatus) end() {
	if answer.isEmpty() {
		writeXML(answer.responseWriter, http.StatusMultiStatus, dav("multistatus"))
		return
	}
	answer.buffer.WriteString("</" + answer.rootTag + ">")
	answer.send()
}
