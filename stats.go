package main

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
)

const quiet = 6 * time.Hour // a gap this long starts a new conversation

type Person struct {
	Name                                                                                   string
	Messages, Words, Media, Starts, Doubles, Laughs, Questions, Characters, Exclaims, Caps int
	Night, Morning, EmojisN, FirstReplies, LastWords                                       int
	Share, WordShare, QuestionRate, ExclaimRate, CapsRate                                  int
	AvgWords                                                                               float64
	Reply                                                                                  string
	Emojis                                                                                 []Count
	SignatureEmoji                                                                         Count
	replies                                                                                []time.Duration
}

type Count struct {
	Key string
	N   int
	By  string
}

type Bar struct {
	Key    string
	N, Pct int
}

type HourBar struct {
	Label  string
	N, Pct int
}

type DistinctWord struct {
	Name, Word   string
	Mine, Theirs int
}

type Comeback struct {
	Name, Text, When, Span string
}

type EmojiMsg struct {
	Name, Text string
	Count      int
}

type Award struct {
	Title, Name, Detail string
}

type Wrapped struct {
	People                                     [2]*Person
	Messages, Words, Media, BusyN              int
	Characters, ActiveDays, LongestStreak      int
	AvgPerDay                                  float64
	ExchangeMessages                           int
	WeekdayN, WeekendN, WeekdayPct, WeekendPct int
	BusyDay, BusyWeekday, Month, Hour, Year    string
	From, To, FirstMessage                     string
	LastMessage, Anniversary, ExchangeSpan     string
	ExchangePeople                             string
	ChatStatus, ChatStory                      string
	FastestReply, FastestReplyName             string
	SlowestReply, SlowestReplyName             string
	LongestSilence, EmojiMonth                 string
	Comeback                                   *Comeback
	EmojiHeavy                                 *EmojiMsg
	TopWords, TopEmojis, Phrases, SharedWords  []Count
	MonthBars                                  []Bar
	Hours                                      []HourBar
	Distinct                                   []DistinctWord
	Awards                                     []Award
	Summary                                    []string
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
	words, emojis, days, months, years := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	mine := map[string]map[string]int{}
	wordMine := map[string]map[string]int{}
	activeDays := map[string]bool{}
	phrases := map[string]int{}
	emojiMonths := map[string]int{}
	weekdays := map[string]int{}
	var hours [24]int
	conversationStart := 0
	conversationPeople := map[string]bool{}
	bestExchangeDuration := time.Duration(0)
	longestGap := time.Duration(0)
	comebackIdx := -1
	emojiHeavyCount := 0
	emojiHeavy := &EmojiMsg{}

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
		if h := m.At.Hour(); h >= 22 || h < 4 {
			p.Night++
		} else if h >= 5 && h < 12 {
			p.Morning++
		}
		if i == 0 {
			p.Starts++
		} else {
			prev, gap := msgs[i-1], m.At.Sub(msgs[i-1].At)
			if gap >= quiet {
				updateExchange(w, msgs[conversationStart:i], conversationPeople, &bestExchangeDuration)
				if pp := personByName(w, prev.Sender); pp != nil {
					pp.LastWords++
				}
				conversationStart = i
				conversationPeople = map[string]bool{}
				p.Starts++
			} else if prev.Sender != m.Sender {
				p.replies = append(p.replies, gap)
			} else if gap >= 2*time.Minute {
				p.Doubles++
			}
			if gap > longestGap {
				longestGap = gap
				comebackIdx = i
			}
		}
		conversationPeople[m.Sender] = true
		activeDays[m.At.Format("2006-01-02")] = true
		days[m.At.Format("2 January 2006")]++
		months[m.At.Format("January 2006")]++
		years[m.At.Format("2006")]++
		weekdays[m.At.Weekday().String()]++
		hours[m.At.Hour()]++

		text := strings.TrimSpace(strings.ReplaceAll(m.Text, "<This message was edited>", ""))
		low := strings.ToLower(text)
		if category := mediaCategory(low); category != "" {
			p.Media++
			continue
		}
		if low == "this message was deleted" || low == "you deleted this message" || low == "null" {
			continue
		}
		p.Characters += len([]rune(text))
		if strings.Contains(low, "?") {
			p.Questions++
		}
		if strings.Contains(low, "!") {
			p.Exclaims++
		}
		if allCaps(text) {
			p.Caps++
		}
		laughed := false
		var tokens []string
		for _, f := range strings.Fields(low) {
			if strings.HasPrefix(f, "http") {
				continue
			}
			f = strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
			if f == "" {
				continue
			}
			tokens = append(tokens, f)
			p.Words++
			laughed = laughed || strings.HasPrefix(f, "lol") || strings.HasPrefix(f, "lmao") || strings.Contains(f, "haha") || f == "kmk"
			if !stop[f] && len([]rune(f)) > 1 {
				words[f]++
				if wordMine[f] == nil {
					wordMine[f] = map[string]int{}
				}
				wordMine[f][m.Sender]++
			}
		}
		for _, n := range []int{2, 3} {
			for j := 0; j+n <= len(tokens); j++ {
				parts := tokens[j : j+n]
				meaningful := false
				for _, t := range parts {
					if !stop[t] {
						meaningful = true
					}
				}
				if meaningful {
					phrases[strings.Join(parts, " ")]++
				}
			}
		}
		if laughed || strings.ContainsAny(text, "😂🤣") {
			p.Laughs++
		}
		es := splitEmojis(text)
		for _, e := range es {
			emojis[e]++
			mine[m.Sender][e]++
		}
		if len(es) > 0 {
			p.EmojisN += len(es)
			emojiMonths[m.At.Format("January 2006")] += len(es)
			if len(es) > emojiHeavyCount {
				emojiHeavyCount = len(es)
				emojiHeavy = &EmojiMsg{Name: m.Sender, Text: snippet(text), Count: len(es)}
			}
		}
	}
	updateExchange(w, msgs[conversationStart:], conversationPeople, &bestExchangeDuration)
	if pp := personByName(w, msgs[len(msgs)-1].Sender); pp != nil {
		pp.LastWords++
	}
	if len(people) != 2 {
		return nil, errors.New("Only one person has messages here. Upload a chat between two people.")
	}

	for _, p := range w.People {
		w.Messages += p.Messages
		w.Words += p.Words
		w.Media += p.Media
		w.Characters += p.Characters
		p.Emojis = top(mine[p.Name], 3)
		if len(p.Emojis) > 0 {
			p.SignatureEmoji = p.Emojis[0]
		}
		p.Reply = "no replies yet"
		if len(p.replies) > 0 {
			p.Reply = span(median(p.replies))
		}
	}
	w.People[0].Share = (w.People[0].Messages*100 + w.Messages/2) / w.Messages
	w.People[1].Share = 100 - w.People[0].Share
	if w.Words > 0 {
		w.People[0].WordShare = (w.People[0].Words*100 + w.Words/2) / w.Words
		w.People[1].WordShare = 100 - w.People[0].WordShare
	}
	for _, p := range w.People {
		p.AvgWords = float64(p.Words) / float64(max(1, p.Messages-p.Media))
		p.QuestionRate = p.Questions * 100 / max(1, p.Messages)
		p.ExclaimRate = p.Exclaims * 100 / max(1, p.Messages)
		p.CapsRate = p.Caps * 100 / max(1, p.Messages)
	}

	w.ActiveDays = len(activeDays)
	w.AvgPerDay = float64(w.Messages) / float64(max(1, w.ActiveDays))

	busy := top(days, 1)[0]
	w.BusyDay, w.BusyN = busy.Key, busy.N
	w.BusyWeekday = topWeekdays(weekdays)[0].Key
	w.Month = top(months, 1)[0].Key
	w.Year = top(years, 1)[0].Key
	best := 0
	for h, n := range hours {
		if n > hours[best] {
			best = h
		}
	}
	w.Hour = time.Date(2000, 1, 1, best, 0, 0, 0, time.UTC).Format("3 PM")
	w.From, w.To = msgs[0].At.Format("Jan 2006"), msgs[len(msgs)-1].At.Format("Jan 2006")
	w.FirstMessage = msgs[0].At.Format("2 January 2006, 3:04 PM")
	w.LastMessage = msgs[len(msgs)-1].At.Format("2 January 2006, 3:04 PM")
	w.Anniversary = msgs[0].At.Format("2 January")
	w.ExchangeSpan = span(bestExchangeDuration)

	// Hour-of-day heatmap and busiest-month bars.
	maxHour := 0
	for _, n := range hours {
		if n > maxHour {
			maxHour = n
		}
	}
	for h := 0; h < 24; h++ {
		pct := 0
		if maxHour > 0 {
			pct = hours[h] * 100 / maxHour
		}
		if hours[h] > 0 && pct < 4 {
			pct = 4
		}
		label := ""
		switch h {
		case 0:
			label = "12a"
		case 6:
			label = "6a"
		case 12:
			label = "12p"
		case 18:
			label = "6p"
		}
		w.Hours = append(w.Hours, HourBar{Label: label, N: hours[h], Pct: pct})
	}
	if mb := top(months, 6); len(mb) > 0 {
		maxMonth := mb[0].N
		for _, c := range mb {
			w.MonthBars = append(w.MonthBars, Bar{Key: c.Key, N: c.N, Pct: c.N * 100 / maxMonth})
		}
	}
	weekend := weekdays["Saturday"] + weekdays["Sunday"]
	w.WeekendN = weekend
	w.WeekdayN = w.Messages - weekend
	if w.Messages > 0 {
		w.WeekendPct = (weekend*100 + w.Messages/2) / w.Messages
		w.WeekdayPct = 100 - w.WeekendPct
	}

	// Longest daily streak.
	keys := make([]string, 0, len(activeDays))
	for k := range activeDays {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	streak, bestStreak := 0, 0
	var prevDay time.Time
	for i, k := range keys {
		d, _ := time.Parse("2006-01-02", k)
		if i == 0 || !d.Equal(prevDay.AddDate(0, 0, 1)) {
			streak = 1
		} else {
			streak++
		}
		if streak > bestStreak {
			bestStreak = streak
		}
		prevDay = d
	}
	w.LongestStreak = bestStreak

	// Fastest and slowest replies across both people.
	var fastest, slowest time.Duration
	for _, p := range w.People {
		for _, d := range p.replies {
			if w.FastestReplyName == "" || d < fastest {
				fastest = d
				w.FastestReplyName = p.Name
			}
			if w.SlowestReplyName == "" || d > slowest {
				slowest = d
				w.SlowestReplyName = p.Name
			}
		}
	}
	if w.FastestReplyName != "" {
		w.FastestReply = span(fastest)
		w.SlowestReply = span(slowest)
	}
	if longestGap > 0 {
		w.LongestSilence = span(longestGap)
	}
	if comebackIdx > 0 {
		m := msgs[comebackIdx]
		w.Comeback = &Comeback{
			Name: m.Sender,
			Text: snippet(m.Text),
			When: m.At.Format("2 January 2006, 3:04 PM"),
			Span: span(m.At.Sub(msgs[comebackIdx-1].At)),
		}
	}
	if emojiHeavyCount > 0 {
		w.EmojiHeavy = emojiHeavy
	}
	if em := top(emojiMonths, 1); len(em) > 0 {
		w.EmojiMonth = em[0].Key
	}

	w.TopWords, w.TopEmojis = top(words, 5), top(emojis, 5)
	for i := range w.TopWords {
		w.TopWords[i].By = owners(wordMine[w.TopWords[i].Key])
	}

	// Shared and distinctive words.
	a, b := w.People[0], w.People[1]
	var shared []Count
	for word, n := range words {
		if wordMine[word][a.Name] > 0 && wordMine[word][b.Name] > 0 {
			shared = append(shared, Count{Key: word, N: n})
		}
	}
	slices.SortFunc(shared, func(x, y Count) int {
		if x.N != y.N {
			return y.N - x.N
		}
		return strings.Compare(x.Key, y.Key)
	})
	if len(shared) > 5 {
		shared = shared[:5]
	}
	w.SharedWords = shared
	for _, p := range w.People {
		other := a
		if other.Name == p.Name {
			other = b
		}
		bestWord, bestMine, bestTheirs, found := "", 0, 0, false
		for word, mineCount := range wordMine[p.Name] {
			theirs := wordMine[other.Name][word]
			if mineCount >= 2 && mineCount > theirs {
				diff := mineCount - theirs
				if !found || diff > bestMine-bestTheirs || (diff == bestMine-bestTheirs && mineCount > bestMine) {
					bestWord, bestMine, bestTheirs, found = word, mineCount, theirs, true
				}
			}
		}
		if found {
			w.Distinct = append(w.Distinct, DistinctWord{Name: p.Name, Word: bestWord, Mine: bestMine, Theirs: bestTheirs})
		}
	}

	// Repeated phrases (bigrams and trigrams).
	for k, n := range phrases {
		if n >= 2 {
			w.Phrases = append(w.Phrases, Count{Key: k, N: n})
		}
	}
	slices.SortFunc(w.Phrases, func(x, y Count) int {
		if x.N != y.N {
			return y.N - x.N
		}
		return strings.Compare(x.Key, y.Key)
	})
	if len(w.Phrases) > 5 {
		w.Phrases = w.Phrases[:5]
	}

	w.Awards = awards(w)
	w.Summary = summarize(w.People[0], w.People[1])
	w.ChatStatus, w.ChatStory = chatStory(w, hours)
	return w, nil
}

