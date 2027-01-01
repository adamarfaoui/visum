package caldav

import (
	"slices"
	"strings"
	"time"
)

type recurrenceDate struct {
	start time.Time
	end   time.Time
}

func parseRDates(prop icalProp, loc *time.Location) []recurrenceDate {
	var dates []recurrenceDate
	valueType := strings.ToUpper(prop.Params["VALUE"])
	if !slices.Contains([]string{"", "DATE", "DATE-TIME", "PERIOD"}, valueType) {
		return nil
	}
	period := valueType == "PERIOD"
	for _, raw := range strings.Split(prop.Value, ",") {
		start, suffix, hasEnd := strings.Cut(raw, "/")
		if hasEnd != period {
			continue
		}
		t, dateOnly, err := parseICalTime(start, prop.Params, loc)
		if err != nil || dateOnly && (period || valueType == "DATE-TIME" || len(strings.TrimSpace(start)) != 8) {
			continue
		}
		date := recurrenceDate{start: t.UTC()}
		if period {
			end, ok := parsePeriodEnd(t, suffix, prop.Params, loc)
			if !ok {
				continue
			}
			date.end = end.UTC()
		}
		dates = append(dates, date)
	}
	return dates
}

func parsePeriodEnd(start time.Time, suffix string, params map[string]string, loc *time.Location) (time.Time, bool) {
	if duration, ok := parseICalDuration(suffix); ok {
		datePart, _, _ := strings.Cut(strings.ToUpper(suffix), "T")
		dateDuration, ok := parseICalDuration(datePart)
		if !ok || duration <= 0 {
			return time.Time{}, false
		}
		return start.AddDate(0, 0, int(dateDuration/(24*time.Hour))).Add(duration - dateDuration), true
	}
	end, dateOnly, err := parseICalTime(suffix, params, loc)
	return end, err == nil && !dateOnly && end.After(start)
}

func (master icalVEvent) periodEnd(start time.Time) time.Time {
	for _, date := range master.RDates {
		if date.start.Equal(start) && !date.end.IsZero() {
			return date.end
		}
	}
	return time.Time{}
}

func (master icalVEvent) recurrenceEnd(start time.Time) time.Time {
	if end := master.periodEnd(start); !end.IsZero() {
		return end
	}
	return master.defaultRecurrenceEnd(start)
}

func (master icalVEvent) allDaySpan() int {
	return int((master.End.Sub(master.Start) + 12*time.Hour) / (24 * time.Hour))
}

func (master icalVEvent) defaultRecurrenceEnd(start time.Time) time.Time {
	if len(master.RDates) > 0 && master.AllDay {
		return start.In(master.StartLocal.Location()).AddDate(0, 0, master.allDaySpan())
	}
	return start.Add(master.End.Sub(master.Start))
}

func (master icalVEvent) recurrenceSearchDuration(from time.Time) time.Duration {
	dur := master.End.Sub(master.Start)
	if len(master.RDates) > 0 && master.AllDay && !from.IsZero() {
		cutoff := from.In(master.StartLocal.Location()).AddDate(0, 0, -master.allDaySpan())
		return max(dur, from.Sub(cutoff))
	}
	return dur
}

func masterOccurrences(master icalVEvent, rule parsedRRule, from, to time.Time) ([]recurrenceDate, bool) {
	dur := master.End.Sub(master.Start)
	var starts []time.Time
	var truncated bool
	if rule.supported && master.RRule != "" {
		starts, truncated = generateOccurrences(master.StartLocal, rule, master.recurrenceSearchDuration(from), from, to)
	} else {
		starts = []time.Time{master.Start}
	}
	if len(master.RDates) == 0 {
		dates := make([]recurrenceDate, 0, len(starts))
		for _, start := range starts {
			dates = append(dates, recurrenceDate{start: start, end: start.Add(dur)})
		}
		return dates, truncated
	}
	dates := mergeAddedDates(master, starts, from, to)
	if len(dates) > maxRecurrenceCandidates {
		return dates[:maxRecurrenceCandidates], true
	}
	return dates, truncated
}

func mergeAddedDates(master icalVEvent, starts []time.Time, from, to time.Time) []recurrenceDate {
	ends := make(map[time.Time]time.Time, len(starts)+len(master.RDates))
	for _, start := range starts {
		ends[start.UTC()] = time.Time{}
	}
	for _, date := range master.RDates {
		if ends[date.start].IsZero() {
			ends[date.start] = date.end
		}
	}
	dates := make([]recurrenceDate, 0, len(ends))
	for start, end := range ends {
		if end.IsZero() {
			end = master.defaultRecurrenceEnd(start)
		}
		if inWindow(start, end, from, to) {
			dates = append(dates, recurrenceDate{start: start, end: end})
		}
	}
	slices.SortFunc(dates, func(a, b recurrenceDate) int { return a.start.Compare(b.start) })
	return dates
}
