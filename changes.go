package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

type Action string

const (
	createEvent Action = "create"
	updateEvent Action = "update"
	deleteEvent Action = "delete"
)

// Change is something the user did to an event that Google does not know yet.
// Changes wait in the outbox, which is on disk, until Google has accepted them.
// Sending one twice does no harm, so a lost reply is never a problem.
type Change struct {
	Number int
	Action Action
	Event  Event // as it looks after the change
	// What an update touches. Everything else in Google stays as it is.
	Title, Time bool
}

// newEventID returns an ID for a new event. Because it is chosen here, Google
// recognizes a repeated creation.
func newEventID() string {
	id := make([]byte, 16)
	rand.Read(id)
	return hex.EncodeToString(id)
}

// apply returns the events of an account with the change made. Every other copy
// of the event is removed: accounts that share a calendar would otherwise still
// show it as it was.
func (c Change) apply(account string, events []Event) []Event {
	found := false
	events = slices.DeleteFunc(slices.Clone(events), func(e Event) bool {
		same := e.ID == c.Event.ID
		found = found || same
		return same
	})
	if account == c.Event.Account && (c.Action == createEvent || c.Action == updateEvent && found) {
		events = append(events, c.Event)
	}
	return events
}

// body is what Google gets for a new or updated event.
func (c Change) body() map[string]any {
	body := map[string]any{}
	if c.Action == createEvent {
		body["id"] = c.Event.ID
	}
	if c.Action == createEvent || c.Title {
		body["summary"] = c.Event.Title
	}
	if c.Action == createEvent || c.Time {
		moment := func(t time.Time) map[string]any {
			set, unset, value := "dateTime", "date", t.Format(time.RFC3339)
			if c.Event.AllDay {
				set, unset, value = "date", "dateTime", t.Format(time.DateOnly)
			}
			m := map[string]any{set: value}
			if c.Action == updateEvent {
				m[unset] = nil // it may have been the other kind before
			}
			return m
		}
		body["start"], body["end"] = moment(c.Event.Start), moment(c.Event.End)
	}
	return body
}

// refused reports whether Google will never accept the change, as opposed to
// errors that go away, such as a missing connection.
func refused(err error) bool {
	var status *statusError
	if !errors.As(err, &status) {
		return false
	}
	switch status.Code {
	case http.StatusUnauthorized, http.StatusRequestTimeout, http.StatusTooManyRequests:
		return false
	case http.StatusForbidden:
		return !strings.Contains(strings.ToLower(status.Body), "limitexceeded")
	}
	return status.Code >= 400 && status.Code < 500
}
