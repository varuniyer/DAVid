# Recurrence

A time range in a calendar query matches a component when one of the component's occurrences overlaps the range (see [Protocol](protocol.md)). This page states the occurrences that david gives a component. [Tests](tests.md) covers how the expansion is tested.

## Occurrences of a Component

- A component occurs at its DTSTART, at each time of its RDATE lines, and at each occurrence of its first RRULE line. The DTSTART is an occurrence even where the rule leaves it out.
- Each occurrence lasts as long as the component does from its start to its end. An RDATE period gives an occurrence at its start that lasts that long too.
- An EXDATE removes the occurrence at the instant it names.
- A component with a RECURRENCE-ID replaces one occurrence. The components of its type beside it in the calendar object lose the occurrence at that instant, and the replacement matches a range by its own start and end. david leaves the RANGE parameter unread, so a replacement with `RANGE=THISANDFUTURE` replaces that one occurrence.

## Rules

A rule holds FREQ and may hold INTERVAL, one of COUNT and UNTIL, WKST, BYMONTH, BYWEEKNO, BYYEARDAY, BYMONTHDAY, BYDAY, BYHOUR, BYMINUTE, BYSECOND, and BYSETPOS, each once (RFC 5545 section 3.3.10). Each number lies in its part's range. BYWEEKNO stands only under YEARLY. A BYDAY entry has an ordinal only under MONTHLY and under YEARLY without BYWEEKNO. BYMONTHDAY stands under every frequency but WEEKLY, and BYYEARDAY under YEARLY and under the frequencies shorter than DAILY. BYSETPOS stands only beside another BY part. UNTIL has the form of the component's start: a DATE beside a DATE, a local time without `Z` beside a local time without TZID, and a time in UTC with `Z` beside a start in UTC or with TZID. david refuses a rule of any other form.

- FREQ and INTERVAL give the rule's periods, counted from the period that holds the start. A week starts on the day that WKST names, which is Monday without WKST.
- BYMONTH, BYWEEKNO, BYYEARDAY, BYMONTHDAY, and BYDAY select the days of a period, and a day is selected when it passes each of these parts that the rule holds. A negative number counts from the end of the month, the year, or the year's weeks.
- A BYDAY list selects a day that one of its entries names. An entry with an ordinal names that weekday of the month under MONTHLY and under YEARLY with BYMONTH, and that weekday of the year under YEARLY without BYMONTH.
- A rule without BYYEARDAY, BYMONTHDAY, and BYDAY takes its days from the start. A WEEKLY rule and a rule with BYWEEKNO take the start's weekday. Any other MONTHLY or YEARLY rule takes the start's day of the month, and a YEARLY rule without BYMONTH also takes the start's month.
- Week 1 of a year is its first week with four or more days of the year, and a day has the number of its week even where the week began in the year before. Friday 2027-01-01 is in week 53 of 2026.
- BYHOUR, BYMINUTE, and BYSECOND give the times of a selected day. For a unit shorter than the rule's period and without a list, the time is the start's. Under a frequency of that unit or a shorter one, the list selects the periods. A number that a list repeats counts once. david leaves the three lists unread in the rule of a start that is a DATE.
- BYSETPOS selects among the times of one period by their position, counted from the period's first time, including a time before the start.
- The occurrences are the selected times from the start on. COUNT counts them from the start, and an occurrence at the time of UNTIL is the last. An UNTIL that is a DATE is its midnight in UTC, as a start that is a DATE is.
- A rule's times are local times of the start's zone, so an occurrence keeps its time of day when the zone's offset changes.

## Limit

A query follows a rule for at most 200,000 steps, where each period of the rule and each day of a period that david searches is one step. A rule with COUNT is followed from its start, and a rule without COUNT from shortly before the range's start. A period shorter than a day that lies in a day, an hour, or a minute that the rule leaves out costs one step for the whole day, hour, or minute. david follows a rule until a day after the range's end or UNTIL, whichever is earlier.

A query whose range the component's start and RDATE times leave unmatched reads the rule. It logs and leaves out an object whose rule david refuses or whose rule reaches the limit.
