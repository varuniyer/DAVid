# Readers

DAVid reads iCalendar (RFC 5545) and vCard (RFC 6350) content with its own code. This page states the forms that the code takes and the forms that it refuses. [Tests](tests.md) covers how the readings are tested.

## Content Lines

- A line ends in CRLF or LF, and a line that starts with a space or a tab continues the line before it (RFC 5545 section 3.1). DAVid skips an empty line.
- A line holds a name, parameters that each follow a semicolon, and a value after the first colon outside double quotes. DAVid reads the names of components, lines, and parameters in upper case, and it leaves a vCard group out of a line's name.
- A parameter holds its values between commas after `=`. A value in double quotes may hold a colon, a semicolon, or a comma, and a comma, a semicolon, or a colon follows its closing quote. DAVid keeps each parameter value as sent, so a caret escape of RFC 6868 stays in the value.
- A line's value is the text after the colon as sent. DAVid reads the escapes `\\`, `\,`, `\;`, `\n`, and `\N` of a TEXT value (RFC 5545 section 3.3.11) where it compares the UIDs of a PUT and where a query tests a property with text. An address book query reads them in every field. A calendar query reads them in a value whose VALUE parameter is TEXT and, where the property has no VALUE parameter, in every property but the ones to which RFC 5545 gives another type, such as URL, ATTENDEE, and RRULE.
- Content is one component, which may hold other components. It starts with the component's BEGIN line and ends with its END line, and each END line names the open component.
- The reader refuses content of any other form.

## Objects

A PUT answers 400 for content that the reader refuses and for an object of another form than these:

- An address book object is a VCARD.
- A calendar object is a VCALENDAR that holds one or more components beside its time zones, all of one type and with one UID, and that leaves the METHOD line to scheduling messages (RFC 4791 section 4.1).

[Protocol](protocol.md) states the component types that a calendar takes.

## Times

- The values of a line have the type that its VALUE parameter names, which is DATE, DATE-TIME, or PERIOD, and they are DATE-TIME values on a line without the parameter (RFC 5545 section 3.3). A date such as `20260105` stands under `VALUE=DATE` alone. A line with values between commas gives each value, and a PERIOD gives its start.
- A DATE is its midnight in UTC. A DATE-TIME that ends in Z is in UTC. Any other DATE-TIME is a local time of the zone that the line's TZID names in the IANA time zone database, or of UTC on a line without TZID.
- A local time that its zone has twice is the first of the two instants, and a local time that its zone skips is read with the offset before the gap (RFC 5545 section 3.3.5). In New York, 01:30 on 2026-11-01 is in daylight time, and 02:30 on 2026-03-08 is the instant of 03:30 daylight time.
- A time-range query logs and leaves out an object that holds a time of another form or a TZID that the database lacks.

## Durations

A DURATION is an optional sign, `P`, and weeks, days, or a time, as in `P1W`, `-PT15M`, and `P1DT2H30M` (RFC 5545 section 3.3.6). Weeks stand alone, and a time may follow days. A time is `T` and hours, minutes, or seconds, where minutes may follow hours and seconds may follow minutes. DAVid refuses any other form.
