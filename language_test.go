package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestLanguagesComplete fails when a language lacks a text, uses a character
// the font cannot draw, or has other placeholders than English.
func TestLanguagesComplete(t *testing.T) {
	english := reflect.ValueOf(*languages["en"])
	for code, lang := range languages {
		value := reflect.ValueOf(*lang)
		for i := range value.NumField() {
			name := value.Type().Field(i).Name
			check := func(text, original string) {
				if text == "" || printable(text) != text {
					t.Errorf("%s: %s has the unusable text %q", code, name, text)
				}
				for _, verb := range []string{"%s", "%d"} {
					if strings.Count(text, verb) != strings.Count(original, verb) {
						t.Errorf("%s: %s is %q, but English has %q", code, name, text, original)
					}
				}
			}
			if field := value.Field(i); field.Kind() == reflect.Array {
				for j := range field.Len() {
					check(field.Index(j).String(), english.Field(i).Index(j).String())
				}
			} else {
				check(field.String(), english.Field(i).String())
			}
		}
	}
}

// TestTextsFit checks the places where a longer translation would run into
// something else.
func TestTextsFit(t *testing.T) {
	c := newCanvas()
	for code, lang := range languages {
		fits := func(st style, text string, max int) {
			if w := c.width(st, text); w > max {
				t.Errorf("%s: %q is %d pixels wide, only %d fit", code, text, w, max)
			}
		}
		for _, words := range lang.Weather {
			fits(style{regular, 25}, words, 240) // the narrowest column
		}
		for _, day := range lang.Days {
			fits(style{regular, 22}, day, 120)
		}
		fits(style{regular, 22}, lang.Today, 120)
		for _, month := range lang.Months {
			fits(style{bold, 44}, month, 370)
		}
		fits(style{regular, 20}, lang.Help, 1500)
		for _, label := range []string{lang.Starts, lang.Ends} {
			fits(style{regular, 28}, label, 124)
		}
	}
}

func TestDate(t *testing.T) {
	day := time.Date(2026, 12, 29, 0, 0, 0, 0, time.Local)
	for code, want := range map[string]string{"en": "Tuesday, 29 December", "id": "Selasa, 29 Desember"} {
		if got := languages[code].date(day); got != want {
			t.Errorf("%s: got %q, want %q", code, got, want)
		}
	}
}
