package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Message struct {
	At     time.Time
	Sender string
	Text   string
}

// Matches both "12/03/2026, 14:05 - Ada: hi" and "[12/03/2026, 2:05:09 PM] Ada: hi".
var head = regexp.MustCompile(`^\[?(\d{1,2})[/.](\d{1,2})[/.](\d{2,4}),? (\d{1,2})[:.](\d{2})(?:[:.]\d{2})?(?: ?([APap])\.? ?[Mm]\.?)?(?:\]| -) (.*)$`)

var clean = strings.NewReplacer("\u200e", "", "\u200f", "", "\u202f", " ", "\u00a0", " ", "\ufeff", "", "\r", "")

func Parse(raw string) ([]Message, error) {
	return ParseWithDateOrder(raw, "auto")
}

// ParseWithDateOrder parses a WhatsApp export. order is auto, dmy, or mdy.
// An explicit order is useful for exports whose every date is ambiguous (for
// example, a short chat exported in the first twelve days of each month).
func ParseWithDateOrder(raw, order string) ([]Message, error) {
	lines := strings.Split(clean.Replace(raw), "\n")

	// A number above 12 reveals the date order. Day-first is the fallback.
	monthFirst := order == "mdy"
	if order != "auto" && order != "dmy" && order != "mdy" {
		return nil, errors.New("Choose a valid date format.")
	}
	if order == "auto" {
		for _, l := range lines {
			if m := head.FindStringSubmatch(l); m != nil {
				if atoi(m[1]) > 12 {
					break
				}
				if atoi(m[2]) > 12 {
					monthFirst = true
					break
				}
			}
		}
	}

	var out []Message
	open := false // whether the next plain line continues the last message
	for _, l := range lines {
		m := head.FindStringSubmatch(l)
		if m == nil {
			if open {
				out[len(out)-1].Text += "\n" + l
			}
			continue
		}
		sender, text, ok := strings.Cut(m[7], ": ")
		open = ok && !strings.Contains(text, "end-to-end encrypted")
		if !open {
			continue // system notice
		}
		day, month, year, hour := atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4])
		if monthFirst {
			day, month = month, day
		}
		if year < 100 {
			year += 2000
		}
		minute := atoi(m[5])
		if m[6] != "" {
			if hour < 1 || hour > 12 || minute > 59 {
				continue
			}
			hour %= 12
			if strings.EqualFold(m[6], "p") {
				hour += 12
			}
		} else if hour > 23 || minute > 59 {
			continue
		}
		at := time.Date(year, time.Month(month), day, hour, minute, 0, 0, time.UTC)
		if at.Year() != year || int(at.Month()) != month || at.Day() != day {
			continue
		}
		out = append(out, Message{at, sender, text})
	}
	if len(out) == 0 {
		return nil, errors.New("No messages found. Upload the .txt or .zip made by WhatsApp's Export chat.")
	}
	return out, nil
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }
