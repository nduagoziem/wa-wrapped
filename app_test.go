package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"mime/multipart"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const android = "01/03/2026, 23:00 - Messages are end-to-end encrypted.\n25/03/2026, 23:05 - Ada: hello 👍🏽\nsecond line\n25/03/2026, 23:08 - Ben: hi lol\n26/03/2026, 23:00 - Ada: <Media omitted>\n"

func TestStats(t *testing.T) {
	m, err := Parse(android)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Analyze(m)
	if err != nil {
		t.Fatal(err)
	}
	if w.Messages != 3 || w.Media != 1 || w.Words != 5 || w.People[1].Reply != "3 minutes" || w.TopEmojis[0].Key != "👍🏽" {
		t.Fatalf("%+v %+v", w, w.People[1])
	}
}

func TestIPhone(t *testing.T) {
	m, err := Parse("[3/25/26, 2:05:09\u202fPM] Ada: hi")
	if err != nil || m[0].At.Hour() != 14 || m[0].At.Month() != 3 {
		t.Fatal(m, err)
	}
}

func TestExplicitDateOrderAndInvalidDates(t *testing.T) {
	raw := "03/04/2026, 10:00 - Ada: hi\n03/04/2026, 10:01 - Ben: hello"
	m, err := ParseWithDateOrder(raw, "mdy")
	if err != nil || m[0].At.Month() != 3 || m[0].At.Day() != 4 {
		t.Fatalf("month-first parse: %#v, %v", m, err)
	}
	if _, err := Parse("31/02/2026, 10:00 - Ada: impossible"); err == nil {
		t.Fatal("invalid calendar date was accepted")
	}
}

func TestUnpackZipAndGzip(t *testing.T) {
	var zipped bytes.Buffer
	zw := zip.NewWriter(&zipped)
	small, _ := zw.Create("readme.TXT")
	small.Write([]byte("ignore"))
	chat, _ := zw.Create("_chat.txt")
	chat.Write([]byte(android))
	zw.Close()
	got, err := unpack(zipped.Bytes())
	if err != nil || got != android {
		t.Fatalf("zip: %q, %v", got, err)
	}

	var gzipped bytes.Buffer
	gw := gzip.NewWriter(&gzipped)
	gw.Write([]byte(android))
	gw.Close()
	got, err = unpack(gzipped.Bytes())
	if err != nil || got != android {
		t.Fatalf("gzip: %q, %v", got, err)
	}
}

func TestEmojiSequencesAndWordOwners(t *testing.T) {
	got := splitEmojis("❤️ #️⃣ 1️⃣ 🇳🇬 👩🏽‍💻 ©️")
	want := []string{"❤️", "#️⃣", "1️⃣", "🇳🇬", "👩🏽‍💻", "©️"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("emojis = %#v, want %#v", got, want)
	}
	raw := "01/03/2026, 10:00 - Ada: pizza pizza pizza\n01/03/2026, 10:01 - Ben: pizza pizza tacos tacos tacos"
	m, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Analyze(m)
	if err != nil {
		t.Fatal(err)
	}
	if w.TopWords[0].Key != "pizza" || w.TopWords[0].By != "Ada (3)" {
		t.Fatalf("top words = %#v", w.TopWords)
	}
}

func TestOneOnOneWithExtraLabels(t *testing.T) {
	// A renamed contact starts with a new label after the old label stops.
	renamed := strings.Join([]string{
		"01/03/2026, 10:00 - Me: hi",
		"01/03/2026, 10:01 - +234 800 111: old name",
		"01/03/2026, 10:02 - Me: still me",
		"02/03/2026, 09:00 - Ada: new name",
		"02/03/2026, 09:01 - Me: welcome",
	}, "\n")
	msgs, err := Parse(renamed)
	if err != nil {
		t.Fatal(err)
	}
	w, err := Analyze(msgs)
	if err != nil {
		t.Fatalf("renamed contact: %v", err)
	}
	if w.People[0].Name != "Me" || w.People[1].Name != "Ada" || w.Messages != 5 {
		t.Fatalf("renamed chat = %+v %+v", w.People[0], w.People[1])
	}

	// A pasted line in a message can look like a header with a new sender.
	pasted := strings.Join([]string{
		"01/03/2026, 10:00 - Ada: look at this",
		"25/03/2026, 23:05 - Bank: debit alert",
		"01/03/2026, 10:02 - Ben: ok",
		"01/03/2026, 10:03 - Ada: cool",
	}, "\n")
	msgs, err = Parse(pasted)
	if err != nil {
		t.Fatal(err)
	}
	w, err = Analyze(msgs)
	if err != nil || w.Messages != 3 {
		t.Fatalf("pasted header: %v, messages = %d", err, w.Messages)
	}

	// iPhone marks notes from WhatsApp with a direction mark after the sender.
	iPhone := "[01/03/2026, 10:00:00 AM] Ada: hi\n" +
		"[01/03/2026, 10:01:00 AM] Bob: \u200eMissed voice call\n" +
		"[01/03/2026, 10:02:00 AM] Ben: hello\n" +
		"[01/03/2026, 10:03:00 AM] Ada: \u200eimage omitted\n"
	msgs, err = Parse(iPhone)
	if err != nil {
		t.Fatal(err)
	}
	w, err = Analyze(msgs)
	if err != nil || w.Messages != 3 || w.Media != 1 {
		t.Fatalf("iPhone notes: %v, messages = %d, media = %d", err, w.Messages, w.Media)
	}

	// A real group chat must still be rejected.
	group := "01/03/2026, 10:00 - Ada: hi\n01/03/2026, 10:01 - Ben: hi\n01/03/2026, 10:02 - Cara: hi\n" +
		"01/03/2026, 10:03 - Ada: yo\n01/03/2026, 10:04 - Ben: yo\n01/03/2026, 10:05 - Cara: yo\n"
	msgs, err = Parse(group)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Analyze(msgs); err == nil {
		t.Fatal("group chat was accepted")
	}
}

func TestSizeLimitAppliesAfterUnpack(t *testing.T) {
	// A small gzip file must not hide a chat that is over the size limit.
	var z bytes.Buffer
	gw := gzip.NewWriter(&z)
	gw.Write(bytes.Repeat([]byte("a"), maxUpload+1))
	gw.Close()
	if _, err := unpack(z.Bytes()); !errors.Is(err, errBig) {
		t.Fatalf("gzip over limit: %v", err)
	}
	if _, err := unpack(bytes.Repeat([]byte("a"), maxUpload+1)); !errors.Is(err, errBig) {
		t.Fatalf("plain text over limit: %v", err)
	}
}

func TestUpload(t *testing.T) {
	var body bytes.Buffer
	f := multipart.NewWriter(&body)
	p, _ := f.CreateFormFile("chat", "chat.txt")
	p.Write([]byte(android))
	f.Close()
	req := httptest.NewRequest("POST", "/wrapped", &body)
	req.Header.Set("Content-Type", f.FormDataContentType())
	res := httptest.NewRecorder()
	routes().ServeHTTP(res, req)
	if !strings.Contains(res.Body.String(), "How you two chat") || !strings.Contains(res.Body.String(), "Save share image") {
		t.Fatal(res.Body.String())
	}
}
