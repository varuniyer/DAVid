package main

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/teambition/rrule-go"
)

// occurrencesBetween returns the rule's occurrences from earliest to latest, as david's code and as
// rrule-go give them, and nil where david's code reaches its limit on the rule or leaves rrule-go out.
func occurrencesBetween(t *testing.T, text string, start, earliest, latest time.Time) (readerTimes, libraryTimes []time.Time) {
	rule, err := readRecurrenceRule(text, utcLayout)
	option, libraryError := rrule.StrToROption(text)
	if err != nil || libraryError != nil {
		t.Fatalf("%s read as %v, and rrule-go read %v", text, err, libraryError)
	}
	err = rule.occurrences(start, 0, timeRange{&earliest, &latest}, func(occurrence time.Time) bool {
		if !occurrence.After(latest) {
			readerTimes = append(readerTimes, occurrence)
		}
		return !occurrence.After(latest)
	})
	// The comparison takes a rule that has an occurrence up to latest, or one after it under a
	// frequency from DAILY up, which bounds the periods that rrule-go visits.
	if err != nil || (len(readerTimes) == 0 &&
		(rule.frequency < daily || rule.occurrences(start, 0, timeRange{start: &earliest}, func(time.Time) bool { return false }) != nil)) {
		return nil, nil
	}
	option.Dtstart = start
	libraryRule, libraryError := rrule.NewRRule(*option)
	if libraryError != nil {
		t.Fatalf("rrule-go refused %s: %v", text, libraryError)
	}
	return readerTimes, libraryRule.Between(earliest, latest, true)
}

func sameInstants(readerTimes, libraryTimes []time.Time) bool {
	return slices.EqualFunc(readerTimes, libraryTimes, func(readerTime, libraryTime time.Time) bool { return readerTime.Equal(libraryTime) })
}