func awards(w *Wrapped) []Award {
	a, b := w.People[0], w.People[1]
	out := []Award{}
	if len(a.replies) > 0 && len(b.replies) > 0 {
		ma, mb := median(a.replies), median(b.replies)
		if ma != mb {
			winner := a
			if mb < ma {
				winner = b
			}
			out = append(out, Award{Title: "Fastest Replier", Name: winner.Name, Detail: "typically replies in " + winner.Reply})
		}
	}
	pick := func(title string, more func(*Person) int, detail func(*Person) string) {
		av, bv := more(a), more(b)
		if av == bv {
			return
		}
		winner := a
		if bv > av {
			winner = b
		}
		out = append(out, Award{Title: title, Name: winner.Name, Detail: detail(winner)})
	}
	pick("Night Owl", func(p *Person) int { return p.Night }, func(p *Person) string {
		return fmt.Sprintf("%d late-night messages", p.Night)
	})
	pick("Early Bird", func(p *Person) int { return p.Morning }, func(p *Person) string {
		return fmt.Sprintf("%d morning messages", p.Morning)
	})
	pick("Wordiest", func(p *Person) int { return p.Words }, func(p *Person) string {
		return fmt.Sprintf("%d words sent", p.Words)
	})
	pick("Emoji Champion", func(p *Person) int { return p.EmojisN }, func(p *Person) string {
		return fmt.Sprintf("%d emojis used", p.EmojisN)
	})
	pick("Conversation Starter", func(p *Person) int { return p.Starts }, func(p *Person) string {
		return fmt.Sprintf("started %d conversations", p.Starts)
	})
	pick("Last Word Champion", func(p *Person) int { return p.LastWords }, func(p *Person) string {
		return fmt.Sprintf("%d final messages", p.LastWords)
	})
	pick("Most Dramatic Punctuator", func(p *Person) int { return p.Exclaims }, func(p *Person) string {
		return fmt.Sprintf("%d messages with !", p.Exclaims)
	})
	pick("Double-Text Champion", func(p *Person) int { return p.Doubles }, func(p *Person) string {
		return fmt.Sprintf("%d double texts", p.Doubles)
	})
	return out
}

