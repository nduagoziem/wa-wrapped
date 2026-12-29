package main

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	rake "github.com/afjoseph/rake.go"
	"github.com/forPelevin/gomoji"
	"github.com/orsinium-labs/stopwords"
	"github.com/rivo/uniseg"
)

const quiet = 6 * time.Hour // a gap this long starts a new conversation

type Person struct {
	Name                                                                                             string
	Messages, Words, Media, Stickers, Starts, Doubles, Laughs, Questions, Characters, Exclaims, Caps int
	Night, Morning, EmojisN, FirstReplies, LastWords                                                 int
	Share, WordShare, QuestionRate, ExclaimRate, CapsRate                                            int
	AvgWords                                                                                         float64
	Reply                                                                                            string
	Emojis                                                                                           []Count
	EmojiRank                                                                                        []Count
	SignatureEmoji                                                                                   Count
	replies                                                                                          []time.Duration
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

type EmojiWar struct {
	AName, BName   string
	AEmoji, BEmoji string
	ACount, BCount int
	Winner, Detail string
	ATop, BTop     []Count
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
	FirstSender, FirstText, LastSender         string
	LastText                                   string
	ExchangePeople                             string
	ChatStatus, ChatStory                      string
	FastestReply, FastestReplyName             string
	SlowestReply, SlowestReplyName             string
	LongestSilence, EmojiMonth                 string
	Comeback                                   *Comeback
	EmojiHeavy                                 *EmojiMsg
	EmojiWar                                   *EmojiWar
	TopWords, TopEmojis, Phrases, SharedWords  []Count
	EmojiRanking, StickerRanking               []Bar
	MonthBars                                  []Bar
	Hours                                      []HourBar
	Distinct                                   []DistinctWord
	Awards                                     []Award
	ShortVersion                               []string
}

var stop = map[string]bool{}

// Words that come from WhatsApp media placeholders, not from real chat.
var junkWords = map[string]bool{
	"omitted": true, "attached": true, "unsupported": true, "media": true,
	"sticker": true, "vcard": true, "null": true, "deleted": true,
}

var englishStopwords = sync.OnceValue(func() *stopwords.Stopwords { return stopwords.MustGet("en") })

func init() {
	for _, w := range strings.Fields("the a an and or but to of in on at is it i you u me my we he she they them this that for with so be am are was were do does did not no yes if as just have has had will can your im its what how when then there dey na e don go get") {
		stop[w] = true
	}
}

func Analyze(msgs []Message) (*Wrapped, error) {
	return AnalyzeChat(msgs, ChatInfo{})
}

// AnalyzeChat builds the wrapped stats and uses chat details such as
// disappearing messages to pick the longest silence gap.
func AnalyzeChat(msgs []Message, info ChatInfo) (*Wrapped, error) {
	slices.SortStableFunc(msgs, func(a, b Message) int { return a.At.Compare(b.At) })
	var err error
	msgs, err = resolveSenders(msgs)
	if err != nil {
		return nil, err
	}
	en := englishStopwords()
	w := &Wrapped{}
	people := map[string]*Person{}
	words, emojis, days, months, years := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	mine := map[string]map[string]int{}
	wordMine := map[string]map[string]int{}
	activeDays := map[string]bool{}
	cleanedMsgs := [][]string{}
	emojiMonths := map[string]int{}
	weekdays := map[string]int{}
	var hours [24]int
	conversationStart := 0
	conversationPeople := map[string]bool{}
	bestExchangeDuration := time.Duration(0)
	var gaps []struct {
		d   time.Duration
		idx int
	}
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
			if gap >= quiet {
				gaps = append(gaps, struct {
					d   time.Duration
					idx int
				}{gap, i})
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
			if category == "sticker" {
				p.Stickers++
			}
			continue
		}
		if placeholderMessage(low) {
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
			if !stop[f] && !en.Contains(f) && !junkWords[f] && len([]rune(f)) > 1 {
				words[f]++
				if wordMine[f] == nil {
					wordMine[f] = map[string]int{}
				}
				wordMine[f][m.Sender]++
			}
		}
		if len(tokens) > 0 {
			cleanedMsgs = append(cleanedMsgs, tokens)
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
		p.EmojiRank = top(mine[p.Name], 5)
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
	first, last := msgs[0], msgs[len(msgs)-1]
	w.FirstMessage = first.At.Format("2 January 2006, 3:04 PM")
	w.LastMessage = last.At.Format("2 January 2006, 3:04 PM")
	w.FirstSender, w.FirstText = first.Sender, messageText(first.Text)
	w.LastSender, w.LastText = last.Sender, messageText(last.Text)
	w.Anniversary = first.At.Format("2 January")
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
	// Sort the silence gaps from longest to shortest. Disappearing messages
	// can erase a chat and fake a long gap, so use the second gap then.
	slices.SortStableFunc(gaps, func(a, b struct {
		d   time.Duration
		idx int
	}) int {
		switch {
		case a.d > b.d:
			return -1
		case a.d < b.d:
			return 1
		}
		return 0
	})
	if info.Disappearing {
		if len(gaps) >= 2 {
			gaps = gaps[1:]
		} else {
			gaps = nil
		}
	}
	longestGap := time.Duration(0)
	comebackIdx := -1
	if len(gaps) > 0 {
		longestGap = gaps[0].d
		comebackIdx = gaps[0].idx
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

	rakeStops := stopListForRake(cleanedMsgs, en)
	rakePairs := rakeSinceKeys(cleanedMsgs, rakeStops)
	w.TopWords = rakeTopWords(rakePairs, words, wordMine)
	w.TopEmojis = top(emojis, 5)
	if er := top(emojis, 8); len(er) > 0 {
		maxN := er[0].N
		for _, c := range er {
			w.EmojiRanking = append(w.EmojiRanking, Bar{Key: c.Key, N: c.N, Pct: c.N * 100 / maxN})
		}
	}

	// Shared and distinctive words.
	a, b := w.People[0], w.People[1]
	if a.Stickers > 0 || b.Stickers > 0 {
		ranking := []*Person{a, b}
		slices.SortStableFunc(ranking, func(x, y *Person) int { return y.Stickers - x.Stickers })
		maxStickers := ranking[0].Stickers
		for _, p := range ranking {
			pct := 0
			if maxStickers > 0 {
				pct = p.Stickers * 100 / maxStickers
			}
			w.StickerRanking = append(w.StickerRanking, Bar{Key: p.Name, N: p.Stickers, Pct: pct})
		}
	}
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

	// Repeated phrases extracted with RAKE.
	w.Phrases = rakePhrases(rakePairs, cleanedMsgs)
	w.EmojiWar = emojiWar(a, b)

	w.Awards = awards(w)
	w.ChatStatus, w.ChatStory = chatStory(w, hours)
	w.ShortVersion = append(shortVersion(w), summarize(a, b)...)
	return w, nil
}

// senderRange stores one sender label and the time range where it appears.
type senderRange struct {
	name        string
	count       int
	first, last time.Time
}

// resolveSenders finds the real people in the chat. A one-on-one export can
// show more than two names. A contact can change their name or phone number
// mid-chat, so the old label stops when the new label starts. A pasted line in
// a message can also look like a message header. Merge labels whose times do
// not overlap, ignore tiny stray labels, and return the group chat error only
// when three or more people wrote enough messages to be real.
func resolveSenders(msgs []Message) ([]Message, error) {
	ranges := map[string]*senderRange{}
	var order []*senderRange
	for _, m := range msgs {
		r := ranges[m.Sender]
		if r == nil {
			r = &senderRange{name: m.Sender, first: m.At, last: m.At}
			ranges[m.Sender] = r
			order = append(order, r)
		}
		r.count++
		if m.At.Before(r.first) {
			r.first = m.At
		}
		if m.At.After(r.last) {
			r.last = m.At
		}
	}
	if len(order) <= 2 {
		return msgs, nil
	}

	// Merge two labels that never appear at the same time. This is what a
	// rename or a phone number change looks like in an export: the old label
	// stops, the new label starts, and the other person writes across both.
	idents := order
	alias := map[string]string{}
	for len(idents) > 2 {
		var keep, drop *senderRange
		for i := 0; i < len(idents) && drop == nil; i++ {
			for j := i + 1; j < len(idents); j++ {
				a, b := idents[i], idents[j]
				// Put the earlier label in a and the later label in b.
				if b.last.Before(a.first) {
					a, b = b, a
				}
				if !a.last.Before(b.first) {
					continue // both labels write at the same time
				}
				// Another person must write across the gap between the two
				// labels. A stray pasted line has no such person around it.
				spans := false
				for _, k := range idents {
					if k != a && k != b && !k.first.After(a.last) && !k.last.Before(b.first) {
						spans = true
						break
					}
				}
				if !spans {
					continue
				}
				keep, drop = a, b
				// Keep the busier label; on a tie keep the newer label.
				if b.count > a.count || (b.count == a.count && b.first.After(a.first)) {
					keep, drop = b, a
				}
				break
			}
		}
		if drop == nil {
			break
		}
		alias[drop.name] = keep.name
		// Labels already merged into drop now belong to keep.
		for name, target := range alias {
			if target == drop.name {
				alias[name] = keep.name
			}
		}
		keep.count += drop.count
		if drop.first.Before(keep.first) {
			keep.first = drop.first
		}
		if drop.last.After(keep.last) {
			keep.last = drop.last
		}
		next := make([]*senderRange, 0, len(idents)-1)
		for _, id := range idents {
			if id != drop {
				next = append(next, id)
			}
		}
		idents = next
	}

	// Ignore labels that are too small to be a real person. These are mostly
	// lines pasted inside a message that look like a new message header.
	noise := map[string]bool{}
	if len(idents) > 2 {
		slices.SortStableFunc(idents, func(a, b *senderRange) int { return b.count - a.count })
		tiny := max(1, len(msgs)/100) // up to 1% of the chat
		for _, id := range idents[2:] {
			if id.count <= tiny {
				noise[id.name] = true
			}
		}
		if len(idents)-len(noise) > 2 {
			return nil, errors.New("This looks like a group chat. Upload a one-on-one chat.")
		}
	}

	// Point every old label to its final label, then drop stray labels.
	final := map[string]string{}
	for name := range ranges {
		cur := name
		for {
			next, ok := alias[cur]
			if !ok || next == cur {
				break
			}
			cur = next
		}
		final[name] = cur
	}
	out := make([]Message, 0, len(msgs))
	for _, m := range msgs {
		name := final[m.Sender]
		if noise[name] {
			continue
		}
		m.Sender = name
		out = append(out, m)
	}
	return out, nil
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

// messageText keeps the exact wording of the first and last messages for the
// anniversary slide. Very long messages are cut to fit the screen.
func messageText(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "<This message was edited>", ""))
	r := []rune(s)
	if len(r) > 280 {
		return string(r[:279]) + "…"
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
	a, b := w.People[0], w.People[1]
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

	title := "The Daily Debrief"
	var parts []string
	switch {
	case total > 0 && night*100 > total*35:
		title = "The After-Hours Hotline"
		parts = append(parts, fmt.Sprintf("Most of your words found each other late at night — %d%% of them arrived between 10 PM and 4 AM, when the world was quiet and this chat was not.", night*100/total))
	case total > 0 && morning*100 > total*45:
		title = "The Morning Check-In"
		parts = append(parts, fmt.Sprintf("Your days often began with each other — %d%% of your messages arrived before noon, like a small sign that someone was thinking of you.", morning*100/total))
	case total > 0 && laughs*100 > total*18:
		title = "The Laugh Track"
		parts = append(parts, fmt.Sprintf("Some chats are serious. Yours laughs out loud — at least %d messages carried a laugh, a 😂 or a 🤣, and those jokes became part of your everyday language.", laughs))
	case total > 0 && questions*100 > total*22:
		title = "The Deep-Dive Duo"
		parts = append(parts, fmt.Sprintf("You never run out of things to ask each other — %d questions between you, each one a small door into the other person's day.", questions))
	default:
		parts = append(parts, fmt.Sprintf("You kept showing up for each other from %s to %s, turning ordinary days into something worth remembering.", w.From, w.To))
	}
	parts = append(parts, fmt.Sprintf("Across %d messages and %d active days, this stopped being just a chat. It became the place where your days met.", w.Messages, w.ActiveDays))
	if w.LongestStreak >= 2 {
		parts = append(parts, fmt.Sprintf("For %d days in a row, one of you always came back to the other.", w.LongestStreak))
	}
	if w.Comeback != nil {
		parts = append(parts, fmt.Sprintf("Even after %s of silence, %s reached out again and found you.", w.Comeback.Span, w.Comeback.Name))
	}
	if a.Starts > 0 && b.Starts > 0 {
		if a.Starts >= b.Starts*2 || b.Starts >= a.Starts*2 {
			starter := a
			if b.Starts > a.Starts {
				starter = b
			}
			parts = append(parts, fmt.Sprintf("%s kept opening the door, and you both kept walking through it.", starter.Name))
		} else {
			parts = append(parts, fmt.Sprintf("%s started %d conversations and %s started %d — two people choosing each other, again and again.", a.Name, a.Starts, b.Name, b.Starts))
		}
	}
	if laughs > 0 {
		parts = append(parts, fmt.Sprintf("You shared %s between you, and those small moments are the ones you will remember.", quantity(laughs, "laugh")))
	}
	parts = append(parts, fmt.Sprintf("Not every message was big. But %d words from two people became a story that is yours alone — and it is still being written.", w.Words))
	return title, strings.Join(parts, " ")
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
		base := strings.ToLower(path.Base(name))
		ext := strings.ToLower(path.Ext(base))
		// WhatsApp saves stickers as .webp files, often named STICKER-...webp.
		if ext == ".webp" || strings.Contains(base, "sticker") {
			return "sticker"
		}
		switch ext {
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
	for _, category := range []string{"image", "video", "audio", "sticker", "gif", "document", "video note", "contact card", "live location", "poll"} {
		if strings.HasSuffix(s, category+" omitted") {
			switch category {
			case "video note":
				return "video"
			case "contact card", "live location", "poll":
				return "other"
			default:
				return category
			}
		}
	}
	return ""
}

// placeholderMessage reports deleted messages and media notices that do not
// match the standard omitted forms.
func placeholderMessage(low string) bool {
	if low == "this message was deleted" || low == "you deleted this message" || low == "null" {
		return true
	}
	if strings.Contains(low, "this message was deleted") || strings.Contains(low, "you deleted this message") {
		return true
	}
	if len(strings.Fields(low)) <= 5 && (strings.Contains(low, "omitted") || strings.Contains(low, "missed voice call") || strings.Contains(low, "missed video call") || strings.Contains(low, "media not included")) {
		return true
	}
	return false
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

// splitEmojis parses emoji sequences. gomoji handles known characters; the
// fallback covers newer emojis that are not in its map. Skin tones, joined
// emojis, flags and keycaps stay in one piece.
func splitEmojis(s string) []string {
	if !hasEmojiCandidate(s) {
		return nil
	}
	var out []string
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		cluster := gr.Str()
		if em, err := gomoji.GetInfo(cluster); err == nil {
			out = append(out, em.Character)
			continue
		}
		if isEmojiCluster(cluster) {
			out = append(out, cluster)
		}
	}
	return out
}

func hasEmojiCandidate(s string) bool {
	for _, r := range s {
		if isEmojiRune(r) || r == 0x20E3 || r == 0xFE0F {
			return true
		}
	}
	return false
}

func isEmojiCluster(cluster string) bool {
	if strings.ContainsRune(cluster, 0x20E3) {
		return true
	}
	rs := []rune(cluster)
	if len(rs) == 0 {
		return false
	}
	if rs[0] >= 0x1F1E6 && rs[0] <= 0x1F1FF {
		return true
	}
	// Text symbols count as emoji only with the emoji variation selector.
	if strings.ContainsRune(cluster, 0xFE0F) && (rs[0] == 0x00A9 || rs[0] == 0x00AE || rs[0] == 0x2122 || rs[0] == 0x2139) {
		return true
	}
	for _, r := range rs {
		if isEmojiRune(r) {
			return true
		}
	}
	return false
}

// isEmojiRune matches the Unicode blocks that hold emoji and pictographs.
func isEmojiRune(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF, // mahjong, cards, enclosed, transport, emoji blocks
		r >= 0x2600 && r <= 0x27BF, // misc symbols and dingbats
		r >= 0x2194 && r <= 0x2199,
		r == 0x21A9 || r == 0x21AA,
		r >= 0x231A && r <= 0x231B,
		r >= 0x23E9 && r <= 0x23F3,
		r >= 0x23F8 && r <= 0x23FA,
		r == 0x24C2,
		r >= 0x25AA && r <= 0x25FE,
		r == 0x25B6 || r == 0x25C0,
		r >= 0x2934 && r <= 0x2935,
		r >= 0x2B05 && r <= 0x2B07,
		r == 0x2B1B || r == 0x2B1C || r == 0x2B50 || r == 0x2B55,
		r == 0x3030 || r == 0x303D || r == 0x3297 || r == 0x3299,
		r == 0x203C || r == 0x2049:
		return true
	}
	return false
}

// stopListForRake builds the stop-word list that RAKE needs from the tokens in
// the chat. It uses the orsinium-labs/stopwords English list plus a few chat
// slang words. Each word is quoted so the RAKE stop-word regex stays valid.
func stopListForRake(cleaned [][]string, en *stopwords.Stopwords) []string {
	seen := map[string]int{}
	for _, toks := range cleaned {
		for _, t := range toks {
			if en.Contains(t) || stop[t] {
				seen[t]++
			}
		}
	}
	type wordCount struct {
		word string
		n    int
	}
	list := make([]wordCount, 0, len(seen))
	for word, n := range seen {
		list = append(list, wordCount{word, n})
	}
	slices.SortFunc(list, func(x, y wordCount) int {
		if x.n != y.n {
			return y.n - x.n
		}
		return strings.Compare(x.word, y.word)
	})
	// Keep the regex small so RAKE stays fast on large chats.
	const maxStops = 200
	if len(list) > maxStops {
		list = list[:maxStops]
	}
	out := make([]string, 0, len(list))
	for _, x := range list {
		out = append(out, regexp.QuoteMeta(x.word))
	}
	slices.Sort(out)
	return out
}

// rakeSampleLimit caps the text sent to RAKE. Real counts still cover the
// whole chat, so a sample keeps load time short without changing top words.
const rakeSampleLimit = 60_000

func rakeSinceKeys(cleaned [][]string, stops []string) rake.PairList {
	var b strings.Builder
	for _, toks := range cleaned {
		if b.Len() >= rakeSampleLimit {
			break
		}
		b.WriteString(strings.Join(toks, " "))
		b.WriteByte('\n')
	}
	if b.Len() == 0 {
		return nil
	}
	if len(stops) == 0 {
		return rake.RunRake(b.String())
	}
	return rake.RunRakeI18N(b.String(), stops)
}

// rakeTopWords picks the most used single-word keywords. RAKE extracts the
// keywords, then real counts decide the final order. Media placeholder words
// are skipped, so the next real word takes their place.
func rakeTopWords(pairs rake.PairList, words map[string]int, wordMine map[string]map[string]int) []Count {
	var found []Count
	seen := map[string]bool{}
	for _, pair := range pairs {
		k := strings.TrimSpace(pair.Key)
		if k == "" || strings.ContainsAny(k, " \t") || seen[k] || junkWords[k] || len([]rune(k)) <= 1 {
			continue
		}
		n := words[k]
		if n == 0 {
			continue
		}
		seen[k] = true
		found = append(found, Count{Key: k, N: n, By: owners(wordMine[k])})
	}
	slices.SortFunc(found, func(x, y Count) int {
		if x.N != y.N {
			return y.N - x.N
		}
		return strings.Compare(x.Key, y.Key)
	})
	for _, c := range top(words, len(words)) {
		if len(found) >= 5 {
			break
		}
		if seen[c.Key] || junkWords[c.Key] {
			continue
		}
		seen[c.Key] = true
		found = append(found, Count{Key: c.Key, N: c.N, By: owners(wordMine[c.Key])})
	}
	if len(found) > 5 {
		found = found[:5]
	}
	return found
}

func rakePhrases(pairs rake.PairList, cleaned [][]string) []Count {
	var out []Count
	seen := map[string]bool{}
	for _, pair := range pairs {
		parts := strings.Fields(pair.Key)
		if len(parts) < 2 || len(parts) > 4 {
			continue
		}
		k := strings.Join(parts, " ")
		if seen[k] {
			continue
		}
		bad := false
		for _, t := range parts {
			if junkWords[t] {
				bad = true
			}
		}
		if bad {
			continue
		}
		seen[k] = true
		if n := countPhrase(cleaned, parts); n >= 2 {
			out = append(out, Count{Key: k, N: n})
		}
	}
	slices.SortFunc(out, func(x, y Count) int {
		if x.N != y.N {
			return y.N - x.N
		}
		return strings.Compare(x.Key, y.Key)
	})
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

func countPhrase(cleaned [][]string, parts []string) int {
	n := 0
	for _, toks := range cleaned {
		for j := 0; j+len(parts) <= len(toks); j++ {
			match := true
			for k, part := range parts {
				if toks[j+k] != part {
					match = false
					break
				}
			}
			if match {
				n++
			}
		}
	}
	return n
}

func emojiWar(a, b *Person) *EmojiWar {
	if a.EmojisN == 0 && b.EmojisN == 0 {
		return nil
	}
	war := &EmojiWar{
		AName: a.Name, BName: b.Name,
		AEmoji: a.SignatureEmoji.Key, ACount: a.SignatureEmoji.N,
		BEmoji: b.SignatureEmoji.Key, BCount: b.SignatureEmoji.N,
		ATop: topEmojiCounts(a.EmojiRank), BTop: topEmojiCounts(b.EmojiRank),
	}
	switch {
	case war.ACount > war.BCount:
		war.Winner = a.Name + " wins the emoji war"
	case war.BCount > war.ACount:
		war.Winner = b.Name + " wins the emoji war"
	case a.EmojisN > b.EmojisN:
		war.Winner = a.Name + " wins the emoji war on total emojis"
	case b.EmojisN > a.EmojisN:
		war.Winner = b.Name + " wins the emoji war on total emojis"
	default:
		war.Winner = "It is a tie"
	}
	ae, be := war.AEmoji, war.BEmoji
	if ae == "" {
		ae = "none"
	}
	if be == "" {
		be = "none"
	}
	war.Detail = fmt.Sprintf("Top emoji: %s %d vs %s %d · Total emojis: %d vs %d", ae, war.ACount, be, war.BCount, a.EmojisN, b.EmojisN)
	return war
}

func topEmojiCounts(c []Count) []Count {
	if len(c) > 3 {
		return c[:3]
	}
	return c
}

// shortVersion writes a short summary from the chat facts. It never quotes
// random messages from the file.
func shortVersion(w *Wrapped) []string {
	a, b := w.People[0], w.People[1]
	out := []string{fmt.Sprintf("From %s to %s, %s and %s sent %d messages — ordinary days turned into a story.", w.From, w.To, a.Name, b.Name, w.Messages)}

	balance := "You send about the same number of messages. This chat is carried by two hands."
	if a.Share-b.Share >= 5 {
		balance = fmt.Sprintf("%s sends the most messages (%d%%), but every message still needs someone to receive it.", a.Name, a.Share)
	} else if b.Share-a.Share >= 5 {
		balance = fmt.Sprintf("%s sends the most messages (%d%%), but every message still needs someone to receive it.", b.Name, b.Share)
	}
	out = append(out, balance)

	fav := []string{}
	if len(w.TopWords) > 0 {
		fav = append(fav, fmt.Sprintf("your favourite word is “%s”", w.TopWords[0].Key))
	}
	if len(w.TopEmojis) > 0 {
		fav = append(fav, fmt.Sprintf("your favourite emoji is %s", w.TopEmojis[0].Key))
	}
	if w.BusyWeekday != "" {
		fav = append(fav, fmt.Sprintf("you talk most on %s around %s", w.BusyWeekday, w.Hour))
	}
	if len(fav) > 0 {
		line := fav[0]
		if len(fav) > 1 {
			line = strings.Join(fav[:len(fav)-1], ", ") + " and " + fav[len(fav)-1]
		}
		s := []rune(line)
		s[0] = unicode.ToUpper(s[0])
		out = append(out, "The little things that make it yours: "+string(s)+".")
	}
	return out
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
