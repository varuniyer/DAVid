package main

import (
	"slices"
	"strings"
	"time"
)

// A timeRange is a query's time-range element, in which a nil start or end leaves that side unbounded.
type timeRange struct{ start, end *time.Time }

// readTimeRanges adds every time-range element under the filter to ranges, and it fails for a
// start or an end in another form than a UTC date-time.
func readTimeRanges(filter *element, ranges map[*element]timeRange) error {
	if filter == nil {
		return nil
	}
	for _, child := range filter.Children {
		if child.Name.Local != "time-range" {
			if err := readTimeRanges(child, ranges); err != nil {
				return err
			}
			continue
		}
		var queried timeRange
		for name, bound := range map[string]**time.Time{"start": &queried.start, "end": &queried.end} {
			if text, isStated := child.Attributes[name]; isStated {
				moment, err := time.Parse("20060102T150405Z", text)
				if err != nil {
					return err
				}
				*bound = &moment
			}
		}
		ranges[child] = queried
	}
	return nil
}

func (queried timeRange) startsBefore(moment time.Time) bool {
	return queried.start == nil || queried.start.Before(moment)
}
func (queried timeRange) startsBy(moment time.Time) bool {
	return queried.start == nil || !queried.start.After(moment)
}
func (queried timeRange) endsAfter(moment time.Time) bool {
	return queried.end == nil || queried.end.After(moment)
}
func (queried timeRange) endsFrom(moment time.Time) bool {
	return queried.end == nil || !queried.end.Before(moment)
}

// overlaps applies RFC 4791 section 9.9's rule for a component that lasts from start to end, where
// equal times mean an instant.
func (queried timeRange) overlaps(start, end time.Time) bool {
	if end.After(start) {
		return queried.startsBefore(end) && queried.endsAfter(start)
	}
	return queried.startsBy(start) && queried.endsAfter(start)
}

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

var propertiesOfOtherTypes = []string{"ATTACH", "GEO", "PERCENT-COMPLETE", "PRIORITY", "COMPLETED", "DTEND", "DUE", "DTSTART", "DURATION", "FREEBUSY",
	"TZOFFSETFROM", "TZOFFSETTO", "TZURL", "ATTENDEE", "ORGANIZER", "RECURRENCE-ID", "URL", "EXDATE", "RDATE", "RRULE", "REPEAT", "TRIGGER",
	"CREATED", "DTSTAMP", "LAST-MODIFIED", "SEQUENCE"}

// A candidate is one property of a component or one field of a card, which a prop-filter tests.
// Its moment is the time of a property whose value is a date or a date-time.
type candidate struct {
	value      string
	parameters map[string][]string
	moment     *time.Time
}