func allCaps(s string) bool {
	letters, upper := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	return letters >= 2 && upper == letters
}

func snippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return s
}

func personByName(w *Wrapped, name string) *Person {
	for _, p := range w.People {
		if p != nil && p.Name == name {
			return p
		}
	}
	return nil
}

func chatStory(w *Wrapped, hours [24]int) (string, string) {
	total, night, morning, laughs, questions := 0, 0, 0, 0, 0
	for h, n := range hours {
		total += n
		if h >= 22 || h < 4 {
			night += n
		}
		if h >= 5 && h < 12 {
			morning += n
		}
	}
	for _, p := range w.People {
		laughs += p.Laughs
		questions += p.Questions
	}
	switch {
	case night*100 > total*35:
		return "The After-Hours Hotline", fmt.Sprintf("%d%% of your messages landed between 10 PM and 4 AM. Your chat's peak hour was %s.", night*100/total, w.Hour)
	case morning*100 > total*45:
		return "The Morning Check-In", fmt.Sprintf("%d%% of your messages arrived before noon. Your most active hour was %s.", morning*100/total, w.Hour)
	case laughs*100 > total*18:
		return "The Laugh Track", fmt.Sprintf("At least %d messages brought a laugh or a 😂/🤣. The jokes are part of the routine.", laughs)
	case questions*100 > total*22:
		return "The Deep-Dive Duo", fmt.Sprintf("You asked %d questions between you. This chat keeps the conversation moving.", questions)
	default:
		return "The Daily Debrief", fmt.Sprintf("You kept the conversation going from %s to %s, with %s as your busiest weekday.", w.From, w.To, w.BusyWeekday)
	}
}

