package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// frequencies holds FREQ's values from the shortest period, and a rule's frequency is an index in it.
// The first three indexes also number the seconds, the minutes, and the hours of an occurrence.
var frequencies = []string{"SECONDLY", "MINUTELY", "HOURLY", "DAILY", "WEEKLY", "MONTHLY", "YEARLY"}

const (
	secondly = iota
	minutely
	hourly
	daily
	weekly
	monthly
	yearly
)

// periodSeconds holds the length of each frequency's period up to a week.
var periodSeconds = []int64{1, 60, 3600, 86400, 7 * 86400}

// weekdayNames holds BYDAY's and WKST's values at the index of their time.Weekday.
var weekdayNames = []string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// listLimits holds the least and the greatest number of each rule part that is a list of numbers. A
// part whose least number is negative counts its negative numbers from the end, and its numbers are nonzero.
var listLimits = map[string][2]int{
	"BYMONTH": {1, 12}, "BYWEEKNO": {-53, 53}, "BYYEARDAY": {-366, 366}, "BYMONTHDAY": {-31, 31},
	"BYHOUR": {0, 23}, "BYMINUTE": {0, 59}, "BYSECOND": {0, 60}, "BYSETPOS": {-366, 366},
}

// An ordinalWeekday is one BYDAY value, whose ordinal is nil for every such weekday.
type ordinalWeekday struct {
	ordinal *int
	weekday time.Weekday
}

// A recurrenceRule is an RRULE value of RFC 5545 section 3.3.10. Its lists hold the parts that
// listLimits names, and its count and its until are nil without COUNT and UNTIL.
type recurrenceRule struct {
	frequency, interval int
	count               *int
	until               *time.Time
	weekStart           time.Weekday
	lists               map[string][]int
	weekdays            []ordinalWeekday
}

// readRecurrenceRule reads the RRULE value of a component whose start has the layout, which UNTIL shares.
func readRecurrenceRule(text string, startLayout string) (recurrenceRule, error) {
	rule := recurrenceRule{interval: 1, weekStart: time.Monday, lists: map[string][]int{}}
	invalid := fmt.Errorf("The recurrence rule %q has another form than RFC 5545 section 3.3.10 gives.", text)
	seen := map[string]bool{}
	for _, part := range strings.Split(strings.ToUpper(text), ";") {
		name, value, _ := strings.Cut(part, "=")
		if seen[name] {
			return rule, invalid
		}
		seen[name] = true
		number, err := strconv.Atoi(value)
		limit, isList := listLimits[name]
		switch {
		case name == "FREQ" && slices.Contains(frequencies, value):
			rule.frequency = slices.Index(frequencies, value)
		case name == "INTERVAL" && err == nil && number > 0:
			rule.interval = number
		case name == "COUNT" && err == nil && number > 0:
			rule.count = &number
		case name == "UNTIL":
			until, err := time.Parse(startLayout, value)
			if err != nil {
				return rule, invalid
			}
			rule.until = &until
		case name == "WKST" && slices.Contains(weekdayNames, value):
			rule.weekStart = time.Weekday(slices.Index(weekdayNames, value))
		case name == "BYDAY":
			for _, item := range strings.Split(value, ",") {
				weekday := item[max(len(item)-2, 0):]
				if !slices.Contains(weekdayNames, weekday) {
					return rule, invalid
				}
				listed := ordinalWeekday{weekday: time.Weekday(slices.Index(weekdayNames, weekday))}
				if len(item) > 2 {
					// A year holds as many of one weekday as it holds weeks, so an ordinal has BYWEEKNO's limits.
					ordinal, err := strconv.Atoi(item[:len(item)-2])
					if weekLimit := listLimits["BYWEEKNO"]; err != nil || ordinal == 0 || ordinal < weekLimit[0] || ordinal > weekLimit[1] {
						return rule, invalid
					}
					listed.ordinal = &ordinal
				}
				rule.weekdays = append(rule.weekdays, listed)
			}
		case isList:
			for _, item := range strings.Split(value, ",") {
				member, err := strconv.Atoi(item)
				if err != nil || member < limit[0] || member > limit[1] || (member == 0 && limit[0] < 0) {
					return rule, invalid
				}
				rule.lists[name] = append(rule.lists[name], member)
			}
		default:
			return rule, invalid
		}
	}
	// docs/recurrence.md states the forms of a rule, and each test here is for a form outside them.
	if !seen["FREQ"] || (seen["COUNT"] && seen["UNTIL"]) || (seen["BYWEEKNO"] && rule.frequency != yearly) ||
		(seen["BYMONTHDAY"] && rule.frequency == weekly) || (seen["BYYEARDAY"] && rule.frequency >= daily && rule.frequency <= monthly) ||
		(seen["BYSETPOS"] && len(rule.lists) == 1 && !seen["BYDAY"]) ||
		((rule.frequency < monthly || seen["BYWEEKNO"]) && slices.ContainsFunc(rule.weekdays, func(listed ordinalWeekday) bool { return listed.ordinal != nil })) {
		return rule, invalid
	}
	if startLayout == dateLayout {
		delete(rule.lists, "BYHOUR")
		delete(rule.lists, "BYMINUTE")
		delete(rule.lists, "BYSECOND")
	}
	return rule, nil
}

