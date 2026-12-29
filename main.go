package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

//go:embed static templates
var files embed.FS

var (
	pages = template.Must(template.ParseFS(files, "templates/*.html"))
	slots = make(chan struct{}, 3) // uploads processed at once
)

// maxUpload is the largest chat file we accept. The same limit applies to the
// text after gzip or zip is opened, so a small compressed file cannot move a
// huge chat past the size check.
const maxUpload = 8 << 20

var errBig = errors.New("That file is too large. Export the chat without media.")

func readCapped(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxUpload+1))
	if len(b) > maxUpload {
		return nil, errBig
	}
	return b, err
}

// unpack accepts plain text, zip, or either one gzipped.
func unpack(b []byte) (string, error) {
	if bytes.HasPrefix(b, []byte{0x1f, 0x8b}) {
		z, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return "", err
		}
		unpacked, err := readCapped(z)
		closeErr := z.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
		b = unpacked
	}
	if bytes.HasPrefix(b, []byte("PK")) {
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return "", err
		}
		var chat *zip.File
		for _, f := range z.File {
			if strings.EqualFold(path.Ext(f.Name), ".txt") && (chat == nil || f.UncompressedSize64 > chat.UncompressedSize64) {
				chat = f
			}
		}
		if chat == nil {
			return "", errors.New("There is no .txt chat inside that zip.")
		}
		r, err := chat.Open()
		if err != nil {
			return "", err
		}
		t, err := readCapped(r)
		closeErr := r.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
		return string(t), nil
	}
	if len(b) > maxUpload {
		return "", errBig
	}
	return string(b), nil
}

func analyze(w http.ResponseWriter, r *http.Request) (*Wrapped, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	// The memory limit exceeds the body limit, so uploads never touch disk.
	if err := r.ParseMultipartForm(maxUpload + 1); err != nil {
		return nil, errBig
	}
	f, _, err := r.FormFile("chat")
	if err != nil {
		return nil, errors.New("Choose a chat file first.")
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	text, err := unpack(b)
	if err != nil {
		return nil, err
	}
	msgs, info, err := ParseChat(text)
	if err != nil {
		return nil, err
	}
	return AnalyzeChat(msgs, info)
}

func routes() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(files, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		pages.ExecuteTemplate(w, "page.html", nil)
	})
	mux.HandleFunc("POST /wrapped", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			pages.ExecuteTemplate(w, "error", "The server is busy. Try again in a minute.")
			return
		}
		res, err := analyze(w, r)
		if err != nil {
			pages.ExecuteTemplate(w, "error", err.Error())
			return
		}
		pages.ExecuteTemplate(w, "result.html", res)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	s := &http.Server{
		Addr:              os.Getenv("HOST") + ":" + port,
		Handler:           routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
		IdleTimeout:       90 * time.Second,
	}
	log.Fatal(s.ListenAndServe())
}
