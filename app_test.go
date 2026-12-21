package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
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