// The table holds the rules of RFC 5545 section 3.8.5.3 with their starts in New York, and the
// occurrences that the RFC prints for some of them.
func TestRecurrenceExamplesOfRFC5545(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []struct{ start, rule, printed string }{
		{"19970902T090000", "FREQ=DAILY;COUNT=10", ""},
		{"19970902T090000", "FREQ=DAILY;UNTIL=19971224T000000Z", ""},
		{"19970902T090000", "FREQ=DAILY;INTERVAL=2", ""},
		{"19970902T090000", "FREQ=DAILY;INTERVAL=10;COUNT=5", "19970902T090000 19970912T090000 19970922T090000 19971002T090000 19971012T090000"},
		{"19980101T090000", "FREQ=YEARLY;UNTIL=20000131T140000Z;BYMONTH=1;BYDAY=SU,MO,TU,WE,TH,FR,SA", ""},
		{"19980101T090000", "FREQ=DAILY;UNTIL=20000131T140000Z;BYMONTH=1", ""},
		{"19970902T090000", "FREQ=WEEKLY;COUNT=10", ""},
		{"19970902T090000", "FREQ=WEEKLY;UNTIL=19971224T000000Z", ""},
		{"19970902T090000", "FREQ=WEEKLY;INTERVAL=2;WKST=SU", ""},
		{"19970902T090000", "FREQ=WEEKLY;UNTIL=19971007T000000Z;WKST=SU;BYDAY=TU,TH", ""},
		{"19970902T090000", "FREQ=WEEKLY;COUNT=10;WKST=SU;BYDAY=TU,TH", ""},
		{"19970901T090000", "FREQ=WEEKLY;INTERVAL=2;UNTIL=19971224T000000Z;WKST=SU;BYDAY=MO,WE,FR", ""},
		{"19970902T090000", "FREQ=WEEKLY;INTERVAL=2;COUNT=8;WKST=SU;BYDAY=TU,TH", "19970902T090000 19970904T090000 19970916T090000 19970918T090000 19970930T090000 19971002T090000 19971014T090000 19971016T090000"},
		{"19970905T090000", "FREQ=MONTHLY;COUNT=10;BYDAY=1FR", "19970905T090000 19971003T090000 19971107T090000 19971205T090000 19980102T090000 19980206T090000 19980306T090000 19980403T090000 19980501T090000 19980605T090000"},
		{"19970905T090000", "FREQ=MONTHLY;UNTIL=19971224T000000Z;BYDAY=1FR", "19970905T090000 19971003T090000 19971107T090000 19971205T090000"},
		{"19970907T090000", "FREQ=MONTHLY;INTERVAL=2;COUNT=10;BYDAY=1SU,-1SU", "19970907T090000 19970928T090000 19971102T090000 19971130T090000 19980104T090000 19980125T090000 19980301T090000 19980329T090000 19980503T090000 19980531T090000"},
		{"19970922T090000", "FREQ=MONTHLY;COUNT=6;BYDAY=-2MO", "19970922T090000 19971020T090000 19971117T090000 19971222T090000 19980119T090000 19980216T090000"},
		{"19970928T090000", "FREQ=MONTHLY;BYMONTHDAY=-3", "19970928T090000 19971029T090000 19971128T090000 19971229T090000 19980129T090000 19980226T090000"},
		{"19970902T090000", "FREQ=MONTHLY;COUNT=10;BYMONTHDAY=2,15", ""},
		{"19970930T090000", "FREQ=MONTHLY;COUNT=10;BYMONTHDAY=1,-1", "19970930T090000 19971001T090000 19971031T090000 19971101T090000 19971130T090000 19971201T090000 19971231T090000 19980101T090000 19980131T090000 19980201T090000"},
		{"19970910T090000", "FREQ=MONTHLY;INTERVAL=18;COUNT=10;BYMONTHDAY=10,11,12,13,14,15", "19970910T090000 19970911T090000 19970912T090000 19970913T090000 19970914T090000 19970915T090000 19990310T090000 19990311T090000 19990312T090000 19990313T090000"},
		{"19970902T090000", "FREQ=MONTHLY;INTERVAL=2;BYDAY=TU", ""},
		{"19970610T090000", "FREQ=YEARLY;COUNT=10;BYMONTH=6,7", "19970610T090000 19970710T090000 19980610T090000 19980710T090000 19990610T090000 19990710T090000 20000610T090000 20000710T090000 20010610T090000 20010710T090000"},
		{"19970310T090000", "FREQ=YEARLY;INTERVAL=2;COUNT=10;BYMONTH=1,2,3", "19970310T090000 19990110T090000 19990210T090000 19990310T090000 20010110T090000 20010210T090000 20010310T090000 20030110T090000 20030210T090000 20030310T090000"},
		{"19970101T090000", "FREQ=YEARLY;INTERVAL=3;COUNT=10;BYYEARDAY=1,100,200", "19970101T090000 19970410T090000 19970719T090000 20000101T090000 20000409T090000 20000718T090000 20030101T090000 20030410T090000 20030719T090000 20060101T090000"},
		{"19970519T090000", "FREQ=YEARLY;BYDAY=20MO", "19970519T090000 19980518T090000 19990517T090000"},
		{"19970512T090000", "FREQ=YEARLY;BYWEEKNO=20;BYDAY=MO", "19970512T090000 19980511T090000 19990517T090000"},
		{"19970313T090000", "FREQ=YEARLY;BYMONTH=3;BYDAY=TH", "19970313T090000 19970320T090000 19970327T090000 19980305T090000"},
		{"19970605T090000", "FREQ=YEARLY;BYDAY=TH;BYMONTH=6,7,8", ""},
		{"19970902T090000", "FREQ=MONTHLY;BYDAY=FR;BYMONTHDAY=13", "19980213T090000 19980313T090000 19981113T090000 19990813T090000 20001013T090000"},
		{"19970913T090000", "FREQ=MONTHLY;BYDAY=SA;BYMONTHDAY=7,8,9,10,11,12,13", "19970913T090000 19971011T090000 19971108T090000 19971213T090000 19980110T090000"},
		{"19961105T090000", "FREQ=YEARLY;INTERVAL=4;BYMONTH=11;BYDAY=TU;BYMONTHDAY=2,3,4,5,6,7,8", "19961105T090000 20001107T090000 20041102T090000"},
		{"19970904T090000", "FREQ=MONTHLY;COUNT=3;BYDAY=TU,WE,TH;BYSETPOS=3", "19970904T090000 19971007T090000 19971106T090000"},
		{"19970929T090000", "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-2", "19970929T090000 19971030T090000 19971127T090000 19971230T090000 19980129T090000"},
		{"19970902T090000", "FREQ=HOURLY;INTERVAL=3;UNTIL=19970902T170000Z", "19970902T090000 19970902T120000"},
		{"19970902T090000", "FREQ=MINUTELY;INTERVAL=15;COUNT=6", ""},
		{"19970902T090000", "FREQ=MINUTELY;INTERVAL=90;COUNT=4", "19970902T090000 19970902T103000 19970902T120000 19970902T133000"},
		{"19970902T090000", "FREQ=DAILY;BYHOUR=9,10,11,12,13,14,15,16;BYMINUTE=0,20,40", "19970902T090000 19970902T092000 19970902T094000 19970902T100000"},
		{"19970902T090000", "FREQ=MINUTELY;INTERVAL=20;BYHOUR=9,10,11,12,13,14,15,16", ""},
		{"19970805T090000", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=MO", "19970805T090000 19970810T090000 19970819T090000 19970824T090000"},
		{"19970805T090000", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=SU", "19970805T090000 19970817T090000 19970819T090000 19970831T090000"},
		{"20070115T090000", "FREQ=MONTHLY;BYMONTHDAY=15,30;COUNT=5", "20070115T090000 20070130T090000 20070215T090000 20070315T090000 20070330T090000"},
	} {
		start, err := readTime(example.start, newYork)
		if err != nil {
			t.Fatal(err)
		}
		latest := start.AddDate(12, 0, 0)
		if strings.Contains(example.rule, "FREQ=MINUTELY") {
			latest = start.AddDate(0, 0, 30)
		}
		readerTimes, libraryTimes := occurrencesBetween(t, example.rule, start, start, latest)
		if !sameInstants(readerTimes, libraryTimes) {
			t.Errorf("%s from %s gives %v, and rrule-go gives %v", example.rule, example.start, readerTimes, libraryTimes)
		}
		// A row without printed occurrences is compared with rrule-go alone.
		if example.printed == "" {
			continue
		}
		var printed []string
		for _, occurrence := range readerTimes[:min(len(readerTimes), len(strings.Fields(example.printed)))] {
			printed = append(printed, occurrence.Format("20060102T150405"))
		}
		if strings.Join(printed, " ") != example.printed {
			t.Errorf("%s from %s starts with %v, and the RFC prints %s", example.rule, example.start, printed, example.printed)
		}
	}
}

// The local starts and hours are from 04:00 on, so every occurrence is a local time that its zone has once.
func TestRecurrenceAgreesWithRRuleGo(t *testing.T) {
	randomSource := rand.New(rand.NewSource(1))
	var zones []*time.Location
	for _, name := range []string{"UTC", "America/New_York", "Europe/Berlin", "Australia/Sydney"} {
		zone, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		zones = append(zones, zone)
	}
	// occurrenceWindowHours holds the hours of occurrences that the test compares for each frequency.
	occurrenceWindowHours := []int{1, 24, 24 * 30, 24 * 800, 24 * 2000, 24 * 5000, 24 * 15000}
	compared, withOccurrences := 0, 0
	for count := 0; count < 5000; count++ {
		frequency := randomSource.Intn(len(frequencies))
		zone, earliestHour := zones[0], 0
		if frequency >= daily {
			zone, earliestHour = zones[randomSource.Intn(len(zones))], 4
		}
		start := time.Date(1997+randomSource.Intn(34), time.Month(1+randomSource.Intn(12)), 1+randomSource.Intn(31),
			earliestHour+randomSource.Intn(24-earliestHour), randomSource.Intn(60), randomSource.Intn(60), 0, zone)
		// The rule's parts are ones that RFC 5545 allows together under its frequency.
		parts := []string{"FREQ=" + frequencies[frequency]}
		list := func(name string, least, greatest, most int) {
			var numbers []string
			for length := 1 + randomSource.Intn(most); length > 0; length-- {
				number := fmt.Sprint(least + randomSource.Intn(greatest-least+1))
				if number != "0" || least == 0 {
					numbers = append(numbers, number)
				}
			}
			// A list holds each number once.
			slices.Sort(numbers)
			numbers = slices.Compact(numbers)
			if len(numbers) == 0 {
				numbers = []string{"1"}
			}
			parts = append(parts, name+"="+strings.Join(numbers, ","))
		}
		oneIn := func(outOf int) bool { return randomSource.Intn(outOf) == 0 }
		if oneIn(2) {
			parts = append(parts, fmt.Sprintf("INTERVAL=%d", 2+randomSource.Intn(3)))
		}
		switch randomSource.Intn(3) {
		case 0:
			parts = append(parts, fmt.Sprintf("COUNT=%d", 1+randomSource.Intn(40)))
		case 1:
			parts = append(parts, "UNTIL="+start.Add(time.Duration(randomSource.Int63n(int64(20*periodSeconds[min(frequency, weekly)]))+1)*5*time.Second).UTC().Format("20060102T150405Z"))
		}
		// Under WEEKLY, BYSETPOS comes with a week that starts on the start's weekday.
		weekStartsAtStart := frequency == weekly && oneIn(2)
		if weekStartsAtStart {
			parts = append(parts, "WKST="+weekdayNames[start.Weekday()])
		} else if oneIn(3) {
			parts = append(parts, "WKST="+weekdayNames[randomSource.Intn(7)])
		}
		selects := false
		if oneIn(3) {
			list("BYMONTH", 1, 12, 4)
		}
		hasWeekNumbers := frequency == yearly && oneIn(5)
		// BYWEEKNO comes with BYDAY and holds the weeks that lie in one year.
		if hasWeekNumbers {
			list("BYWEEKNO", 2, 51, 3)
		}
		if (frequency == yearly || frequency < daily) && !hasWeekNumbers && oneIn(5) {
			list("BYYEARDAY", -366, 366, 4)
			selects = true
		}
		if frequency != weekly && !hasWeekNumbers && oneIn(4) {
			list("BYMONTHDAY", -31, 31, 4)
			selects = true
		}
		if hasWeekNumbers || oneIn(3) {
			// A list has an ordinal on every weekday or on none, and an ordinal that every month reaches.
			ordinals := []string{""}
			if frequency >= monthly && !hasWeekNumbers && oneIn(2) {
				ordinals = []string{"1", "2", "3", "4", "-1", "-2", "-4"}
				if frequency == yearly && !slices.ContainsFunc(parts, func(part string) bool { return strings.HasPrefix(part, "BYMONTH=") }) {
					ordinals = append(ordinals, "20", "-10", "53")
				}
			}
			var days []string
			for length := 1 + randomSource.Intn(3); length > 0; length-- {
				days = append(days, ordinals[randomSource.Intn(len(ordinals))]+weekdayNames[randomSource.Intn(7)])
			}
			parts = append(parts, "BYDAY="+strings.Join(days, ","))
			selects = true
		}
		if oneIn(4) {
			list("BYHOUR", earliestHour, 23, 3)
			selects = true
		}
		if oneIn(4) {
			list("BYMINUTE", 0, 59, 3)
			selects = true
		}
		if oneIn(5) {
			list("BYSECOND", 0, 59, 2)
			selects = true
		}
		if selects && (frequency != weekly || weekStartsAtStart) && oneIn(3) {
			list("BYSETPOS", -3, 3, 2)
		}
		rule := strings.Join(parts, ";")
		// A rule without COUNT is also compared from a later time, which its expansion starts near.
		earliest := start
		if !strings.Contains(rule, "COUNT") && randomSource.Intn(2) == 0 {
			earliest = start.Add(time.Duration(randomSource.Intn(3*occurrenceWindowHours[frequency])) * time.Hour)
		}
		readerTimes, libraryTimes := occurrencesBetween(t, rule, start, earliest, earliest.Add(time.Duration(occurrenceWindowHours[frequency])*time.Hour))
		if !sameInstants(readerTimes, libraryTimes) {
			t.Errorf("%s from %v after %v gives %v, and rrule-go gives %v", rule, start, earliest, readerTimes, libraryTimes)
		}
		compared += len(readerTimes)
		if len(readerTimes) > 0 {
			withOccurrences++
		}
	}
	t.Logf("%d occurrences of %d rules agree with rrule-go", compared, withOccurrences)
}

// Each rule's occurrences are the ones that RFC 5545 gives it.
func TestRecurrenceFollowsRFC5545(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tested := range []struct{ start, rule, occurrences string }{
		{"19970512T090000", "FREQ=YEARLY;BYWEEKNO=20;COUNT=3", "19970512T090000 19980511T090000 19990517T090000"},
		// The first Monday and every Friday.
		{"20260105T090000", "FREQ=MONTHLY;BYDAY=FR,1MO;COUNT=4", "20260105T090000 20260109T090000 20260116T090000 20260123T090000"},
		// The start is a Thursday, the second of its week's two days.
		{"20260108T090000", "FREQ=WEEKLY;BYDAY=TU,TH;BYSETPOS=2;COUNT=2", "20260108T090000 20260115T090000"},
		// A repeated number of a list gives each occurrence once.
		{"20260105T090000", "FREQ=DAILY;BYHOUR=9,9;COUNT=2", "20260105T090000 20260106T090000"},
		// New York skips 02:30 on 2026-03-08, so that day's occurrence is at 03:30.
		{"20260307T023000", "FREQ=DAILY;COUNT=3", "20260307T023000 20260308T033000 20260309T023000"},
		// New York has 01:30 twice on 2026-11-01, and the occurrence is the first, in daylight time.
		{"20261031T013000", "FREQ=DAILY;COUNT=3", "20261031T013000 20261101T013000 20261102T013000"},
		// The interval of 4 seconds from second 35 reaches the seconds that leave 3 when divided by 4.
		{"20260105T090035", "FREQ=SECONDLY;INTERVAL=4;BYSECOND=16;UNTIL=20260105T150000Z", ""},
		// February ends on day 28 or 29, and June's seconds are five months after the start.
		{"20260105T090000", "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30", "The recurrence rule takes more periods than a query follows."},
		{"20260105T090000", "FREQ=SECONDLY;BYMONTH=6;COUNT=2", "20260601T000000 20260601T000001"},
		// Week 53 of 2026 runs from 2026-12-28 to 2027-01-03, and 2032 is the next year with a week 53.
		{"20260102T090000", "FREQ=YEARLY;BYWEEKNO=53;BYDAY=FR;COUNT=2", "20270101T090000 20321231T090000"},
		// 2026 has 53 weeks and 2027 has 52, and the last week of each starts on a Monday in December.
		{"20260105T090000", "FREQ=YEARLY;BYWEEKNO=-1;BYDAY=MO;COUNT=2", "20261228T090000 20271227T090000"},
		// 09:00 in New York is 14:00 UTC in January, and an occurrence at the time of UNTIL is the last.
		{"20260105T090000", "FREQ=DAILY;UNTIL=20260107T140000Z", "20260105T090000 20260106T090000 20260107T090000"},
	} {
		start, err := readTime(tested.start, newYork)
		if err != nil {
			t.Fatal(err)
		}
		rule, err := readRecurrenceRule(tested.rule, utcLayout)
		if err != nil {
			t.Fatal(err)
		}
		var occurrences []string
		if err := rule.occurrences(start, 0, timeRange{}, func(occurrence time.Time) bool {
			occurrences = append(occurrences, occurrence.Format("20060102T150405"))
			return len(occurrences) < 4
		}); err != nil {
			occurrences = append(occurrences, err.Error())
		}
		if strings.Join(occurrences, " ") != tested.occurrences {
			t.Errorf("%s from %s gives %v, not %s", tested.rule, tested.start, occurrences, tested.occurrences)
		}
	}
	if occurrence, _ := readTime("20261101T013000", newYork); occurrence.Format("MST") != "EDT" {
		t.Errorf("The repeated 01:30 reads as %v", occurrence)
	}
	for _, text := range []string{"", "COUNT=3", "FREQ=DAILY;COUNT=0", "FREQ=DAILY;COUNT=2;UNTIL=20260101", "FREQ=DAILY;BYDAY=1MO", "FREQ=MONTHLY;BYWEEKNO=2",
		"FREQ=DAILY;BYMONTH=13", "FREQ=DAILY;BYMONTHDAY=0", "FREQ=DAILY;BYDAY=XX", "FREQ=DAILY;RSCALE=GREGORIAN", "FREQ=DAILY;UNTIL=soon",
		"FREQ=YEARLY;BYWEEKNO=2;BYDAY=1MO", "FREQ=WEEKLY;BYMONTHDAY=1", "FREQ=DAILY;BYYEARDAY=1", "FREQ=WEEKLY;BYYEARDAY=1", "FREQ=MONTHLY;BYYEARDAY=1",
		"FREQ=DAILY;BYSETPOS=1", "FREQ=DAILY;FREQ=DAILY", "FREQ=DAILY;BYHOUR=1;BYHOUR=2", "FREQ=DAILY;INTERVAL=1;INTERVAL=2"} {
		if rule, err := readRecurrenceRule(text, utcLayout); err == nil {
			t.Errorf("%q read as %+v", text, rule)
		}
	}
	for _, tested := range []struct {
		startLayout, rule string
		accepted          bool
	}{
		{dateLayout, "FREQ=DAILY;UNTIL=20260107", true},
		{dateLayout, "FREQ=DAILY;UNTIL=20260107T090000", false},
		{dateLayout, "FREQ=DAILY;UNTIL=20260107T090000Z", false},
		{localLayout, "FREQ=DAILY;UNTIL=20260107", false},
		{localLayout, "FREQ=DAILY;UNTIL=20260107T090000", true},
		{localLayout, "FREQ=DAILY;UNTIL=20260107T090000Z", false},
		{utcLayout, "FREQ=DAILY;UNTIL=20260107", false},
		{utcLayout, "FREQ=DAILY;UNTIL=20260107T090000", false},
		{utcLayout, "FREQ=DAILY;UNTIL=20260107T090000Z", true},
	} {
		if rule, err := readRecurrenceRule(tested.rule, tested.startLayout); (err == nil) != tested.accepted {
			t.Errorf("%s beside a start of the layout %s read as %+v and %v", tested.rule, tested.startLayout, rule, err)
		}
	}
}
