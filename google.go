package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"
)

const (
	googleAPI = "https://www.googleapis.com/calendar/v3"

	eventsScope = "https://www.googleapis.com/auth/calendar.events"

	// Google sends the browser here after sign-in. Nothing listens on it: the
	// user copies the address back, so sign-in also works over SSH.
	redirectURL = "http://127.0.0.1:8085"
)

var (
	errSignIn   = errors.New("Google sign-in expired or was revoked")
	accountName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// Account is one signed-in Google account.
type Account struct {
	Name string
	http *http.Client
	api  string
}

func oauthConfig(dir string) (*oauth2.Config, error) {
	path := filepath.Join(dir, "client.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("Google OAuth client: %w", err)
	}
	var file struct {
		Installed struct {
			ID     string `json:"client_id"`
			Secret string `json:"client_secret"`
		} `json:"installed"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if file.Installed.ID == "" {
		return nil, fmt.Errorf("%s is not an OAuth client of type \"Desktop app\"", path)
	}
	return &oauth2.Config{
		ClientID:     file.Installed.ID,
		ClientSecret: file.Installed.Secret,
		Endpoint:     endpoints.Google,
		RedirectURL:  redirectURL,
		Scopes:       []string{eventsScope, "https://www.googleapis.com/auth/calendar.readonly"},
	}, nil
}

func tokenDir(dir string) string { return filepath.Join(dir, "accounts") }

// signIn asks for access to one Google account and stores it under name.
func signIn(ctx context.Context, conf *oauth2.Config, dir, name string, in io.Reader, out io.Writer) error {
	if !accountName.MatchString(name) {
		return fmt.Errorf("account name %q: use only letters, digits, - and _", name)
	}
	state, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	fmt.Fprintf(out, `1. Open this address in a browser on any computer and allow access:

%s

2. The browser then fails to open a page at %s. That is expected.
   Copy the full address from the address bar, paste it here and press Enter:

`, conf.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("prompt", "consent select_account")), redirectURL)

	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		return fmt.Errorf("reading the address: %w", err)
	}
	reply, err := url.Parse(strings.TrimSpace(line))
	if err != nil {
		return errors.New("that is not a web address")
	}
	q := reply.Query()
	if q.Get("state") != state {
		return errors.New("that address does not belong to this sign-in, please start again")
	}
	if reason := q.Get("error"); reason != "" {
		return fmt.Errorf("Google refused access: %s", reason)
	}
	token, err := conf.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		return err
	}
	// Google lets people untick single permissions.
	if granted, _ := token.Extra("scope").(string); granted != "" {
		for _, scope := range conf.Scopes {
			if !slices.Contains(strings.Fields(granted), scope) {
				return errors.New("a permission is missing, please start again and tick all boxes")
			}
		}
	}
	if token.RefreshToken == "" {
		return errors.New("Google sent no refresh token, please start again")
	}
	// Only the refresh token is worth keeping: access tokens live for an hour
	// and stay in memory, which avoids regular writes to the SD card.
	data, err := json.Marshal(oauth2.Token{RefreshToken: token.RefreshToken})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(tokenDir(dir), 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tokenDir(dir), name+".json"), data, 0o600)
}

// loadAccounts returns every account that signIn has stored.
func loadAccounts(ctx context.Context, dir string) ([]*Account, error) {
	paths, err := filepath.Glob(filepath.Join(tokenDir(dir), "*.json"))
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	conf, err := oauthConfig(dir)
	if err != nil {
		return nil, err
	}
	var accounts []*Account
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var token oauth2.Token
		if err := json.Unmarshal(data, &token); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		// The context's client performs the token refreshes.
		client := conf.Client(context.WithValue(ctx, oauth2.HTTPClient, httpClient), &token)
		client.Timeout = httpClient.Timeout
		name := strings.TrimSuffix(filepath.Base(path), ".json")
		accounts = append(accounts, &Account{Name: name, http: client, api: googleAPI})
	}
	return accounts, nil
}

type googleCalendar struct {
	ID       string `json:"id"`
	Name     string `json:"summary"`
	Renamed  string `json:"summaryOverride"` // the user's own name for it
	Color    string `json:"backgroundColor"`
	Primary  bool   `json:"primary"`
	Selected bool   `json:"selected"`
	Access   string `json:"accessRole"`
}

// calendar returns the legend entry. Google names the main calendar of an
// account after its email address, so the account's own name replaces that.
func (g googleCalendar) calendar(account string) Calendar {
	name := printable(g.Renamed)
	if name == "" && !g.Primary {
		name = printable(g.Name)
	}
	if name == "" {
		name = account
	}
	return Calendar{
		Account: account, ID: g.ID, Name: name, Color: parseColor(g.Color),
		Writable: g.Access == "owner" || g.Access == "writer", Unticked: !g.Selected,
	}
}

// Agenda loads the list of this account's calendars, and for those that are
// shown all events in the window.
func (a *Account) Agenda(ctx context.Context, choices Choices, w Window) (Agenda, error) {
	var calendars []Calendar
	err := listAll(ctx, a.http, a.api+"/users/me/calendarList", url.Values{
		"fields": {"items(id,summary,summaryOverride,backgroundColor,primary,selected,accessRole),nextPageToken"},
	}, func(g googleCalendar) {
		calendars = append(calendars, g.calendar(a.Name))
	})
	if err != nil {
		return Agenda{}, signInError(err)
	}

	var agenda Agenda
	for _, c := range calendars {
		if !choices.shows(c) {
			agenda.Calendars = append(agenda.Calendars, c)
			continue
		}
		var bad error
		err := listAll(ctx, a.http, a.api+"/calendars/"+url.PathEscape(c.ID)+"/events", url.Values{
			"singleEvents": {"true"}, // Google expands recurring events for us
			"timeMin":      {w.From.Format(time.RFC3339)},
			"timeMax":      {w.To.Format(time.RFC3339)},
			"maxAttendees": {"1"}, // only this account's own reply
			"fields":       {"items(id,iCalUID,recurringEventId,summary,eventType,start,end,organizer(self),guestsCanModify,attendees(self,responseStatus)),nextPageToken"},
		}, func(g googleEvent) {
			if g.hidden() {
				return
			}
			e, err := g.event(c)
			if err != nil {
				bad = err
				return
			}
			agenda.Events = append(agenda.Events, e)
		})
		var status *statusError
		if errors.As(err, &status) && status.Code == http.StatusNotFound {
			// Google keeps listing shared calendars after their owner deletes them.
			log.Printf("%s: skipping a calendar that no longer exists", a.Name)
			continue
		}
		if err = errors.Join(err, bad); err != nil {
			return Agenda{}, signInError(err)
		}
		agenda.Calendars = append(agenda.Calendars, c)
	}
	return agenda, nil
}

type googleTime struct {
	Date     string    `json:"date"`
	DateTime time.Time `json:"dateTime"`
}

func (t googleTime) local() (time.Time, error) {
	if t.Date != "" {
		return time.ParseInLocation(time.DateOnly, t.Date, time.Local)
	}
	if t.DateTime.IsZero() {
		return time.Time{}, errors.New("event without a time")
	}
	return t.DateTime.In(time.Local), nil
}

// Send makes a change in Google Calendar.
func (a *Account) Send(ctx context.Context, c Change) error {
	events := a.api + "/calendars/" + url.PathEscape(c.Event.Calendar) + "/events"
	event := events + "/" + url.PathEscape(c.Event.ID)
	var err error
	var done []int // statuses that say an earlier try has already worked
	switch c.Action {
	case createEvent:
		err, done = callJSON(ctx, a.http, http.MethodPost, events, c.body(), nil), []int{http.StatusConflict}
	case updateEvent:
		err = callJSON(ctx, a.http, http.MethodPatch, event, c.body(), nil)
	case deleteEvent:
		err, done = callJSON(ctx, a.http, http.MethodDelete, event, nil, nil), []int{http.StatusNotFound, http.StatusGone}
	}
	var status *statusError
	if errors.As(err, &status) && slices.Contains(done, status.Code) {
		return nil
	}
	return signInError(err)
}

type googleEvent struct {
	ID        string     `json:"id"`
	Series    string     `json:"recurringEventId"`
	UID       string     `json:"iCalUID"`
	Summary   string     `json:"summary"`
	Type      string     `json:"eventType"`
	Start     googleTime `json:"start"`
	End       googleTime `json:"end"`
	Organizer *struct {
		Self bool `json:"self"`
	} `json:"organizer"`
	GuestsCan bool `json:"guestsCanModify"`
	Attendees []struct {
		Self  bool   `json:"self"`
		Reply string `json:"responseStatus"`
	} `json:"attendees"`
}

// hidden reports entries that do not belong on a wall: declined invitations
// and the "working from home" markers.
func (g googleEvent) hidden() bool {
	for _, a := range g.Attendees {
		if a.Self && a.Reply == "declined" {
			return true
		}
	}
	return g.Type == "workingLocation"
}

// editable reports whether Google will accept changes to the event.
func (g googleEvent) editable(c Calendar) bool {
	own := g.Organizer == nil || g.Organizer.Self || g.GuestsCan
	return c.Writable && own && (g.Type == "" || g.Type == "default")
}

func (g googleEvent) event(c Calendar) (Event, error) {
	start, err := g.Start.local()
	if err != nil {
		return Event{}, err
	}
	end, err := g.End.local()
	if err != nil {
		return Event{}, err
	}
	return Event{
		Account: c.Account, Calendar: c.ID, ID: g.ID, UID: g.UID, Title: g.Summary,
		Start: start, End: end, AllDay: g.Start.Date != "", Color: c.Color,
		Editable: g.editable(c), Repeats: g.Series != "",
	}, nil
}

func parseColor(hex string) color.RGBA {
	c := color.RGBA{A: 255}
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &c.R, &c.G, &c.B); err != nil {
		return muted
	}
	return c
}

// signInError replaces errors that only a new sign-in can fix by errSignIn.
func signInError(err error) error {
	var token *oauth2.RetrieveError
	if errors.As(err, &token) && token.ErrorCode == "invalid_grant" {
		return errSignIn
	}
	// The account was signed in with fewer permissions than are needed now.
	var status *statusError
	if errors.As(err, &status) && status.Code == http.StatusForbidden && strings.Contains(status.Body, "insufficient authentication scopes") {
		return errSignIn
	}
	return err
}

// listAll calls each for every item of a paged Google list.
func listAll[T any](ctx context.Context, client *http.Client, address string, q url.Values, each func(T)) error {
	for {
		var page struct {
			Items []T    `json:"items"`
			Next  string `json:"nextPageToken"`
		}
		if err := getJSON(ctx, client, address+"?"+q.Encode(), &page); err != nil {
			return err
		}
		for _, item := range page.Items {
			each(item)
		}
		if page.Next == "" {
			return nil
		}
		q.Set("pageToken", page.Next)
	}
}
