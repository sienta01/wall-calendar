package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

func fakeGoogle(t *testing.T, mux *http.ServeMux) *Account {
	t.Helper()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	conf := &oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{TokenURL: server.URL + "/token"}}
	client := conf.Client(context.Background(), &oauth2.Token{RefreshToken: "refresh"})
	return &Account{Name: "test", http: client, api: server.URL}
}

func TestAccountAgenda(t *testing.T) {
	reply := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("refresh_token") != "refresh" {
			t.Errorf("unexpected refresh token %q", r.FormValue("refresh_token"))
		}
		reply(w, `{"access_token":"access","token_type":"Bearer","expires_in":3600}`)
	})
	mux.HandleFunc("GET /users/me/calendarList", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer access" {
			t.Errorf("Authorization is %q", got)
		}
		reply(w, `{"items":[
			{"id":"me@example.com","summary":"me@example.com","primary":true,"backgroundColor":"#9fe1e7","selected":true,"accessRole":"owner"},
			{"id":"hidden@example.com","summary":"Hidden","backgroundColor":"#ffffff"},
			{"id":"chosen@example.com","summary":"Chosen"},
			{"id":"en.indonesian#holiday@group.v.calendar.google.com","summary":"Holidays in Indonesia","summaryOverride":"🎉 Libur","backgroundColor":"#16a765","selected":true,"accessRole":"reader"},
			{"id":"deleted@example.com","summary":"Deleted","selected":true}]}`)
	})
	mux.HandleFunc("GET /calendars/{id}/events", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("singleEvents") != "true" || q.Get("timeMin") == "" || q.Get("timeMax") == "" {
			t.Errorf("unexpected query %v", q)
		}
		switch id := r.PathValue("id"); {
		case id == "me@example.com" && q.Get("pageToken") == "":
			reply(w, `{"nextPageToken":"2","items":[
				{"id":"a1","iCalUID":"a","summary":"Dentist 🦷","organizer":{"self":true},"start":{"dateTime":"2026-12-29T09:00:00+07:00"},"end":{"dateTime":"2026-12-29T10:00:00+07:00"}},
				{"iCalUID":"b","summary":"Declined","start":{"dateTime":"2026-12-29T09:00:00Z"},"end":{"dateTime":"2026-12-29T10:00:00Z"},"attendees":[{"self":true,"responseStatus":"declined"}]},
				{"iCalUID":"c","summary":"Home","eventType":"workingLocation","start":{"date":"2026-12-29"},"end":{"date":"2026-12-30"}}]}`)
		case id == "me@example.com" && q.Get("pageToken") == "2":
			reply(w, `{"items":[{"id":"d1","iCalUID":"d","recurringEventId":"d0","organizer":{"self":false},"start":{"dateTime":"2026-12-30T09:00:00Z"},"end":{"dateTime":"2026-12-30T10:00:00Z"}}]}`)
		case id == "en.indonesian#holiday@group.v.calendar.google.com":
			reply(w, `{"items":[{"iCalUID":"e","summary":"New Year","start":{"date":"2027-01-01"},"end":{"date":"2027-01-02"}}]}`)
		case id == "chosen@example.com":
			reply(w, `{"items":[]}`)
		case id == "deleted@example.com":
			http.Error(w, "gone", http.StatusNotFound)
		default:
			t.Errorf("unexpected calendar %q", id)
		}
	})

	from := at(t, "2026-11-30 00:00")
	agenda, err := fakeGoogle(t, mux).Agenda(context.Background(), Choices{"chosen@example.com": true}, Window{from, from.AddDate(0, 0, 42)})
	if err != nil {
		t.Fatal(err)
	}
	// The email address and the deleted calendar must not appear. The hidden one
	// is listed, but its events are not loaded.
	if c := agenda.Calendars; len(c) != 4 || c[0].Name != "test" || !c[1].Unticked || !c[2].Unticked || c[3].Name != "🎉 Libur" || c[3].Color.G != 0xa7 || c[3].Unticked {
		t.Errorf("unexpected calendars %+v", c)
	}
	events := agenda.Events
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(events), events)
	}
	if !agenda.Calendars[0].Writable || agenda.Calendars[3].Writable {
		t.Errorf("wrong permissions: %+v", agenda.Calendars)
	}
	if !events[0].Editable || events[1].Editable || events[2].Editable || !events[1].Repeats {
		t.Errorf("wrong permissions: %+v", events)
	}
	if e := events[0]; e.Title != "Dentist 🦷" || e.ID != "a1" || e.Calendar != "me@example.com" || e.AllDay || e.Color.R != 0x9f || e.Color.B != 0xe7 {
		t.Errorf("wrong first event: %+v", e)
	}
	if e := events[2]; !e.AllDay || !e.Start.Equal(at(t, "2027-01-01 00:00")) || !e.End.Equal(at(t, "2027-01-02 00:00")) {
		t.Errorf("wrong all-day event: %+v", e)
	}
}

func TestExpiredSignIn(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
	})
	now := at(t, "2026-12-29 00:00")
	if _, err := fakeGoogle(t, mux).Agenda(context.Background(), nil, Window{now, now}); !errors.Is(err, errSignIn) {
		t.Fatalf("got %v, want errSignIn", err)
	}
}

func TestSignIn(t *testing.T) {
	var challenge string
	granted := "openid read write"
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if r.FormValue("code") != "secret-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
			t.Errorf("unexpected token request %v", r.Form)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"access","refresh_token":"keep-me","token_type":"Bearer","expires_in":3600,"scope":"`+granted+`"}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	conf := &oauth2.Config{
		ClientID: "id", RedirectURL: redirectURL, Scopes: []string{"read", "write"},
		Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.example/auth", TokenURL: server.URL + "/token"},
	}

	// browse plays the user: it reads the printed address and pastes the reply.
	browse := func(name string, answer func(state string) string) (dir string, err error) {
		dir = t.TempDir()
		prompt, out := io.Pipe()
		in, paste := io.Pipe()
		done := make(chan error, 1)
		go func() {
			err := signIn(context.Background(), conf, dir, name, in, out)
			out.Close()
			in.Close()
			done <- err
		}()
		text := make([]byte, 4096)
		n, _ := prompt.Read(text)
		if address := regexp.MustCompile(`https://accounts\S+`).Find(text[:n]); address != nil {
			u, err := url.Parse(string(address))
			if err != nil {
				t.Fatal(err)
			}
			challenge = u.Query().Get("code_challenge")
			go io.Copy(io.Discard, prompt)
			fmt.Fprintln(paste, answer(u.Query().Get("state")))
		}
		return dir, <-done
	}

	dir, err := browse("home", func(state string) string {
		return redirectURL + "/?code=secret-code&state=" + state
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "accounts", "home.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the token file is readable by others: %v", info.Mode())
	}
	client := `{"installed":{"client_id":"id","client_secret":"s"}}`
	if err := os.WriteFile(filepath.Join(dir, "client.json"), []byte(client), 0o600); err != nil {
		t.Fatal(err)
	}
	accounts, err := loadAccounts(context.Background(), dir)
	if err != nil || len(accounts) != 1 || accounts[0].Name != "home" {
		t.Errorf("loadAccounts returned %v, %v", accounts, err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "keep-me") || strings.Contains(string(data), `"access"`) {
		t.Errorf("unexpected token file: %s", data)
	}

	if _, err := browse("home", func(string) string { return redirectURL + "/?code=secret-code&state=forged" }); err == nil {
		t.Error("a reply with the wrong state was accepted")
	}
	if _, err := browse("home", func(state string) string { return redirectURL + "/?error=access_denied&state=" + state }); err == nil {
		t.Error("a refused sign-in was accepted")
	}
	granted = "openid read"
	if _, err := browse("home", func(state string) string { return redirectURL + "/?code=secret-code&state=" + state }); err == nil {
		t.Error("a sign-in without the permission to change events was accepted")
	}
	if _, err := browse("../evil", nil); err == nil {
		t.Error("an account name with a path was accepted")
	}
}
