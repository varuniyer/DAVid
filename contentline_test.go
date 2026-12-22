package main

import (
	"bytes"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"
)

// generatedObject returns a calendar or a card whose lines have random names, groups, parameters,
// quoted parameter values, escapes, folds, and line ends. A quoted value holds a comma or stands in a
// list only in a calendar, because go-vcard splits the first and skips the second, both of which RFC 6350 allows.
func generatedObject(randomSource *rand.Rand, isCard bool) string {
	randomChoice := func(choices ...string) string { return choices[randomSource.Intn(len(choices))] }
	line := func() string {
		text := randomChoice("SUMMARY", "summary", "X-Custom", "NOTE", "TEL", "DESCRIPTION", "ATTENDEE", "CATEGORIES")
		if isCard && randomSource.Intn(4) == 0 {
			text = "item" + randomChoice("1", "2") + "." + text
		}
		for count := randomSource.Intn(3); count > 0; count-- {
			text += ";" + randomChoice("TYPE", "type", "CN", "X-PARAM", "LANGUAGE") + "="
			listed := 1 + randomSource.Intn(2)
			for values := listed; values > 0; values-- {
				if randomSource.Intn(2) == 0 && (!isCard || listed == 1) {
					text += `"` + randomChoice("a:b", "c;d", "mailto:é@example.org", "") + randomChoice("", " x") + `"`
					if !isCard && randomSource.Intn(2) == 0 {
						text = text[:len(text)-1] + `,y"`
					}
				} else {
					text += randomChoice("home", "WORK", "é", "x-y", "")
				}
				if values > 1 {
					text += ","
				}
			}
		}
		text += ":"
		for count := randomSource.Intn(6); count > 0; count-- {
			text += randomChoice("word", " ", `\,`, `\n`, `\\`, ":", ";", "=", `"`, "é", ",", "a long run of plain text ")
		}
		folded := text[:1]
		for _, character := range text[1:] {
			if randomSource.Intn(40) == 0 {
				folded += "\r\n" + randomChoice(" ", "\t")
			}
			folded += string(character)
		}
		return folded
	}
	var lines []string
	var fill func(name string, depth int)
	fill = func(name string, depth int) {
		lines = append(lines, randomChoice("BEGIN:", "begin:")+name)
		for count := randomSource.Intn(5); count > 0; count-- {
			lines = append(lines, line())
		}
		for count := randomSource.Intn(3); !isCard && depth < 2 && count > 0; count-- {
			fill(randomChoice("VEVENT", "VTODO", "VALARM", "vtimezone"), depth+1)
			lines = append(lines, line())
		}
		lines = append(lines, "END:"+name)
	}
	if isCard {
		fill("VCARD", 0)
	} else {
		fill("VCALENDAR", 0)
	}
	return strings.Join(lines, randomChoice("\r\n", "\n")) + randomChoice("\r\n", "\n", "")
}

// sameAsGoICal reports whether go-ical's component holds the same lines, in the same order for each name.
func sameAsGoICal(read *component, libraryComponent *ical.Component) bool {
	total := 0
	for name, libraryProperties := range libraryComponent.Props {
		readerLines := read.all(name)
		total += len(readerLines)
		if len(readerLines) != len(libraryProperties) {
			return false
		}
		for index, libraryProperty := range libraryProperties {
			if readerLines[index].value != libraryProperty.Value || !reflect.DeepEqual(readerLines[index].parameters, map[string][]string(libraryProperty.Params)) {
				return false
			}
		}
	}
	if read.name != libraryComponent.Name || total != len(read.lines) || len(read.children) != len(libraryComponent.Children) {
		return false
	}
	for index, child := range libraryComponent.Children {
		if !sameAsGoICal(read.children[index], child) {
			return false
		}
	}
	return true
}

func TestReaderAgreesWithGoICalAndGoVCard(t *testing.T) {
	randomSource := rand.New(rand.NewSource(1))
	calendars := []string{
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//david//test//EN\r\nBEGIN:VEVENT\r\nUID:local\r\nDTSTAMP:20260105T090000Z\r\nDTSTART;TZID=Europe/Berlin:20260105T090000\r\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE\r\nSUMMARY:from the client\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
	}
	cards := []string{
		"BEGIN:VCARD\r\nVERSION:3.0\r\nUID:card-1\r\nFN:Person 1\r\nN:Person;1;;;\r\nitem1.EMAIL;TYPE=\"work\":one@example.org\r\nEND:VCARD\r\n",
	}
	for count := 0; count < 2000; count++ {
		calendars = append(calendars, generatedObject(randomSource, false))
		cards = append(cards, generatedObject(randomSource, true))
	}
	for _, content := range calendars {
		read, err := readComponent([]byte(content))
		libraryCalendar, libraryError := ical.NewDecoder(strings.NewReader(content)).Decode()
		if err != nil || libraryError != nil || !sameAsGoICal(read, libraryCalendar.Component) {
			t.Fatalf("the readers differ on %q: %v, %v", content, err, libraryError)
		}
	}
	for _, content := range cards {
		read, err := readComponent([]byte(content))
		libraryCard, libraryError := vcard.NewDecoder(bytes.NewReader([]byte(content))).Decode()
		if err != nil || libraryError != nil {
			t.Fatalf("the readers differ on %q: %v, %v", content, err, libraryError)
		}
		total := 0
		for name, fields := range libraryCard {
			readerLines := read.all(name)
			total += len(readerLines)
			for index, field := range fields {
				if len(readerLines) != len(fields) || unescapeText(readerLines[index].value) != field.Value ||
					(len(field.Params)+len(readerLines[index].parameters) > 0 && !reflect.DeepEqual(readerLines[index].parameters, map[string][]string(field.Params))) {
					t.Fatalf("the readers differ on the %s lines of %q", name, content)
				}
			}
		}
		if total != len(read.lines) {
			t.Fatalf("the readers differ on the number of lines of %q", content)
		}
	}
}

func TestReaderRefusesMalformedContent(t *testing.T) {
	for _, content := range []string{
		"",
		"SUMMARY:before the component\r\nBEGIN:VCARD\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\r\nFN:Ada\r\n",
		"BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nEND:VCALENDAR\r\nEND:VEVENT\r\n",
		"BEGIN:VCARD\r\nEND:VCARD\r\nBEGIN:VCARD\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\r\nno colon\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\r\nTEL;TYPE:1\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\r\nTEL;TYPE=\"home:1\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\r\nTEL;TYPE=\"home\"x:1\r\nEND:VCARD\r\n",
		"BEGIN:VCARD\r\nTEL;TYPE=home\r\nEND:VCARD\r\n",
	} {
		if read, err := readComponent([]byte(content)); err == nil {
			t.Errorf("the reader took %q as %v", content, read)
		}
	}
}

func TestReaderKeepsValuesAsSent(t *testing.T) {
	read, err := readComponent([]byte("begin:vcard\nitem1.tel;type=\"a,b\";cn=x^'y^n:1\\,2\n \t3\n\nEND:VCARD"))
	want := contentLine{name: "TEL", parameters: map[string][]string{"TYPE": {"a,b"}, "CN": {"x^'y^n"}}, value: `1\,2` + "\t3"}
	if err != nil || read.name != "VCARD" || len(read.lines) != 1 || !reflect.DeepEqual(read.lines[0], want) {
		t.Errorf("the reader gave %+v, %v", read, err)
	}
}