// propertyMatches applies a prop-filter to the properties of its name. It passes when one of them
// passes the filter's tests, or with is-not-defined when the object has no property of that name.
func propertyMatches(propertyFilter *element, candidates []candidate, requiresAll bool, ranges map[*element]timeRange) bool {
	if propertyFilter.child("is-not-defined") != nil {
		return len(candidates) == 0
	}
	for _, tested := range candidates {
		passed, total := 0, 0
		for _, test := range propertyFilter.Children {
			isPassed := false
			switch test.Name.Local {
			case "text-match":
				isPassed = textMatches(test, tested.value)
			case "time-range":
				isPassed = tested.moment != nil && ranges[test].overlaps(*tested.moment, *tested.moment)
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

// componentMatches applies a comp-filter element's tests to a component of the name it selects, which
// its parent holds beside the siblings.
func componentMatches(filter *element, subject *component, siblings []*component, ranges map[*element]timeRange) (bool, error) {
	for _, test := range filter.Children {
		matched := true
		switch test.Name.Local {
		case "time-range":
			// The component, or one occurrence of its recurrence, overlaps the range.
			queried := ranges[test]
			times := map[string]time.Time{}
			startIsDate := false
			for _, name := range []string{"DTSTART", "DTEND", "DUE", "COMPLETED", "CREATED"} {
				if line := subject.first(name); line != nil {
					moment, err := line.time()
					if err != nil {
						return false, err
					}
					times[name] = moment
					startIsDate = startIsDate || (name == "DTSTART" && line.valueParameter() == "DATE")
				}
			}
			start, hasStart := times["DTSTART"]
			due, hasDue := times["DUE"]
			completed, hasCompleted := times["COMPLETED"]
			created, hasCreated := times["CREATED"]
			switch {
			case hasStart:
				// Without DTEND, DUE, or DURATION, a date lasts its day and a date-time is an instant.
				end := start
				if startIsDate {
					end = start.Add(24 * time.Hour)
				}
				if line := subject.first("DURATION"); line != nil {
					duration, err := readDuration(line.value)
					if err != nil {
						return false, err
					}
					end = start.Add(duration)
				}
				if hasDue {
					end = due
				}
				if stated, hasEnd := times["DTEND"]; hasEnd {
					end = stated
				}
				// The component recurs at its start, at each RDATE, and at each occurrence of its RRULE. An
				// EXDATE removes the time it names, and a sibling removes the time its RECURRENCE-ID names.
				added, removed := []time.Time{start}, []time.Time{}
				isReplacement := subject.first("RECURRENCE-ID") != nil
				for _, searchedComponent := range append([]*component{subject}, siblings...) {
					for _, line := range searchedComponent.lines {
						var list *[]time.Time
						switch {
						case searchedComponent == subject && line.name == "RDATE":
							list = &added
						case searchedComponent == subject && line.name == "EXDATE", searchedComponent != subject && searchedComponent.name == subject.name && !isReplacement && line.name == "RECURRENCE-ID":
							list = &removed
						default:
							continue
						}
						listed, err := line.times()
						if err != nil {
							return false, err
						}
						*list = append(*list, listed...)
					}
				}
				duration := end.Sub(start)
				overlapping := func(occurrence time.Time) bool {
					return !slices.ContainsFunc(removed, occurrence.Equal) && queried.overlaps(occurrence, occurrence.Add(duration))
				}
				matched = slices.ContainsFunc(added, overlapping)
				if line := subject.first("RRULE"); line != nil && !matched && !isReplacement {
					// docs/recurrence.md gives the form of UNTIL beside each start.
					startLayout := utcLayout
					if startLine := subject.first("DTSTART"); startIsDate {
						startLayout = dateLayout
					} else if startLine.parameters["TZID"] == nil && !strings.HasSuffix(startLine.value, "Z") {
						startLayout = localLayout
					}
					rule, err := readRecurrenceRule(line.value, startLayout)
					if err != nil {
						return false, err
					}
					if err := rule.occurrences(start, duration, queried, func(occurrence time.Time) bool {
						matched = overlapping(occurrence)
						return !matched
					}); err != nil {
						return false, err
					}
				}
			case subject.name != "VTODO":
				matched = false
			// The remaining cases are RFC 4791 section 9.9's rows for a VTODO that has no DTSTART,
			// of which a VTODO with none of the three times matches every range.
			case hasDue:
				matched = queried.startsBefore(due) && queried.endsFrom(due)
			case hasCompleted && hasCreated:
				matched = (queried.startsBy(created) || queried.startsBy(completed)) &&
					(queried.endsFrom(created) || queried.endsFrom(completed))
			case hasCompleted:
				matched = queried.startsBy(completed) && queried.endsFrom(completed)
			case hasCreated:
				matched = queried.endsAfter(created)
			}
		case "prop-filter":
			var candidates []candidate
			name := strings.ToUpper(test.Attributes["name"])
			for _, line := range subject.all(name) {
				tested := candidate{value: line.value, parameters: line.parameters}
				// A VALUE parameter names the type of a value, and each other value has the type of its property.
				if types := line.parameters["VALUE"]; slices.ContainsFunc(types, func(named string) bool { return strings.EqualFold(named, "TEXT") }) ||
					(types == nil && !slices.Contains(propertiesOfOtherTypes, name)) {
					tested.value = unescapeText(line.value)
				}
				if moment, err := line.time(); err == nil {
					tested.moment = &moment
				}
				candidates = append(candidates, tested)
			}
			matched = propertyMatches(test, candidates, true, ranges)
		case "comp-filter":
			// A nested filter passes when one child of its name passes, or with is-not-defined
			// when the component has no child of that name.
			isAbsent := test.child("is-not-defined") != nil
			matched = isAbsent
			for _, child := range subject.children {
				if child.name == strings.ToUpper(test.Attributes["name"]) {
					passed, err := componentMatches(test, child, subject.children, ranges)
					if err != nil {
						return false, err
					}
					matched = !isAbsent && (matched || passed)
				}
			}
		}
		if !matched {
			return false, nil
		}
	}
	return true, nil
}
