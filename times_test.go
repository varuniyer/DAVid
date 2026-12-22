package main

import (
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func TestLocalTimeFollowsRFC5545(t *testing.T) {
	for _, tested := range []struct{ zone, local, utc string }{
		{"America/New_York", "20260308T023000", "20260308T073000Z"},
		{"America/New_York", "20261101T013000", "20261101T053000Z"},
		{"Europe/London", "20260329T013000", "20260329T013000Z"},
		{"Europe/London", "20261025T013000", "20261025T003000Z"},
		{"Europe/London", "20261025T100000", "20261025T100000Z"},
		{"Australia/Sydney", "20261004T023000", "20261003T163000Z"},
		{"Australia/Sydney", "20260405T023000", "20260404T153000Z"},
		{"Asia/Kolkata", "20260101T053000", "20260101T000000Z"},
	} {
		moment, err := contentLine{value: tested.local, parameters: map[string][]string{"TZID": {tested.zone}}}.time()
		if err != nil || moment.UTC().Format("20060102T150405Z") != tested.utc {
			t.Errorf("%s in %s read as %v, %v", tested.local, tested.zone, moment.UTC(), err)
		}
	}
}

// Go gives a local time that a zone has twice or skips either of two instants, so the comparison
// leaves out the six days of 2026 on which one of the zones changes its offset.
func TestTimesAgreeWithGoICal(t *testing.T) {
	compared := 0
	for _, zone := range []string{"", "America/New_York", "Europe/London", "Australia/Sydney"} {
		for naive := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); naive.Year() == 2026; naive = naive.Add(30 * time.Minute) {
			for _, layout := range []string{"20060102", "20060102T150405", "20060102T150405Z"} {
				line := contentLine{value: naive.Format(layout), parameters: map[string][]string{}}
				libraryProperty := ical.Prop{Name: "DTSTART", Value: line.value, Params: ical.Params{}}
				if layout == "20060102" {
					line.parameters["VALUE"] = []string{"DATE"}
					libraryProperty.Params.Set("VALUE", "DATE")
				}
				if zone != "" {
					line.parameters["TZID"] = []string{zone}
					libraryProperty.Params.Set("TZID", zone)
				}
				if strings.Contains("20260308 20261101 20260329 20261025 20261004 20260405", naive.Format("20060102")) {
					continue
				}
				compared++
				moment, err := line.time()
				libraryTime, libraryError := libraryProperty.DateTime(time.UTC)
				if err != nil || libraryError != nil || !moment.Equal(libraryTime) {
					t.Fatalf("%s in %q read as %v, %v and go-ical read %v, %v", line.value, zone, moment, err, libraryTime, libraryError)
				}
			}
		}
	}
	// Both readers refuse a value of another type than its line's VALUE parameter names.
	for _, tested := range []struct{ value, parameter string }{
		{"20260105", ""}, {"20260105", "DATE-TIME"}, {"20260105T090000", "DATE"}, {"20260105T090000Z", "DATE"},
	} {
		line := contentLine{name: "DTSTART", value: tested.value, parameters: map[string][]string{}}
		libraryProperty := ical.Prop{Name: "DTSTART", Value: tested.value, Params: ical.Params{}}
		if tested.parameter != "" {
			line.parameters["VALUE"] = []string{tested.parameter}
			libraryProperty.Params.Set("VALUE", tested.parameter)
		}
		moment, err := line.time()
		libraryTime, libraryError := libraryProperty.DateTime(time.UTC)
		if err == nil || libraryError == nil {
			t.Errorf("%s of the type %q read as %v, %v and go-ical read %v, %v", tested.value, tested.parameter, moment, err, libraryTime, libraryError)
		}
	}
	// A list holds values of one type, and a period stands under VALUE=PERIOD.
	for _, tested := range []struct {
		value, parameter string
		count            int
	}{
		{"20260105,20260106", "DATE", 2}, {"20260105T090000Z,20260106T090000", "", 2}, {"20260105T090000Z/PT1H,20260106T090000Z/20260106T100000Z", "PERIOD", 2},
		{"20260105,20260106T090000Z", "DATE", 0}, {"20260105T090000Z,20260106", "", 0}, {"20260105T090000Z/PT1H", "", 0}, {"20260105/P1D", "PERIOD", 0},
		{"20260105T090000Z", "PERIOD", 0}, {"20260105T090000Z", "TEXT", 0},
	} {
		line := contentLine{name: "RDATE", value: tested.value, parameters: map[string][]string{}}
		if tested.parameter != "" {
			line.parameters["VALUE"] = []string{tested.parameter}
		}
		if times, err := line.times(); len(times) != tested.count || (err == nil) != (tested.count > 0) {
			t.Errorf("%s of the type %q read as %v, %v", tested.value, tested.parameter, times, err)
		}
	}
	t.Logf("%d times agree with go-ical", compared)
}

func TestDurationsAgreeWithGoICal(t *testing.T) {
	randomSource := rand.New(rand.NewSource(1))
	texts := []string{"P1W", "-PT15M", "P1DT2H30M", "+P2D", "PT0S", "P15DT5H0M20S"}
	for count := 0; count < 500; count++ {
		text := []string{"", "-", "+"}[randomSource.Intn(3)] + "P"
		if randomSource.Intn(2) == 0 {
			text += string(rune('0'+randomSource.Intn(10))) + "D"
		}
		if clock := randomSource.Intn(8); clock > 0 {
			// 5 stands for hours and seconds, a form outside the grammar, and 7 adds the minutes.
			if clock == 5 {
				clock = 7
			}
			text += "T"
			for index, unit := range "HMS" {
				if clock&(1<<index) != 0 {
					text += string(rune('1'+randomSource.Intn(9))) + string(rune('0'+randomSource.Intn(10))) + string(unit)
				}
			}
		}
		if text[len(text)-1] != 'P' {
			texts = append(texts, text)
		}
	}
	for _, text := range texts {
		duration, err := readDuration(text)
		libraryDuration, libraryError := (&ical.Prop{Name: "DURATION", Value: text}).Duration()
		if err != nil || libraryError != nil || duration != libraryDuration {
			t.Fatalf("%s read as %v, %v and go-ical read %v, %v", text, duration, err, libraryDuration, libraryError)
		}
	}
	for _, text := range []string{"", "1D", "P", "PT", "P1", "P1X", "PD", "P1H", "PT1D", "P1DT", "PT1H30S", "PT1M1H", "PT1H1H", "P1W1D", "P1WT1H", "P1D1D", "P-1D", "PT1.5H", "P1D "} {
		if duration, err := readDuration(text); err == nil {
			t.Errorf("%q read as %v", text, duration)
		}
	}
}
