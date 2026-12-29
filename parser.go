package main

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Message struct {
	At     time.Time
	Sender string
	Text   string
}

// ChatInfo holds facts about the chat that are not messages.
type ChatInfo struct {
	Disappearing bool // the chat had disappearing messages turned on
}

// Matches both "12/03/2026, 14:05 - Ada: hi" and "[12/03/2026, 2:05:09 PM] Ada: hi".
var head = regexp.MustCompile(`^\[?(\d{1,2})[/.](\d{1,2})[/.](\d{2,4}),? (\d{1,2})[:.](\d{2})(?:[:.]\d{2})?(?: ?([APap])\.? ?[Mm]\.?)?(?:\]| -) (.*)$`)

var clean = strings.NewReplacer("\u200e", "", "\u200f", "", "\u202f", " ", "\u00a0", " ", "\ufeff", "", "\r", "")

// normalizeSender trims a sender name, drops invisible format characters and
// the "~ " prefix that newer exports add for unsaved contacts. This keeps one
// person from being counted as two people.
func normalizeSender(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "~ "))
	var b strings.Builder
	for _, r := range s {
		if unicode.Is(unicode.Cf, r) {
			continue // drop direction marks, zero-width joiners and similar
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// directionMarked reports whether the text right after the first ": " on the
// raw line starts with an invisible direction mark (U+200E or U+200F). iPhone
// puts this mark before notices written by WhatsApp, such as missed call notes.
func directionMarked(rawLine string) bool {
	_, rest, ok := strings.Cut(rawLine, ": ")
	if !ok {
		return false
	}
	rest = strings.TrimLeft(rest, " \t")
	return strings.HasPrefix(rest, "\u200e") || strings.HasPrefix(rest, "\u200f")
}

func Parse(raw string) ([]Message, error) {
	return ParseWithDateOrder(raw, "auto")
}

// ParseChat parses a WhatsApp export and reports chat details such as
// disappearing messages. The date order is detected automatically.
func ParseChat(raw string) ([]Message, ChatInfo, error) {
	return parseWithDateOrder(raw, "auto")
}

// ParseWithDateOrder parses a WhatsApp export. order is auto, dmy, or mdy.
// An explicit order is useful for exports whose every date is ambiguous (for
// example, a short chat exported in the first twelve days of each month).
func ParseWithDateOrder(raw, order string) ([]Message, error) {
	msgs, _, err := parseWithDateOrder(raw, order)
	return msgs, err
}

func parseWithDateOrder(raw, order string) ([]Message, ChatInfo, error) {
	raw = strings.ReplaceAll(raw, "\r", "")
	lines := strings.Split(clean.Replace(raw), "\n")
	rawLines := strings.Split(raw, "\n") // keep the marks for directionMarked
	info := ChatInfo{}

	// A number above 12 reveals the date order. Day-first is the fallback.
	monthFirst := order == "mdy"
	if order != "auto" && order != "dmy" && order != "mdy" {
		return nil, info, errors.New("Choose a valid date format.")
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
	for i, l := range lines {
		m := head.FindStringSubmatch(l)
		if m == nil {
			if open {
				out[len(out)-1].Text += "\n" + l
			}
			continue
		}
		sender, text, ok := strings.Cut(m[7], ": ")
		if ok {
			sender = normalizeSender(sender)
			// iPhone writes the chat name in front of notes from WhatsApp,
			// and marks those notes with an invisible direction mark after
			// the ": ". Keep media notes as messages so media still counts,
			// and treat all other marked lines as system notes.
			if sender == "" || (directionMarked(rawLines[i]) && mediaCategory(strings.ToLower(text)) == "") {
				ok = false
			}
		}
		if !ok {
			// System notice, such as a disappearing messages change.
			low := strings.ToLower(m[7])
			if strings.Contains(low, "disappearing message") || strings.Contains(low, "disappear") {
				info.Disappearing = true
			}
		}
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
		if info.Disappearing || strings.Contains(strings.ToLower(raw), "disappearing message") {
			return nil, info, errors.New("Poof! Your messages vanished. Disappearing messages was on, so this export came back empty. Switch it off in the chat settings, export again, and let your memories stay.")
		}
		return nil, info, errors.New("No messages found. Upload the .txt or .zip made by WhatsApp's Export chat.")
	}
	return out, info, nil
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }
