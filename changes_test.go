package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	store, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := Agenda{
		Calendars: []Calendar{{"home", "id", "Family", accent, true, false}},
		Events:    []Event{{ID: "1", Title: "Party 🎉", Start: at(t, "2026-12-29 09:00"), End: at(t, "2026-12-29 10:00"), Color: accent, Editable: true}},
	}
	if err := store.save("agenda", want); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "agenda.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("others can read the events: %v", info.Mode())
	}

	again, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got Agenda
	if !again.load("agenda", &got) || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// The same content is not written again, neither by this run nor the next.
	os.Remove(path)
	for _, s := range []*Store{store, again} {
		if err := s.save("agenda", want); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Error("unchanged data was written again")
		}
	}

	os.WriteFile(path, []byte(`{"Calen`), 0o600)
	if again.load("agenda", &got) {
		t.Error("a damaged file was loaded")
	}
	if _, err := os.Stat(path + ".broken"); err != nil {
		t.Error("the damaged file is lost")
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(files) > 0 {
		t.Errorf("temporary files are left: %v", files)
	}
}

func TestApply(t *testing.T) {
	events := []Event{{Account: "a", ID: "1", Title: "One"}, {Account: "a", ID: "2", Title: "Two"}}
	edited := Event{Account: "a", ID: "1", Title: "Edited"}
	added := Event{Account: "a", ID: "3", Title: "Three"}
	for _, c := range []struct {
		change  Change
		account string
		want    string
	}{
		{Change{Action: createEvent, Event: added}, "a", "One Two Three"},
		{Change{Action: createEvent, Event: edited}, "a", "Two Edited"}, // Google has it already
		{Change{Action: updateEvent, Event: edited}, "a", "Two Edited"},
		{Change{Action: updateEvent, Event: added}, "a", "One Two"}, // deleted elsewhere
		{Change{Action: deleteEvent, Event: edited}, "a", "Two"},
		{Change{Action: createEvent, Event: added}, "b", "One Two"},
		{Change{Action: updateEvent, Event: edited}, "b", "Two"}, // an old copy
		{Change{Action: deleteEvent, Event: edited}, "b", "Two"},
	} {
		var got []string
		for _, e := range c.change.apply(c.account, events) {
			got = append(got, e.Title)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s in %s: got %q, want %q", c.change.Action, c.account, got, c.want)
		}
	}
	if events[0].Title != "One" || events[1].Title != "Two" {
		t.Errorf("the original was changed: %v", events)
	}
}

func TestChangeBody(t *testing.T) {
	timed := Event{ID: "x", Title: "Party", Start: at(t, "2026-12-29 09:00"), End: at(t, "2026-12-29 10:00")}
	allDay := Event{ID: "x", Title: "Trip", AllDay: true, Start: at(t, "2026-12-29 00:00"), End: at(t, "2026-12-31 00:00")}
	start, end := timed.Start.Format(time.RFC3339), timed.End.Format(time.RFC3339)
	for _, c := range []struct {
		change Change
		want   string
	}{
		{Change{Action: createEvent, Event: timed}, `{"end":{"dateTime":"` + end + `"},"id":"x","start":{"dateTime":"` + start + `"},"summary":"Party"}`},
		{Change{Action: createEvent, Event: allDay}, `{"end":{"date":"2026-12-31"},"id":"x","start":{"date":"2026-12-29"},"summary":"Trip"}`},
		{Change{Action: updateEvent, Event: timed, Title: true}, `{"summary":"Party"}`},
		{Change{Action: updateEvent, Event: timed, Time: true}, `{"end":{"date":null,"dateTime":"` + end + `"},"start":{"date":null,"dateTime":"` + start + `"}}`},
		{Change{Action: updateEvent, Event: allDay, Time: true}, `{"end":{"date":"2026-12-31","dateTime":null},"start":{"date":"2026-12-29","dateTime":null}}`},
	} {
		got, err := json.Marshal(c.change.body())
		if err != nil || string(got) != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}

func TestRefused(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{errors.New("no connection"), false},
		{errSignIn, false},
		{&statusError{503, ""}, false},
		{&statusError{429, ""}, false},
		{&statusError{401, ""}, false},
		{&statusError{403, `"reason": "rateLimitExceeded"`}, false},
		{&statusError{403, `"reason": "forbiddenForNonOrganizer"`}, true},
		{&statusError{400, ""}, true},
		{&statusError{404, ""}, true},
	} {
		if got := refused(c.err); got != c.want {
			t.Errorf("%v: got %v", c.err, got)
		}
	}
}

// TestSendChanges plays an evening without internet: changes stay visible and
// survive a restart, and later reach Google once each and in order.
func TestSendChanges(t *testing.T) {
	var requests []string
	status := map[string]int{}
	answer := func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request := r.Method + " " + r.URL.EscapedPath()
		requests = append(requests, request+" "+string(body))
		if code := status[r.Method]; code != 0 {
			http.Error(w, "test", code)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"access","token_type":"Bearer","expires_in":3600}`)
	})
	mux.HandleFunc("GET /users/me/calendarList", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"items":[]}`)
	})
	mux.HandleFunc("POST /calendars/{id}/events", answer)
	mux.HandleFunc("PATCH /calendars/{id}/events/{event}", answer)
	mux.HandleFunc("DELETE /calendars/{id}/events/{event}", answer)
	account := fakeGoogle(t, mux)

	dir := t.TempDir()
	start := func() *State {
		store, err := openStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		return newState(sampleConfig(t, "en", ""), []*Account{account}, store)
	}
	s := start()
	sync := func() error {
		return syncAccount(context.Background(), account, func(update func(*State)) { update(s) })
	}
	titles := func() string {
		var list []string
		for _, e := range s.Agenda.Events {
			list = append(list, e.Title)
		}
		slices.Sort(list)
		return strings.Join(list, " ")
	}
	event := func(id, title string) Event {
		return Event{Account: "test", Calendar: "me@example.com", ID: id, UID: id, Title: title, Start: at(t, "2026-12-29 09:00"), End: at(t, "2026-12-29 10:00")}
	}
	s.setAgenda("test", Agenda{Events: []Event{event("old", "Old"), event("gone", "Gone")}}, nil)

	status["POST"] = http.StatusServiceUnavailable
	s.queue(Change{Action: createEvent, Event: event("new", "New")})
	s.queue(Change{Action: updateEvent, Event: event("old", "Edited"), Title: true})
	s.queue(Change{Action: deleteEvent, Event: event("gone", "Gone")})
	if err := sync(); err == nil {
		t.Error("the failure was not reported")
	}
	if len(requests) != 1 {
		t.Errorf("later changes were sent before the first one: %q", requests)
	}
	if got := strings.Join(s.problems(), "\n"); !strings.Contains(got, "3 changes not sent") {
		t.Errorf("the screen does not say that changes wait: %q", got)
	}
	s = start()
	if got := titles(); got != "Edited New" || len(s.Outbox) != 3 {
		t.Errorf("after the restart: %q and %d changes", got, len(s.Outbox))
	}

	// Google made the event and the deletion earlier, but the replies got lost.
	requests, status["POST"], status["DELETE"] = nil, http.StatusConflict, http.StatusGone
	var pending []Change
	pending = s.pending("test")
	for _, c := range pending {
		if err := account.Send(context.Background(), c); err != nil {
			t.Errorf("%s: %v", c.Action, err)
		}
		s.finish(c, nil)
	}
	want := []string{"POST /calendars/me@example.com/events", "PATCH /calendars/me@example.com/events/old", "DELETE /calendars/me@example.com/events/gone"}
	if len(requests) != len(want) {
		t.Fatalf("got %q", requests)
	}
	for i := range want {
		if !strings.HasPrefix(requests[i], want[i]+" ") {
			t.Errorf("request %d is %q, want %q", i, requests[i], want[i])
		}
	}
	if s = start(); titles() != "Edited New" || len(s.Outbox) != 0 {
		t.Errorf("after sending: %q and %d changes", titles(), len(s.Outbox))
	}

	// A change that Google never accepts must not block the others.
	status["PATCH"], status["POST"] = http.StatusForbidden, 0
	s.queue(Change{Action: updateEvent, Event: event("old", "Refused"), Title: true})
	s.queue(Change{Action: createEvent, Event: event("next", "Next")})
	if err := sync(); err != nil {
		t.Error(err)
	}
	if len(s.Outbox) != 0 || !strings.Contains(s.Notice, "Refused") {
		t.Errorf("%d changes are left, the notice is %q", len(s.Outbox), s.Notice)
	}
}

func TestMissingPermission(t *testing.T) {
	err := signInError(&statusError{403, `{"error":{"code":403,"message":"Request had insufficient authentication scopes."}}`})
	if !errors.Is(err, errSignIn) || refused(err) {
		t.Errorf("got %v: the change would be lost", err)
	}
}

// TestSharedCalendar deletes an event from a calendar that two accounts show.
func TestSharedCalendar(t *testing.T) {
	s := newState(sampleConfig(t, "en", ""), []*Account{{Name: "a"}, {Name: "b"}}, nil)
	for _, name := range []string{"a", "b"} {
		s.setAgenda(name, Agenda{Events: []Event{{Account: name, Calendar: "family", ID: "1", UID: "1", Title: "Trip"}}}, nil)
	}
	s.queue(Change{Action: deleteEvent, Event: s.Agenda.Events[0]})
	if len(s.Agenda.Events) != 0 {
		t.Error("the copy of the other account is still shown")
	}
	s.finish(s.Outbox[0], nil)
	if len(s.Agenda.Events) != 0 {
		t.Error("the copy of the other account came back")
	}
	if len(s.Accounts["b"].wake) != 1 {
		t.Error("the other account is not updated")
	}
}
