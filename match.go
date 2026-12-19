package main

import (
	"strings"

	"github.com/emersion/go-ical"
)

// textMatches applies a text-match element: a comparison under its match-type, which ignores case
// unless the collation is i;octet, inverted by negate-condition.
func textMatches(test *element, value string) bool {
	wanted := test.Text
	if test.Attributes["collation"] != "i;octet" {
		wanted, value = strings.ToLower(wanted), strings.ToLower(value)
	}
	var matched bool
	switch test.Attributes["match-type"] {
	case "equals":
		matched = value == wanted
	case "starts-with":
		matched = strings.HasPrefix(value, wanted)
	case "ends-with":
		matched = strings.HasSuffix(value, wanted)
	default:
		matched = strings.Contains(value, wanted)
	}
	return matched != (test.Attributes["negate-condition"] == "yes")
}

// A candidate is one property of a component or one field of a card, which a prop-filter tests.
type candidate struct {
	value      string
	parameters map[string][]string
}

// propertyMatches applies a prop-filter to the properties of its name. It passes when one of them
// passes the filter's tests, or with is-not-defined when the object has no property of that name.
func propertyMatches(propFilter *element, candidates []candidate, requiresAll bool) bool {
	if propFilter.child("is-not-defined") != nil {
		return len(candidates) == 0
	}
	for _, tested := range candidates {
		passed, total := 0, 0
		for _, test := range propFilter.Children {
			isPassed := false
			switch test.Name.Local {
			case "text-match":
				isPassed = textMatches(test, tested.value)
			case "param-filter":
				// A param-filter passes when one value of its parameter passes its text-match, or
				// with is-not-defined when the property has no value for the parameter.
				values := tested.parameters[strings.ToUpper(test.Attributes["name"])]
				valueTest := test.child("text-match")
				isAbsent := test.child("is-not-defined") != nil
				isPassed = isAbsent && len(values) == 0
				for _, parameter := range values {
					isPassed = isPassed || (!isAbsent && (valueTest == nil || textMatches(valueTest, parameter)))
				}
			default:
				continue
			}
			total++
			if isPassed {
				passed++
			}
		}
		if passes(requiresAll, passed, total) {
			return true
		}
	}
	return false
}

// passes combines the results of a filter's tests: all of them when the filter requires all, and
// otherwise any of them. A filter without tests passes.
func passes(requiresAll bool, passed, total int) bool {
	if requiresAll {
		return passed == total
	}
	return total == 0 || passed > 0
}

// componentMatches applies a comp-filter element's tests to a component of the name it selects.
func componentMatches(filter *element, component *ical.Component) bool {
	for _, test := range filter.Children {
		matched := true
		switch test.Name.Local {
		case "prop-filter":
			var candidates []candidate
			for _, property := range component.Props.Values(strings.ToUpper(test.Attributes["name"])) {
				candidates = append(candidates, candidate{property.Value, property.Params})
			}
			matched = propertyMatches(test, candidates, true)
		case "comp-filter":
			// A nested filter passes when one child of its name passes, or with is-not-defined
			// when the component has no child of that name.
			isAbsent := test.child("is-not-defined") != nil
			matched = isAbsent
			for _, child := range component.Children {
				if child.Name == strings.ToUpper(test.Attributes["name"]) {
					matched = !isAbsent && (matched || componentMatches(test, child))
				}
			}
		}
		if !matched {
			return false
		}
	}
	return true
}
