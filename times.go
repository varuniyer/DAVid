package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	// The embedded time zone database resolves a TZID on a machine that has none.
	_ "time/tzdata"
)

// localTime returns the instant of a local time that fields holds in UTC's fields. RFC 5545 section 3.3.5
// gives a local time that a zone has twice its first instant, and one that it skips the offset before the gap.
func localTime(fields time.Time, location *time.Location) time.Time {
	_, before := fields.Add(-24 * time.Hour).In(location).Zone()
	first := fields.Add(-time.Duration(before) * time.Second)
	_, after := first.In(location).Zone()
	later := fields.Add(-time.Duration(after) * time.Second)
	if _, offset := later.In(location).Zone(); after != before && offset == after {
		return later.In(location)
	}
	return first.In(location)
}

// A DATE, a DATE-TIME in UTC, and a DATE-TIME that is a local time have these layouts.
const dateLayout, utcLayout, localLayout = "20060102", "20060102T150405Z", "20060102T150405"

// readTime takes the offset of a DATE-TIME without Z from the location.
func readTime(text string, location *time.Location) (time.Time, error) {
	if moment, err := time.Parse(utcLayout, text); err == nil {
		return moment, nil
	}
	fields, err := time.Parse(localLayout, text)
	return localTime(fields, location), err
}

// valueParameter returns the VALUE parameter of a line that holds times, which is DATE-TIME on a line without one.
func (line contentLine) valueParameter() string {
	if named := line.parameters["VALUE"]; len(named) > 0 {
		return strings.ToUpper(named[0])
	}
	return "DATE-TIME"
}

// times returns one time for each value between the line's commas.
func (line contentLine) times() ([]time.Time, error) {
	location := time.UTC
	if zone := line.parameters["TZID"]; len(zone) > 0 {
		var err error
		if location, err = time.LoadLocation(zone[0]); err != nil {
			return nil, err
		}
	}
	var times []time.Time
	for _, item := range strings.Split(line.value, ",") {
		var moment time.Time
		var err error
		switch line.valueParameter() {
		case "DATE":
			moment, err = time.Parse(dateLayout, item)
		case "DATE-TIME":
			moment, err = readTime(item, location)
		case "PERIOD":
			start, end, _ := strings.Cut(item, "/")
			moment, err = readTime(start, location)
			if _, endError := readTime(end, location); err == nil && endError != nil {
				_, err = readDuration(end)
			}
		default:
			err = fmt.Errorf("%s is a type without a time.", line.valueParameter())
		}
		if err != nil {
			return nil, err
		}
		times = append(times, moment)
	}
	return times, nil
}

// time reads the line's value as one DATE or DATE-TIME.
func (line contentLine) time() (time.Time, error) {
	times, err := line.times()
	if err != nil || len(times) != 1 {
		return time.Time{}, fmt.Errorf("%s holds another value than one date or date-time: %v", line.name, err)
	}
	return times[0], nil
}

// durationTime and durationForm are the grammar of RFC 5545 section 3.3.6, which docs/readers.md states.
// Each group holds one count with its unit.
const durationTime = `T(?:(\d+H)(?:(\d+M)(\d+S)?)?|(\d+M)(\d+S)?|(\d+S))`

var durationForm = regexp.MustCompile(`^[+-]?P(?:(\d+W)|(\d+D)(?:` + durationTime + `)?|` + durationTime + `)$`)

// readDuration reads a DURATION such as P1W, -PT15M, or P1DT2H30M.
func readDuration(text string) (time.Duration, error) {
	counts := durationForm.FindStringSubmatch(text)
	if counts == nil {
		return 0, fmt.Errorf("%q is a duration of another form than P1DT2H30M.", text)
	}
	lengths := map[byte]time.Duration{'W': 7 * 24 * time.Hour, 'D': 24 * time.Hour, 'H': time.Hour, 'M': time.Minute, 'S': time.Second}
	var total time.Duration
	for _, counted := range counts[1:] {
		if counted != "" {
			count, err := strconv.Atoi(counted[:len(counted)-1])
			if err != nil {
				return 0, err
			}
			total += time.Duration(count) * lengths[counted[len(counted)-1]]
		}
	}
	if strings.HasPrefix(text, "-") {
		total = -total
	}
	return total, nil
}
