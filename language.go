package main

import (
	"fmt"
	"time"
)

// Language holds every text that can appear on the screen.
type Language struct {
	Days        [7]string // from Sunday, like time.Weekday
	ShortDays   [7]string
	Months      [12]string
	ShortMonths [12]string
	Weather     [conditionCount]string

	Today, AllDay                    string
	LoadingCalendars, LoadingWeather string
	Busy, UnreadableTitle            string
	More, FeelsLike                  string // with the number or the degrees

	WeatherName          string
	SignInAgain          string // with the account, twice
	CannotConnect, Stale string // with the account; Stale also with the time
	NoCalendar           string
	Unsent               string // with the account and the number of changes
	Refused              string // with the title

	NewEvent, EditEvent, EventDetails string
	TitleHint, Starts, Ends           string
	Save, Cancel, Close               string
	Delete, ConfirmDelete             string
	TitleMissing, OnlyThisDate        string
	ReadOnly, NoWritableCalendar      string
	Calendars                         string
	Syncing, Synced                   string // Synced with the time
	Help                              string
	GoToDate                          string
	NotLoaded                         string // for months that are not stored
}

// languages by the code used in config.json.
var languages = map[string]*Language{
	"en": {
		Days:      [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
		ShortDays: [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
		Months: [12]string{"January", "February", "March", "April", "May", "June", "July",
			"August", "September", "October", "November", "December"},
		ShortMonths: [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
		Weather: [conditionCount]string{
			clearSky: "Clear", mostlyClear: "Mostly clear", partlyCloudy: "Partly cloudy",
			overcast: "Overcast", fog: "Fog", drizzle: "Drizzle", lightRain: "Light rain",
			rain: "Rain", heavyRain: "Heavy rain", freezingRain: "Freezing rain", showers: "Showers",
			snow: "Snow", snowShowers: "Snow showers", thunderstorm: "Thunderstorm", unknown: "Unknown",
		},
		Today: "Today", AllDay: "All day",
		LoadingCalendars: "Loading calendars…", LoadingWeather: "Loading weather…",
		Busy: "Busy", UnreadableTitle: "(title cannot be shown)",
		More: "%d more", FeelsLike: "feels like %s",
		WeatherName:   "Weather",
		SignInAgain:   `%s: sign in again with "wallcal auth %s"`,
		CannotConnect: "%s: cannot connect, trying again",
		Stale:         "%s: not updated since %s",
		NoCalendar:    `No calendar yet. Run "wallcal auth NAME"`,
		Unsent:        "%s: %d changes not sent yet",
		Refused:       `Not saved, Google refused the change to "%s"`,
		NewEvent:      "New event", EditEvent: "Edit event", EventDetails: "Event",
		TitleHint: "Title", Starts: "Starts", Ends: "Ends",
		Save: "Save", Cancel: "Cancel", Close: "Close",
		Delete: "Delete", ConfirmDelete: "Really delete?",
		TitleMissing:       "The title is missing",
		OnlyThisDate:       "This event repeats. Changes apply to this date only.",
		ReadOnly:           "This event cannot be changed here.",
		NoWritableCalendar: "There is no calendar that you can add events to",
		Calendars:          "Calendars",
		Syncing:            "syncing…", Synced: "synced %s",
		Help:     "←/→ other days · t today · g go to date · n new event · c calendars · r sync · tap an event to edit, drag to move, tap an empty hour to add",
		GoToDate: "Go to date", NotLoaded: "Cannot load this month, trying again",
	},
	"id": {
		Days:      [7]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"},
		ShortDays: [7]string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"},
		Months: [12]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli",
			"Agustus", "September", "Oktober", "November", "Desember"},
		ShortMonths: [12]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"},
		Weather: [conditionCount]string{
			clearSky: "Cerah", mostlyClear: "Umumnya cerah", partlyCloudy: "Cerah berawan",
			overcast: "Berawan tebal", fog: "Kabut", drizzle: "Gerimis", lightRain: "Hujan ringan",
			rain: "Hujan sedang", heavyRain: "Hujan lebat", freezingRain: "Hujan beku", showers: "Hujan sesaat",
			snow: "Salju", snowShowers: "Hujan salju", thunderstorm: "Hujan petir", unknown: "Tidak diketahui",
		},
		Today: "Hari ini", AllDay: "Seharian",
		LoadingCalendars: "Memuat kalender…", LoadingWeather: "Memuat cuaca…",
		Busy: "Sibuk", UnreadableTitle: "(judul tidak dapat ditampilkan)",
		More: "%d lagi", FeelsLike: "terasa seperti %s",
		WeatherName:   "Cuaca",
		SignInAgain:   `%s: masuk lagi dengan "wallcal auth %s"`,
		CannotConnect: "%s: tidak dapat terhubung, mencoba lagi",
		Stale:         "%s: belum diperbarui sejak %s",
		NoCalendar:    `Belum ada kalender. Jalankan "wallcal auth NAMA"`,
		Unsent:        "%s: %d perubahan belum terkirim",
		Refused:       `Tidak tersimpan, Google menolak perubahan pada "%s"`,
		NewEvent:      "Acara baru", EditEvent: "Ubah acara", EventDetails: "Acara",
		TitleHint: "Judul", Starts: "Mulai", Ends: "Selesai",
		Save: "Simpan", Cancel: "Batal", Close: "Tutup",
		Delete: "Hapus", ConfirmDelete: "Yakin hapus?",
		TitleMissing:       "Judul masih kosong",
		OnlyThisDate:       "Acara ini berulang. Perubahan hanya berlaku untuk tanggal ini.",
		ReadOnly:           "Acara ini tidak dapat diubah di sini.",
		NoWritableCalendar: "Tidak ada kalender yang dapat ditambahi acara",
		Calendars:          "Kalender",
		Syncing:            "menyinkronkan…", Synced: "tersinkron %s",
		Help:     "←/→ hari lain · t hari ini · g ke tanggal · n acara baru · c kalender · r sinkron · ketuk acara untuk mengubah, seret untuk memindah, ketuk jam kosong untuk menambah",
		GoToDate: "Ke tanggal", NotLoaded: "Bulan ini tidak dapat dimuat, mencoba lagi",
	},
}

// shortDate returns, for example, "29 Dec".
func (l *Language) shortDate(t time.Time) string {
	return fmt.Sprintf("%d %s", t.Day(), l.ShortMonths[t.Month()-1])
}

// date returns, for example, "Tuesday, 29 December".
func (l *Language) date(t time.Time) string {
	return fmt.Sprintf("%s, %d %s", l.Days[t.Weekday()], t.Day(), l.Months[t.Month()-1])
}