func summarize(a, b *Person) []string {
	out := []string{}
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
	return mediaCategory(s) != ""
}

func mediaCategory(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "(file attached)") {
		name := strings.TrimSpace(strings.TrimSuffix(s, "(file attached)"))
		switch strings.ToLower(path.Ext(name)) {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic":
			return "image"
		case ".mp4", ".mov", ".avi", ".mkv", ".3gp":
			return "video"
		case ".mp3", ".m4a", ".wav", ".ogg", ".opus", ".aac":
			return "audio"
		case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".zip":
			return "document"
		default:
			return "other"
		}
	}
	if s == "<media omitted>" {
		return "other"
	}
	for _, category := range []string{"image", "video", "audio", "sticker", "gif", "document", "video note", "contact card"} {
		if strings.HasSuffix(s, category+" omitted") {
			switch category {
			case "video note":
				return "video"
			case "contact card":
				return "other"
			default:
				return category
			}
		}
	}
	return ""
}

func updateExchange(w *Wrapped, msgs []Message, people map[string]bool, best *time.Duration) {
	if len(people) < 2 || len(msgs) == 0 {
		return
	}
	for _, m := range msgs[1:] {
		if m.Sender != msgs[0].Sender {
			if p := personByName(w, m.Sender); p != nil {
				p.FirstReplies++
			}
			break
		}
	}
	duration := msgs[len(msgs)-1].At.Sub(msgs[0].At)
	if len(msgs) > w.ExchangeMessages || len(msgs) == w.ExchangeMessages && duration > *best {
		w.ExchangeMessages = len(msgs)
		*best = duration
		names := make([]string, 0, 2)
		seen := map[string]bool{}
		for _, m := range msgs {
			if !seen[m.Sender] {
				seen[m.Sender] = true
				names = append(names, m.Sender)
			}
		}
		w.ExchangePeople = strings.Join(names, " ↔ ")
	}
}

