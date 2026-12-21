package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
)

const quiet = 6 * time.Hour // a gap this long starts a new conversation

type Person struct {
	Name                                                       string
	Messages, Words, Media, Starts, Doubles, Laughs, Questions int
	Share                                                      int
	Reply                                                      string
	Emojis                                                     []Count
	replies                                                    []time.Duration
}

type Count struct {
	Key string
	N   int
}

type Wrapped struct {
	People                                  [2]*Person
	Messages, Words, Media, Streak, BusyN   int
	BusyDay, Month, Hour, Silence, From, To string
	TopWords, TopEmojis                     []Count
	Summary                                 []string
}

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("the a an and or but to of in on at is it i you u me my we he she they them this that for with so be am are was were do does did not no yes if as just have has had will can your im its what how when then there dey na e don go get") {
		stop[w] = true
	}
}

func Analyze(msgs []Message) (*Wrapped, error) {
	slices.SortStableFunc(msgs, func(a, b Message) int { return a.At.Compare(b.At) })
	w := &Wrapped{}
	people := map[string]*Person{}
	words, emojis, days, months := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	mine := map[string]map[string]int{}
	var hours [24]int
	var silence time.Duration
	var lastDay time.Time
	run := 0

	for i, m := range msgs {
		p := people[m.Sender]
		if p == nil {
			if len(people) == 2 {
				return nil, errors.New("This looks like a group chat. Upload a one-on-one chat.")
			}
			p = &Person{Name: m.Sender}
			w.People[len(people)] = p
			people[m.Sender] = p
			mine[m.Sender] = map[string]int{}
		}
		p.Messages++
		if i == 0 {
			p.Starts++
		} else {
			prev, gap := msgs[i-1], m.At.Sub(msgs[i-1].At)
			silence = max(silence, gap)
			switch {
			case gap >= quiet:
				p.Starts++
			case prev.Sender != m.Sender:
				p.replies = append(p.replies, gap)
			case gap >= 2*time.Minute:
				p.Doubles++
			}
		}
		day := m.At.Truncate(24 * time.Hour)
		if !day.Equal(lastDay) {
			if day.Sub(lastDay) == 24*time.Hour {
				run++
			} else {
				run = 1
			}
			w.Streak, lastDay = max(w.Streak, run), day
		}
		days[m.At.Format("2 January 2006")]++
		months[m.At.Format("January 2006")]++
		hours[m.At.Hour()]++

		text := strings.TrimSpace(strings.ReplaceAll(m.Text, "<This message was edited>", ""))
		low := strings.ToLower(text)
		if isMedia(low) {
			p.Media++
			continue
		}
		if low == "this message was deleted" || low == "you deleted this message" || low == "null" {
			continue
		}
		if strings.Contains(low, "?") {
			p.Questions++
		}
		laughed := false
		for _, f := range strings.Fields(low) {
			if strings.HasPrefix(f, "http") {
				continue
			}
			f = strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
			if f == "" {
				continue
			}
			p.Words++
			laughed = laughed || strings.HasPrefix(f, "lol") || strings.HasPrefix(f, "lmao") || strings.Contains(f, "haha") || f == "kmk"
			if !stop[f] && len([]rune(f)) > 1 {
				words[f]++
			}
		}
		if laughed || strings.ContainsAny(text, "😂🤣") {
			p.Laughs++
		}
		for _, e := range splitEmojis(text) {
			emojis[e]++
			mine[m.Sender][e]++
		}
	}
	if len(people) != 2 {
		return nil, errors.New("Only one person has messages here. Upload a chat between two people.")
	}

	for _, p := range w.People {
		w.Messages += p.Messages
		w.Words += p.Words
		w.Media += p.Media
		p.Emojis = top(mine[p.Name], 3)
		p.Reply = "no replies yet"
		if len(p.replies) > 0 {
			p.Reply = span(median(p.replies))
		}
	}
	w.People[0].Share = (w.People[0].Messages*100 + w.Messages/2) / w.Messages
	w.People[1].Share = 100 - w.People[0].Share
	busy := top(days, 1)[0]
	w.BusyDay, w.BusyN = busy.Key, busy.N
	w.Month = top(months, 1)[0].Key
	best := 0
	for h, n := range hours {
		if n > hours[best] {
			best = h
		}
	}
	w.Hour = time.Date(2000, 1, 1, best, 0, 0, 0, time.UTC).Format("3 PM")
	w.Silence = span(silence)
	w.From, w.To = msgs[0].At.Format("Jan 2006"), msgs[len(msgs)-1].At.Format("Jan 2006")
	w.TopWords, w.TopEmojis = top(words, 5), top(emojis, 5)
	w.Summary = summarize(w.People[0], w.People[1], hours)
	return w, nil
}

