package main

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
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
	if w.Messages != 3 || w.Media != 1 || w.Words != 5 || w.Streak != 2 || w.People[1].Reply != "3 minutes" || w.TopEmojis[0].Key != "👍🏽" {
		t.Fatalf("%+v %+v", w, w.People[1])
	}
}

func TestIPhone(t *testing.T) {
	m, err := Parse("[3/25/26, 2:05:09\u202fPM] Ada: hi")
	if err != nil || m[0].At.Hour() != 14 || m[0].At.Month() != 3 {
		t.Fatal(m, err)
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
