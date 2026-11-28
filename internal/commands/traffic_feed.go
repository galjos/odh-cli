// SPDX-FileCopyrightText: 2026 Josef Gallmetzer
//
// SPDX-License-Identifier: MPL-2.0

package commands

import (
	"fmt"
	"strings"
	"time"
)

// Shared Timeseries feed helpers. They live with the traffic code but are used
// beyond it: mobility events and A22 status report the same feed caveats.

// newestRecordTimestamp returns the most recent event timestamp across raw
// Mobility records, for callers that have not normalized them into events yet.
func newestRecordTimestamp(records []map[string]any) *time.Time {
	var newest *time.Time
	for _, record := range records {
		for _, key := range []string{"evtransactiontime", "evpublishtime"} {
			parsed := parseODHTime(asString(record[key]))
			if parsed == nil {
				continue
			}
			if newest == nil || parsed.After(*newest) {
				newest = parsed
			}
		}
	}
	return newest
}

// newestTrafficEventTimestamp returns the most recent transaction or publish
// timestamp across the given events, or nil when none of them carry one.
func newestTrafficEventTimestamp(events []trafficEvent) *time.Time {
	var newest *time.Time
	for _, event := range events {
		for _, value := range []string{event.TransactionTime, event.PublishedAt} {
			parsed := parseODHTime(value)
			if parsed == nil {
				continue
			}
			if newest == nil || parsed.After(*newest) {
				newest = parsed
			}
		}
	}
	return newest
}

// timeseriesEventFeedWarning reports the newest row this response carried rather
// than asserting an upstream feed status the CLI never checks, so the caveat
// stays true whatever upstream does next. The age is stated outright: a bare
// date asks the reader to subtract, and a reader who does not subtract reads a
// months-old row as current status.
func timeseriesEventFeedWarning(newest *time.Time, announcementSource string) string {
	replacement := fmt.Sprintf("odh call tourism /v1/Announcement --param source=%s --param rawsort=-LastChange", announcementSource)
	if newest == nil {
		return fmt.Sprintf("this Mobility Timeseries event feed returned no dated rows; an empty result is not evidence that roads are clear, so cross-check current notices with: %s", replacement)
	}
	age := ""
	if since := time.Since(*newest); since > 0 {
		age = fmt.Sprintf(" (%s old)", agePhrase(since))
	}
	return fmt.Sprintf("the newest row in this Mobility Timeseries event response is dated %s%s; this feed is not a live bulletin, and neither a stale nor an empty result is evidence that roads are clear, so cross-check current notices with: %s", newest.UTC().Format("2006-01-02"), age, replacement)
}

// agePhrase renders a duration as the largest whole unit it fills, so the
// warning reads "14 months old" rather than "439 days old".
func agePhrase(d time.Duration) string {
	days := int(d.Hours() / 24)
	switch {
	case days < 60:
		return fmt.Sprintf("%d days", days)
	case days < 730:
		return fmt.Sprintf("%d months", days/30)
	default:
		return fmt.Sprintf("%d years", days/365)
	}
}

// bikeArchiveCaveat states how far back the returned cycle notices reach. The
// Mobility feed keeps cycle notices that stopped being updated years ago and
// still marks them active, and `bike` is the one category name that answers a
// plain "is any cycle route closed?", so this answer is the easiest one to read
// as current status by mistake. The span is derived from the rows themselves, so
// it stays true whatever upstream does next.
func bikeArchiveCaveat(events []trafficEvent, newest *time.Time) string {
	const live = " For current cycle-route notices, run: odh traffic search radroute --today --source content --json"
	const active = "active reflects the stored date range, not verified current status."
	if len(events) == 0 {
		return "; " + active + live
	}
	oldest := oldestTrafficEventStart(events)
	if oldest == nil {
		return fmt.Sprintf("; this is the frozen cycle-route archive: none of the %d returned notices carries a usable start date, so none of them can be dated. %s%s", len(events), active, live)
	}
	span := ""
	if newest != nil && newest.After(*oldest) {
		span = fmt.Sprintf(", %s before the newest row (%s)", agePhrase(newest.Sub(*oldest)), newest.UTC().Format("2006-01-02"))
	}
	label := "notices"
	if len(events) == 1 {
		label = "notice"
	}
	return fmt.Sprintf("; this is the frozen cycle-route archive: %d %s returned, the oldest starting %s%s. %s%s", len(events), label, oldest.UTC().Format("2006-01-02"), span, active, live)
}

// oldestTrafficEventStart returns the earliest start date across the events, or
// nil when none of them carries a parseable one.
func oldestTrafficEventStart(events []trafficEvent) *time.Time {
	var oldest *time.Time
	for _, event := range events {
		parsed := parseODHTime(event.Start)
		if parsed == nil {
			continue
		}
		if oldest == nil || parsed.Before(*oldest) {
			oldest = parsed
		}
	}
	return oldest
}

// announcementSourceForOrigin maps a Mobility event origin to the Content API
// Announcement source that carries current notices for the same roads.
func announcementSourceForOrigin(origin string) string {
	if strings.EqualFold(strings.TrimSpace(origin), "a22") {
		return "a22"
	}
	return announcementTrafficSource
}
