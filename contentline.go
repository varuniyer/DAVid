package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A contentLine is one line of RFC 5545 or RFC 6350 after unfolding. Its name and its parameters' names are in
// upper case, a vCard group is left out of its name, and its value is the text after the colon as sent.
type contentLine struct {
	name       string
	parameters map[string][]string
	value      string
}

// A component is the content lines from a BEGIN line to its END line, as a calendar, an event, or a card is.
type component struct {
	name     string
	lines    []contentLine
	children []*component
}

func (contentComponent *component) all(name string) []contentLine {
	var matches []contentLine
	for _, held := range contentComponent.lines {
		if held.name == name {
			matches = append(matches, held)
		}
	}
	return matches
}

func (contentComponent *component) first(name string) *contentLine {
	if matches := contentComponent.all(name); len(matches) > 0 {
		return &matches[0]
	}
	return nil
}

// objectComponents returns the components of a calendar object other than its time zones.
func (contentComponent *component) objectComponents() []*component {
	return slices.DeleteFunc(slices.Clone(contentComponent.children), func(child *component) bool { return child.name == "VTIMEZONE" })
}

// readContentLine reads one unfolded content line: a name, parameters that each hold values between
// commas, of which a value in double quotes may hold a colon, a semicolon, or a comma, and a value.
func readContentLine(line string) (contentLine, error) {
	end := strings.IndexAny(line, ";:")
	if end <= 0 {
		return contentLine{}, fmt.Errorf("The line %q lacks a name before a colon.", line)
	}
	name := line[:end]
	if dot := strings.IndexByte(name, '.'); dot >= 0 {
		name = name[dot+1:]
	}
	read := contentLine{name: strings.ToUpper(name), parameters: map[string][]string{}}
	rest := line[end:]
	for rest[0] == ';' {
		equals := strings.IndexAny(rest[1:], "=;:") + 1
		if rest[equals] != '=' {
			return contentLine{}, fmt.Errorf("A parameter of the line %q lacks a value.", line)
		}
		parameter := strings.ToUpper(rest[1:equals])
		rest = rest[equals:]
		for rest[0] == '=' || rest[0] == ',' {
			rest = rest[1:]
			var value string
			if strings.HasPrefix(rest, `"`) {
				closing := strings.IndexByte(rest[1:], '"')
				if closing < 0 {
					return contentLine{}, fmt.Errorf("A quoted parameter value of the line %q lacks its end.", line)
				}
				value, rest = rest[1:closing+1], rest[closing+2:]
			} else {
				stop := strings.IndexAny(rest, ";:,")
				if stop < 0 {
					stop = len(rest)
				}
				value, rest = rest[:stop], rest[stop:]
			}
			if rest == "" || !strings.ContainsRune(";:,", rune(rest[0])) {
				return contentLine{}, fmt.Errorf("The line %q lacks a colon after its parameters.", line)
			}
			read.parameters[parameter] = append(read.parameters[parameter], value)
		}
	}
	read.value = rest[1:]
	return read, nil
}

// readComponent reads content that holds one component, whose lines end in CRLF or LF and continue on
// each following line that starts with a space or a tab.
func readComponent(content []byte) (*component, error) {
	var lines []string
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if len(lines) > 0 && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			lines[len(lines)-1] += line[1:]
		} else if line != "" {
			lines = append(lines, line)
		}
	}
	var root *component
	var open []*component
	for _, line := range lines {
		read, err := readContentLine(line)
		if err != nil {
			return nil, err
		}
		switch {
		case root != nil && len(open) == 0:
			return nil, errors.New("The content holds lines after its component's END.")
		case read.name == "BEGIN":
			startedComponent := &component{name: strings.ToUpper(read.value)}
			if root == nil {
				root = startedComponent
			} else {
				open[len(open)-1].children = append(open[len(open)-1].children, startedComponent)
			}
			open = append(open, startedComponent)
		case root == nil:
			return nil, errors.New("The content starts with a BEGIN line.")
		case read.name == "END":
			if strings.ToUpper(read.value) != open[len(open)-1].name {
				return nil, fmt.Errorf("The line END:%s closes the component %s.", read.value, open[len(open)-1].name)
			}
			open = open[:len(open)-1]
		default:
			open[len(open)-1].lines = append(open[len(open)-1].lines, read)
		}
	}
	if root == nil || len(open) > 0 {
		return nil, errors.New("The content holds a component from its BEGIN line to its END line.")
	}
	return root, nil
}

// unescapeText reads a TEXT value's backslash escapes of a backslash, a comma, a semicolon, and a line break.
var unescapeText = strings.NewReplacer(`\\`, `\`, `\,`, `,`, `\;`, `;`, `\n`, "\n", `\N`, "\n").Replace
