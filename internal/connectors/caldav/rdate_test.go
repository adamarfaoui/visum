package caldav

import (
	"testing"
	"time"
)

func TestWeeklyStartDay(t *testing.T) {
	from, to := day(1997, 8, 1), day(1997, 9, 1)
	for _, tc := range []struct {
		wkst string
		want []string
	}{
		{"MO", []string{"1997-08-05T09:00:00Z", "1997-08-10T09:00:00Z", "1997-08-19T09:00:00Z", "1997-08-24T09:00:00Z"}},
		{"SU", []string{"1997-08-05T09:00:00Z", "1997-08-17T09:00:00Z", "1997-08-19T09:00:00Z", "1997-08-31T09:00:00Z"}},
	} {
		t.Run(tc.wkst, func(t *testing.T) {
			events, warnings := expand(t, from, to, utcSeries("19970805T090000Z", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST="+tc.wkst))
			wantStarts(t, events, tc.want...)
			wantWarnings(t, warnings)
		})
	}
	events, warnings := expand(t, from, to, utcSeries("19970805T090000Z", "FREQ=WEEKLY;COUNT=4;WKST=XX"))
	wantStarts(t, events, "1997-08-05T09:00:00Z")
	wantWarnings(t, warnings, "caldav: unsupported recurrence rule on event s-1")
}

func TestAddedRecurrenceDates(t *testing.T) {
	from, to := day(2027, 1, 1), day(2027, 2, 1)
	for _, tc := range []struct {
		name  string
		event []string
		want  []string
	}{
		{"rule count and duplicates", utcSeries("20270104T090000Z", "FREQ=WEEKLY;COUNT=2",
			"RDATE:20270107T090000Z,20270111T090000Z", "RDATE:20270107T090000Z,20270115T090000Z"),
			[]string{"2027-01-04T09:00:00Z", "2027-01-07T09:00:00Z", "2027-01-11T09:00:00Z", "2027-01-15T09:00:00Z"}},
		{"without rule", []string{"UID:s-1", "DTSTART:20270104T090000Z", "DURATION:PT30M", "RDATE:20270107T090000Z"},
			[]string{"2027-01-04T09:00:00Z", "2027-01-07T09:00:00Z"}},
		{"date only", []string{"UID:s-1", "DTSTART;VALUE=DATE:20270104", "RDATE;VALUE=DATE:20270107,20270109", "EXDATE;VALUE=DATE:20270109"},
			[]string{"2027-01-04T00:00:00Z", "2027-01-07T00:00:00Z"}},
		{"exception", utcSeries("20270104T090000Z", "FREQ=WEEKLY;COUNT=2", "RDATE:20270107T090000Z", "EXDATE:20270107T090000Z"),
			[]string{"2027-01-04T09:00:00Z", "2027-01-11T09:00:00Z"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events, warnings := expand(t, from, to, tc.event)
			wantStarts(t, events, tc.want...)
			wantWarnings(t, warnings)
			for _, event := range events {
				start, err := time.Parse(time.RFC3339, event.Start)
				if err != nil {
					t.Fatal(err)
				}
				read, err := readOccurrence(vcal(tc.event), caldavCalendar{ID: "work", Name: "Work"}, nil, time.UTC, "s-1", start.Format(icalUTCLayout))
				if err != nil || len(read) != 1 || read[0].Ref != event.Ref || read[0].Signature != event.Signature {
					t.Fatalf("read occurrence disagrees for %s: %v, %v", event.Start, read, err)
				}
			}
		})
	}
}

func TestAddedPeriodsAndOverride(t *testing.T) {
	master := utcSeries("20270104T090000Z", "FREQ=WEEKLY;COUNT=2",
		"RDATE;VALUE=PERIOD:20270107T090000Z/20270107T110000Z,20270111T090000Z/PT90M,20270115T090000Z/PT45M")
	events, warnings := expand(t, day(2027, 1, 1), day(2027, 2, 1), master, movedOccurrence("20270115T090000Z", "20270116T100000Z"))
	wantStarts(t, events, "2027-01-04T09:00:00Z", "2027-01-07T09:00:00Z", "2027-01-11T09:00:00Z", "2027-01-16T10:00:00Z")
	wantWarnings(t, warnings)
	wantEnds := []string{"2027-01-04T09:30:00Z", "2027-01-07T11:00:00Z", "2027-01-11T10:30:00Z", "2027-01-16T10:30:00Z"}
	ids := []string{"20270104T090000Z", "20270107T090000Z", "20270111T090000Z", "20270115T090000Z"}
	for i, event := range events {
		if event.End != wantEnds[i] {
			t.Fatalf("event %d end %s, want %s", i, event.End, wantEnds[i])
		}
		read, err := readOccurrence(vcal(master, movedOccurrence("20270115T090000Z", "20270116T100000Z")), caldavCalendar{ID: "work", Name: "Work"}, nil, time.UTC, "s-1", ids[i])
		if err != nil || len(read) != 1 || read[0].Signature != event.Signature {
			t.Fatalf("read disagrees for %s: %v, %v", ids[i], read, err)
		}
	}
	window, _ := expand(t, time.Date(2027, 1, 7, 10, 0, 0, 0, time.UTC), day(2027, 1, 8), master)
	wantStarts(t, window, "2027-01-07T09:00:00Z")
}

func TestAddedDatesExpansionCap(t *testing.T) {
	event := []string{"UID:s-1", "DTSTART:20270101T090000Z", "DURATION:PT30M"}
	for i := 1; i <= maxRecurrenceCount+10; i++ {
		event = append(event, "RDATE:"+time.Date(2027, 1, 1, 9, i, 0, 0, time.UTC).Format(icalUTCLayout))
	}
	events, warnings := expand(t, day(2027, 1, 1), day(2027, 1, 2), event)
	if len(events) != maxRecurrenceCount {
		t.Fatalf("expanded %d dates, want %d", len(events), maxRecurrenceCount)
	}
	wantWarnings(t, warnings, "caldav: truncated recurrence expansion on event s-1")
}

func TestAddedPeriodCreatesOccurrenceOverride(t *testing.T) {
	master := utcSeries("20270104T090000Z", "FREQ=WEEKLY;COUNT=2",
		"RDATE;VALUE=PERIOD:20270107T090000Z/PT120M", "EXDATE:20270108T090000Z")
	blocks := splitICalBlocks(vcal(master))
	index := findVEvent(blocks, "s-1", "", time.UTC)
	if index < 0 {
		t.Fatal("master not found")
	}
	override, ok := newOccurrenceOverride(blocks[index].lines, "20270107T090000Z", time.UTC)
	if !ok {
		t.Fatal("added period must be accepted as an occurrence")
	}
	event := parseVEventBlock(override, time.UTC)
	if event.RecurrenceID == nil || !event.RecurrenceID.Equal(event.Start) ||
		event.End.Sub(event.Start) != 2*time.Hour || event.RRule != "" {
		t.Fatalf("wrong detached occurrence: %+v", event)
	}
	if _, ok := newOccurrenceOverride(blocks[index].lines, "20270108T090000Z", time.UTC); ok {
		t.Fatal("excluded occurrence must not be accepted")
	}
}

func TestAddedAllDayDatesAcrossDaylightSaving(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	cal := caldavCalendar{ID: "work", Name: "Work"}
	for _, tc := range []struct {
		name, date, added, start, end string
		endProp                       []string
	}{
		{"autumn", "20261018", "20261025", "2026-10-24T22:00:00Z", "2026-10-25T23:00:00Z", []string{"DTEND;VALUE=DATE:20261019"}},
		{"spring", "20260322", "20260329", "2026-03-28T23:00:00Z", "2026-03-29T22:00:00Z", nil},
		{"duration", "20261018", "20261025", "2026-10-24T22:00:00Z", "2026-10-25T23:00:00Z", []string{"DURATION:P1D"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			master := append([]string{"UID:s-1", "DTSTART;VALUE=DATE:" + tc.date, "RDATE;VALUE=DATE:" + tc.added}, tc.endProp...)
			start, err := time.Parse(time.RFC3339, tc.start)
			if err != nil {
				t.Fatal(err)
			}
			end, err := time.Parse(time.RFC3339, tc.end)
			if err != nil {
				t.Fatal(err)
			}
			from, to := end.Add(-time.Minute), end.Add(time.Minute)
			for _, rule := range []string{"", "RRULE:FREQ=WEEKLY;COUNT=2"} {
				lines := append(append([]string{}, master...), rule)
				raw := vcal(lines)
				events, warnings, err := parseICalToSourceEvents(raw, cal, nil, loc, from, to)
				if err != nil {
					t.Fatal(err)
				}
				wantStarts(t, events, tc.start)
				wantWarnings(t, warnings)
				if events[0].End != tc.end {
					t.Errorf("agenda end %s, want %s", events[0].End, tc.end)
				}
				read, err := readOccurrence(raw, cal, nil, loc, "s-1", start.Format(icalUTCLayout))
				if err != nil || len(read) != 1 || read[0].End != tc.end || read[0].Signature != events[0].Signature {
					t.Errorf("read occurrence disagrees for %s: %v, %v", tc.start, read, err)
				}
				blocks := splitICalBlocks(raw)
				index := findVEvent(blocks, "s-1", "", loc)
				override, ok := newOccurrenceOverride(blocks[index].lines, start.Format(icalUTCLayout), loc)
				if !ok {
					t.Fatal("added date must be accepted")
				}
				if got := parseVEventBlock(override, loc).End; !got.Equal(end) {
					t.Errorf("detached end %s, want %s", got, end)
				}
			}
		})
	}
}

func TestInvalidAddedDateValueTypes(t *testing.T) {
	master := utcSeries("20270104T090000Z", "FREQ=WEEKLY;COUNT=2",
		"RDATE;VALUE=TEXT:20270107T090000Z", "RDATE;VALUE=DATE:20270108T090000Z",
		"RDATE;VALUE=DATE-TIME:20270109", "RDATE;VALUE=PERIOD:20270110T090000Z",
		"RDATE;VALUE=PERIOD:20270110T090000Z/PT0S", "RDATE:20270112T090000Z")
	events, warnings := expand(t, day(2027, 1, 1), day(2027, 2, 1), master)
	wantStarts(t, events, "2027-01-04T09:00:00Z", "2027-01-11T09:00:00Z", "2027-01-12T09:00:00Z")
	wantWarnings(t, warnings)
}

func TestAddedDatesCapWithMovedOverrides(t *testing.T) {
	master := []string{"UID:s-1", "DTSTART:20270101T090000Z", "DURATION:PT30M"}
	for i := 1; i < maxRecurrenceCount; i++ {
		master = append(master, "RDATE:"+time.Date(2027, 1, 1, 9, i, 0, 0, time.UTC).Format(icalUTCLayout))
	}
	master = append(master, "RDATE:20270201T090000Z")
	moved := movedOccurrence("20270201T090000Z", "20270102T090000Z")
	events, warnings := expand(t, day(2027, 1, 1), day(2027, 1, 3), master, moved)
	if len(events) != maxRecurrenceCount {
		t.Errorf("expanded %d dates, want %d", len(events), maxRecurrenceCount)
	}
	wantWarnings(t, warnings, "caldav: truncated recurrence expansion on event s-1")
	events, warnings = expand(t, day(2027, 1, 1), day(2027, 1, 3), []string{"UID:s-1", "DTSTART:20270101T090000Z", "RDATE:20270201T090000Z"}, moved)
	wantStarts(t, events, "2027-01-01T09:00:00Z", "2027-01-02T09:00:00Z")
	wantWarnings(t, warnings)
}

func TestAddedPeriodDurationAcrossDaylightSaving(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	cal := caldavCalendar{ID: "work", Name: "Work"}
	for _, tc := range []struct{ duration, end string }{
		{"P1D", "2026-10-25T11:00:00Z"},
		{"PT24H", "2026-10-25T10:00:00Z"},
		{"P1W", "2026-10-31T11:00:00Z"},
	} {
		t.Run(tc.duration, func(t *testing.T) {
			master := []string{"UID:s-1", "DTSTART;TZID=Europe/Paris:20261017T120000", "DURATION:PT30M", "RDATE;TZID=Europe/Paris;VALUE=PERIOD:20261024T120000/" + tc.duration}
			raw := vcal(master)
			events, warnings, err := parseICalToSourceEvents(raw, cal, nil, loc, day(2026, 10, 23), day(2026, 11, 1))
			if err != nil {
				t.Fatal(err)
			}
			wantStarts(t, events, "2026-10-24T10:00:00Z")
			wantWarnings(t, warnings)
			if events[0].End != tc.end {
				t.Errorf("agenda end %s, want %s", events[0].End, tc.end)
			}
			read, err := readOccurrence(raw, cal, nil, loc, "s-1", "20261024T100000Z")
			if err != nil || len(read) != 1 || read[0].End != tc.end || read[0].Signature != events[0].Signature {
				t.Errorf("read occurrence disagrees: %v, %v", read, err)
			}
		})
	}
}