func summarize(a, b *Person, hours [24]int) []string {
	total, night, morning := 0, 0, 0
	for h, n := range hours {
		total += n
		if h >= 22 || h < 4 {
			night += n
		}
		if h >= 5 && h < 12 {
			morning += n
		}
	}
	out := []string{"Your chat runs right through the day."}
	if night*100 > total*35 {
		out[0] = "You two are night owls."
	} else if morning*100 > total*45 {
		out[0] = "You two do your best talking in the morning."
	}

	lead := func(x, y int, yes, even string) {
		switch {
		case x*10 > (x+y)*6:
			out = append(out, a.Name+" "+yes)
		case y*10 > (x+y)*6:
			out = append(out, b.Name+" "+yes)
		case even != "":
			out = append(out, even)
		}
	}
	lead(a.Starts, b.Starts, "usually starts the conversation.", "You both start conversations about equally.")
	if len(a.replies) > 0 && len(b.replies) > 0 {
		x, y := a, b
		if median(y.replies) < median(x.replies) {
			x, y = y, x
		}
		if median(y.replies)-median(x.replies) >= time.Minute {
			out = append(out, fmt.Sprintf("%s replies faster: typically %s, against %s for %s.", x.Name, x.Reply, y.Reply, y.Name))
		} else {
			out = append(out, "You reply to each other at about the same speed.")
		}
	}
	// Average words per message, times 100.
	lead(a.Words*100/max(1, a.Messages-a.Media), b.Words*100/max(1, b.Messages-b.Media), "writes the longer messages.", "Your messages are about the same length.")
	lead(a.Doubles, b.Doubles, "is the double-texter.", "")
	lead(a.Questions, b.Questions, "asks most of the questions.", "")
	lead(a.Laughs, b.Laughs, "laughs more in this chat.", "")
	return out
}

func isMedia(s string) bool {
	if s == "<media omitted>" || strings.HasSuffix(s, "(file attached)") {
		return true
	}
	for _, k := range []string{"image", "video", "audio", "sticker", "gif", "document", "video note", "contact card"} {
		if strings.HasSuffix(s, k+" omitted") {
			return true
		}
	}
	return false
}

// splitEmojis keeps skin tones, joined emojis and flags in one piece.
func splitEmojis(s string) (out []string) {
	r := []rune(s)
	flag := func(c rune) bool { return c >= 0x1F1E6 && c <= 0x1F1FF }
	for i := 0; i < len(r); i++ {
		c := r[i]
		if !(c >= 0x1F000 && c <= 0x1FAFF || c >= 0x2600 && c <= 0x27BF || c == 0x2B50) {
			continue
		}
		j := i + 1
		if flag(c) && j < len(r) && flag(r[j]) {
			j++
		}
		for j < len(r) {
			if r[j] == 0xFE0F || r[j] >= 0x1F3FB && r[j] <= 0x1F3FF || r[j] >= 0xE0020 && r[j] <= 0xE007F {
				j++
			} else if r[j] == 0x200D && j+1 < len(r) {
				j += 2
			} else {
				break
			}
		}
		out = append(out, string(r[i:j]))
		i = j - 1
	}
	return out
}

func top(m map[string]int, n int) []Count {
	var c []Count
	for k, v := range m {
		c = append(c, Count{k, v})
	}
	slices.SortFunc(c, func(a, b Count) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return strings.Compare(a.Key, b.Key)
	})
	return c[:min(n, len(c))]
}

func median(d []time.Duration) time.Duration {
	s := slices.Clone(d)
	slices.Sort(s)
	return s[len(s)/2]
}

func span(d time.Duration) string {
	n, unit := int(d/(24*time.Hour)), "day"
	if d < time.Minute {
		return "under a minute"
	} else if d < time.Hour {
		n, unit = int(d/time.Minute), "minute"
	} else if d < 48*time.Hour {
		n, unit = int(d/time.Hour), "hour"
	}
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}