func topWeekdays(m map[string]int) []Count {
	order := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	var c []Count
	for _, day := range order {
		c = append(c, Count{Key: day, N: m[day]})
	}
	rank := map[string]int{}
	for i, day := range order {
		rank[day] = i
	}
	slices.SortFunc(c, func(a, b Count) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return rank[a.Key] - rank[b.Key]
	})
	return c
}

// splitEmojis keeps skin tones, joined emojis and flags in one piece.
func splitEmojis(s string) (out []string) {
	r := []rune(s)
	flag := func(c rune) bool { return c >= 0x1F1E6 && c <= 0x1F1FF }
	for i := 0; i < len(r); i++ {
		c := r[i]
		if (c == '#' || c == '*' || c >= '0' && c <= '9') && i+1 < len(r) {
			j := i + 1
			if r[j] == 0xFE0F {
				j++
			}
			if j < len(r) && r[j] == 0x20E3 {
				out = append(out, string(r[i:j+1]))
				i = j
				continue
			}
		}
		if !isEmojiBase(c) {
			continue
		}
		j := consumeEmojiModifiers(r, i+1)
		if flag(c) && j < len(r) && flag(r[j]) {
			j++
		}
		for j+1 < len(r) && r[j] == 0x200D && isEmojiBase(r[j+1]) {
			j = consumeEmojiModifiers(r, j+2)
		}
		out = append(out, string(r[i:j]))
		i = j - 1
	}
	return out
}