// occurrences calls visit, in order, with each occurrence from start on that overlaps the range when
// it lasts as long as lasting. It ends when visit returns false, the rule ends, or the range does, and
// it fails for a rule that takes more than 200,000 periods and days to get there.
func (rule recurrenceRule) occurrences(start time.Time, lasting time.Duration, queried timeRange, visit func(time.Time) bool) error {
	earliest := start
	if queried.start != nil {
		earliest = queried.start.Add(-lasting)
	}
	fieldsOf := func(moment time.Time) time.Time {
		return time.Date(moment.Year(), moment.Month(), moment.Day(), moment.Hour(), moment.Minute(), moment.Second(), 0, time.UTC)
	}
	first := fieldsOf(start)

	// A rule without a part that selects days takes them from the start, as RFC 5545 section 3.3.10 says of
	// information that the rule leaves out. BYWEEKNO alone selects weeks, so the weekday is the start's.
	lists, weekdays := maps.Clone(rule.lists), rule.weekdays
	isYearOfAllMonths := rule.frequency == yearly && len(lists["BYMONTH"]) == 0
	switch {
	case len(lists["BYYEARDAY"])+len(lists["BYMONTHDAY"])+len(weekdays) > 0:
	case rule.frequency == weekly || len(lists["BYWEEKNO"]) > 0:
		weekdays = []ordinalWeekday{{weekday: first.Weekday()}}
	case rule.frequency >= monthly:
		lists["BYMONTHDAY"] = []int{first.Day()}
		if isYearOfAllMonths {
			lists["BYMONTH"] = []int{int(first.Month())}
		}
	}
	// timeLists holds the seconds, minutes, and hours of an occurrence, which a period longer than the
	// unit takes from the start when the rule's list for the unit is empty.
	timeLists := [3][]int{lists["BYSECOND"], lists["BYMINUTE"], lists["BYHOUR"]}
	for unit, ofStart := range []int{first.Second(), first.Minute(), first.Hour()} {
		if timeLists[unit] = slices.Compact(slices.Sorted(slices.Values(timeLists[unit]))); len(timeLists[unit]) == 0 && rule.frequency > unit {
			timeLists[unit] = []int{ofStart}
		}
	}

	// selects reports whether the list of the name is empty or holds the number, counted from the start
	// or from the end of a month, a year, or a year's weeks of the length.
	selects := func(name string, number, length int) bool {
		return len(lists[name]) == 0 || slices.Contains(lists[name], number) || slices.Contains(lists[name], number-length-1)
	}
	dayMatches := func(day time.Time) bool {
		year, month, monthDay := day.Date()
		monthLength := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
		yearLength := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC).YearDay()
		if !selects("BYMONTH", int(month), 12) || !selects("BYYEARDAY", day.YearDay(), yearLength) || !selects("BYMONTHDAY", monthDay, monthLength) {
			return false
		}
		if len(lists["BYWEEKNO"]) > 0 {
			// weekOne returns the first day of a year's week 1, the first week with four or more days of the year.
			weekOne := func(year int) time.Time {
				january := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
				return january.AddDate(0, 0, 3-(int(january.Weekday())-int(rule.weekStart)+10)%7)
			}
			weekYear := year + 1
			for day.Before(weekOne(weekYear)) {
				weekYear--
			}
			if !selects("BYWEEKNO", int(day.Sub(weekOne(weekYear)).Hours())/168+1, int(weekOne(weekYear+1).Sub(weekOne(weekYear)).Hours())/168) {
				return false
			}
		}
		// An ordinal counts the weekdays of the month, or of the year under YEARLY without BYMONTH.
		position, length := monthDay-1, monthLength
		if isYearOfAllMonths {
			position, length = day.YearDay()-1, yearLength
		}
		return len(weekdays) == 0 || slices.ContainsFunc(weekdays, func(listed ordinalWeekday) bool {
			return listed.weekday == day.Weekday() &&
				(listed.ordinal == nil || *listed.ordinal == position/7+1 || *listed.ordinal == -((length-1-position)/7+1))
		})
	}

	// base is the start of the period that holds the start, for a frequency whose period has a fixed
	// length, and step is the seconds from one period of the rule to the next.
	floorModulo := func(dividend, divisor int64) int64 { return (dividend%divisor + divisor) % divisor }
	var base, step int64
	months := rule.interval
	if rule.frequency == yearly {
		months *= 12
	}
	if rule.frequency < monthly {
		step = periodSeconds[rule.frequency] * int64(rule.interval)
		base = first.Unix() - floorModulo(first.Unix(), min(periodSeconds[rule.frequency], periodSeconds[daily]))
		if rule.frequency == weekly {
			base -= periodSeconds[daily] * int64((int(first.Weekday())-int(rule.weekStart)+7)%7)
		}
	}
	// A rule without COUNT starts two periods and a day before the period that holds earliest.
	index := 0
	if target := fieldsOf(earliest.In(start.Location())).AddDate(0, 0, -1); rule.count == nil && target.After(first) {
		if rule.frequency < monthly {
			index = int((target.Unix()-base)/step) - 1
		} else {
			index = ((target.Year()-first.Year())*12+int(target.Month())-int(first.Month()))/months - 1
		}
		index = max(index, 0)
	}

	// Every period that holds an occurrence of the range starts by end, which is a day after the local
	// time of the range's end or of UNTIL, whichever is earlier.
	var end *time.Time
	for _, bound := range []*time.Time{queried.end, rule.until} {
		if bound != nil {
			if bounded := fieldsOf(bound.In(start.Location())).AddDate(0, 0, 1); end == nil || bounded.Before(*end) {
				end = &bounded
			}
		}
	}
	stepsLeft := 200000
	for visited := 0; stepsLeft > 0; index++ {
		var from, to time.Time
		seconds := base + int64(index)*step
		period := time.Unix(seconds, 0).UTC()
		switch rule.frequency {
		case yearly:
			from = time.Date(first.Year(), time.Month(1+index*months), 1, 0, 0, 0, 0, time.UTC)
			to = from.AddDate(1, 0, 0)
		case monthly:
			from = time.Date(first.Year(), first.Month()+time.Month(index*months), 1, 0, 0, 0, 0, time.UTC)
			to = from.AddDate(0, 1, 0)
		case weekly:
			from, to = period, period.AddDate(0, 0, 7)
		default:
			from = time.Date(period.Year(), period.Month(), period.Day(), 0, 0, 0, 0, time.UTC)
			to = from.AddDate(0, 0, 1)
		}
		if end != nil && from.After(*end) {
			return nil
		}
		// listsOfPeriod holds the seconds, minutes, and hours of the period's occurrences. A period shorter than a day
		// whose day, hour, or minute the rule leaves out is followed by the first period after that day, hour, or minute.
		listsOfPeriod := timeLists
		var skipped *int64
		if rule.frequency < daily && !dayMatches(from) {
			skipped = &periodSeconds[daily]
		}
		ofPeriod := []int{period.Second(), period.Minute(), period.Hour()}
		for unit := hourly; unit >= rule.frequency && skipped == nil; unit-- {
			if len(timeLists[unit]) > 0 && !slices.Contains(timeLists[unit], ofPeriod[unit]) {
				skipped = &periodSeconds[unit]
			}
			listsOfPeriod[unit] = []int{ofPeriod[unit]}
		}
		if skipped != nil {
			index += int((*skipped-floorModulo(seconds, *skipped)+step-1)/step) - 1
			stepsLeft--
			continue
		}
		var localTimes []time.Time
		for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
			stepsLeft--
			if !dayMatches(day) {
				continue
			}
			for _, hour := range listsOfPeriod[hourly] {
				for _, minute := range listsOfPeriod[minutely] {
					for _, second := range listsOfPeriod[secondly] {
						localTimes = append(localTimes, day.Add(time.Duration(hour*3600+minute*60+second)*time.Second))
					}
				}
			}
		}
		for position, local := range localTimes {
			if positions := lists["BYSETPOS"]; local.Before(first) ||
				(len(positions) > 0 && !slices.Contains(positions, position+1) && !slices.Contains(positions, position-len(localTimes))) {
				continue
			}
			occurrence := localTime(local, start.Location())
			if (rule.until != nil && occurrence.After(*rule.until)) || (!occurrence.Before(earliest) && !visit(occurrence)) {
				return nil
			}
			if visited++; rule.count != nil && visited == *rule.count {
				return nil
			}
		}
	}
	return errors.New("The recurrence rule takes more periods than a query follows.")
}