func isEmojiBase(c rune) bool {
	return c >= 0x1F000 && c <= 0x1FAFF ||
		c >= 0x2600 && c <= 0x27BF ||
		c >= 0x2300 && c <= 0x23FF ||
		c >= 0x2B00 && c <= 0x2BFF ||
		c == 0x00A9 || c == 0x00AE || c == 0x203C || c == 0x2049 ||
		c == 0x2122 || c == 0x2139 || c == 0x3030 || c == 0x303D ||
		c == 0x3297 || c == 0x3299
}

func consumeEmojiModifiers(r []rune, j int) int {
	for j < len(r) && (r[j] == 0xFE0F || r[j] >= 0x1F3FB && r[j] <= 0x1F3FF || r[j] >= 0xE0020 && r[j] <= 0xE007F) {
		j++
	}
	return j
}

func top(m map[string]int, n int) []Count {
	var c []Count
	for k, v := range m {
		c = append(c, Count{Key: k, N: v})
	}
	slices.SortFunc(c, func(a, b Count) int {
		if a.N != b.N {
			return b.N - a.N
		}
		return strings.Compare(a.Key, b.Key)
	})
	return c[:min(n, len(c))]
}

// owners reports the person or people who used a word most often.
func owners(m map[string]int) string {
	if len(m) == 0 {
		return ""
	}
	c := top(m, len(m))
	best := c[0].N
	names := []string{c[0].Key}
	for _, person := range c[1:] {
		if person.N != best {
			break
		}
		names = append(names, person.Key)
	}
	if len(names) == 1 {
		return fmt.Sprintf("%s (%d)", names[0], best)
	}
	return fmt.Sprintf("%s (%d each)", strings.Join(names, " & "), best)
}

func median(d []time.Duration) time.Duration {
	s := slices.Clone(d)
	slices.Sort(s)
	return s[len(s)/2]
}

func span(d time.Duration) string {
	if d < time.Minute {
		return "under a minute"
	}
	if d < time.Hour {
		return quantity(int(d/time.Minute), "minute")
	}
	if d < 24*time.Hour {
		return quantity(int(d/time.Hour), "hour")
	}
	days := int(d / (24 * time.Hour))
	hours := int(d/time.Hour) % 24
	if hours == 0 {
		return quantity(days, "day")
	}
	return quantity(days, "day") + " " + quantity(hours, "hour")
}

func quantity(n int, unit string) string {
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}
