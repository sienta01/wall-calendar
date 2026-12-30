# Wallcal

A wall calendar for a Raspberry Pi with a 1920x1080 screen in landscape: clock
and weather, today, and the month side by side. You choose the columns, their
width and what is in them.

![The calendar in Indonesian with sample data](screenshot.png)

It is a single program that draws straight to the screen. No browser and no
desktop run. It redraws once a minute, when data changes and when you touch it,
and sleeps the rest of the time. Calendars are loaded every 10 minutes, the weather
every 30.

Calendars come from any number of Google accounts, weather from
[Open-Meteo](https://open-meteo.com), which needs no account, or from
[Pirate Weather](https://pirateweather.net) with your own API key.

Today looks like the day view of [G-Kalender](https://github.com/sienta01/g-kalender): all-day events on top, then all 24
hours with the events as blocks. Events at the same time stand side by side,
finished ones are dimmed, and a red line marks the current time.

## Using it

A touchscreen, a mouse and a keyboard all work, also when plugged in later. Without
any of them the calendar is for looking only.

| To | Touch or click | Key |
| --- | --- | --- |
| see another day | `‹` and `›`, or a day in the month | left, right |
| see another month | `‹` and `›` next to the month | |
| go to a date | the calendar sheet next to the month, then the year, month and day | `g` |
| go back to today | **Today** | `t` |
| add an event | `+`, or an empty place in the hours | `n` |
| change or delete an event | the event in the hours | |
| move an event | drag it to another time or day | |
| load everything again now | the sync time at the bottom left | `r` |
| show or hide calendars | the calendar names below the hours | `c` |
| load the weather again | the round arrow | |
| see the weather by hour or by day | the clock below the round arrow | |

The bottom line shows when the calendars were last loaded, in green if the latest try
worked, and the most useful keys. A problem takes its place until it is solved.

In the last days of a month, from the Monday of the week in which the next month begins,
the next month is shown. `‹` next to it leads back to the present one.

Dragging works in the hours, in steps of 15 minutes, and in the month, where the time
stays the same. You can also drag from one to the other. A yellow frame shows where the
event goes. To cancel, press any key or let go outside the days.

In the form for an event, Enter saves and Escape cancels. In the list of calendars,
both close it; ticking needs a touch or a click. In the window for a date, left and
right change the day and Enter goes there. The keyboard on the screen
is always there; a real one uses the US layout.

After 5 minutes without input the screen returns to today and closes an open form
without saving it, or the list of calendars. Last month
to three months ahead is always loaded and stored. Other months are loaded when you go
there, which needs the internet and takes a few seconds.

Good to know about changes:

- They go to Google Calendar, so they appear on your phone too. **Anyone who can
  touch the screen can make them.**
- Changing an event that repeats changes only that date, not the whole series.
- Google normally does not email the guests of an event about changes made here.
- Events that you may not change, such as holidays or invitations from others, open
  for reading only.

### Weather by hour

The weather shows the next hours, and when the sun rises (↑) and sets (↓) next. Tap
the clock below the round arrow to see the next days instead, and again to go back.
This applies to all `weather` parts until a restart; `weather_view` in the settings
decides what they start with. Times are in the local time of the place. A part that is too low for the hours has no
such button and keeps showing days.

### Show and hide calendars

Tap the calendar names below the hours. The list has every calendar of all accounts;
tick those that the wall should show. This changes only this screen, not Google
Calendar, and is kept after a restart. A calendar that you never touched here follows
its tick in Google Calendar.

Events of a hidden calendar are not loaded. When you show it again, they appear after
a few seconds and need the internet.

To forget all choices and follow Google again, stop Wallcal, delete
`~/.config/wallcal/data/calendars.json` and start it.

### Without internet

Events are stored on the Pi, so they are there after a restart without internet.
Changes work too: they appear at once, wait on the Pi and are sent when the
connection is back. The line at the bottom says how many are waiting. If Google
refuses a change, for example because the event was deleted elsewhere, that line
says so until the next touch.

The weather is not stored; after a restart it needs the internet once.

## 1. Prepare the Pi

Install **Raspberry Pi OS Lite**. On an existing system with a desktop, switch it
off, because it would cover the calendar:

```bash
sudo systemctl set-default multi-user.target
```

Set the time zone with `sudo raspi-config`; the calendar uses it.

## 2. Install

### Download

Ready-made files are on the
[releases page](https://github.com/sienta01/wall-calendar/releases/latest). For a
64-bit system (`uname -m` on the Pi says `aarch64`), run this on the Pi:

```bash
curl -LO https://github.com/sienta01/wall-calendar/releases/download/v1.0.0/wallcal-1.0.0-linux-arm64.tar.gz
```

```bash
tar -xzf wallcal-1.0.0-linux-arm64.tar.gz && cd wallcal-1.0.0-linux-arm64
```

For a 32-bit system (`armv6l` or `armv7l`), use `armv6` instead of `arm64` in both
commands. Then continue with "Set up on the Pi".

### Or build it yourself

On a computer with [Go](https://go.dev). For a 64-bit system:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o wallcal .
```

For a 32-bit system:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 go build -trimpath -ldflags="-s -w" -o wallcal .
```

Replace `pi@raspberrypi.local` with your user and Pi:

```bash
scp wallcal wallcal@.service config.example.json pi@raspberrypi.local:
```

### Set up on the Pi

In the folder with the files:

```bash
sudo install wallcal /usr/local/bin/
```

```bash
sudo install -m 644 wallcal@.service /etc/systemd/system/
```

```bash
mkdir -p ~/.config/wallcal && cp config.example.json ~/.config/wallcal/config.json
```

Edit `~/.config/wallcal/config.json`:

- `latitude` and `longitude`: your place. They are sent to the weather provider.
- `language`: `id` for Indonesian or `en` for English, the default. It changes the
  texts on the screen. Event and calendar names stay as they are in Google.
- `return_to_today_minutes`: how long the screen waits without input before it
  returns to today. 0 turns that off.
- `weather_view`: `hourly`, the default, or `daily`.
- `weather_provider`: `open-meteo` or `pirate-weather`. Without it, Pirate Weather is
  used if there is a key, otherwise Open-Meteo.
- `pirate_weather_key`: your API key from [Pirate Weather](https://pirateweather.net).
  Leave it empty for Open-Meteo. A new key can take 20 minutes to work; until then the
  log says `HTTP 401`. Each place needs about 1,500 of the 10,000 free calls a month.
  With a key in it, make the file private: `chmod 600 ~/.config/wallcal/config.json`.
- `columns`: what is on the screen, from left to right. See below.

### Columns

Each column has a `width` and `parts` from top to bottom. Widths are relative: 4, 6
and 9 give the last column 9 of 19 parts of the screen. A part has one of these
types:

| Type | Shows | Column needs at least |
| --- | --- | --- |
| `clock` | time and date | 300 of 1920 pixels |
| `weather` | weather now and the next days or hours | 300 |
| `day` | one day | 500 |
| `3-day` | three days | 600 |
| `week` | Monday to Sunday | 800 |
| `month` | the month | 560 |

A `weather` part can have its own `name`, `latitude` and `longitude` to show another
city. This example has two cities, three days and the month:

```json
"columns": [
  {"width": 4, "parts": [
    {"type": "clock"},
    {"type": "weather", "name": "Jakarta"},
    {"type": "weather", "name": "Tokyo", "latitude": 35.68, "longitude": 139.69}
  ]},
  {"width": 8, "parts": [{"type": "3-day"}]},
  {"width": 8, "parts": [{"type": "month"}]}
]
```

And this one a clock and the week:

```json
"columns": [
  {"width": 1, "parts": [{"type": "clock"}, {"type": "weather"}]},
  {"width": 4, "parts": [{"type": "week"}]}
]
```

The names of the calendars are below the first part that shows days. If a setting is
wrong, Wallcal does not start and the log says which one.

## 3. Let Wallcal use Google Calendar

If you already connected G-Kalender to Google, copy the `credentials.json` you
downloaded for it to the Pi as `~/.config/wallcal/client.json` and continue with
step 4.

Otherwise do this once, for all accounts, at <https://console.cloud.google.com>:

1. Create a project and enable the **Google Calendar API** in it.
2. Open **Google Auth Platform**, fill in the app name and email, and choose the
   audience **External**.
3. Under **Audience**, select **Publish app**. If it stays in "Testing", Google
   ends every sign-in after 7 days.
4. Under **Clients**, create a client of type **Desktop app** and download its
   JSON file.
5. Copy that file to the Pi as `~/.config/wallcal/client.json`.

## 4. Add accounts

On the Pi, also over SSH. Run it once per Google account, with a name you choose:

```bash
wallcal auth personal
```

```bash
wallcal auth work
```

Google warns that it has not verified the app, because it is your own. Continue
through **Advanced**, and tick all permissions: one is for reading calendars, the
other for changing events. A company or school may block such apps for its accounts.

Accounts added with an earlier version could only read. Run `wallcal auth` with the
same name again to be able to change events.

At first the screen shows the calendars that are ticked in the calendar list at
<https://calendar.google.com>, in the same colors. You can change that on the screen,
see "Show and hide calendars". Their names and colors are listed
below today's events. The main calendar of an account appears under the name you
chose above instead of the email address, unless you renamed it in Google Calendar.
An event that several accounts share appears once. Declined invitations are left out.

To remove an account, delete `~/.config/wallcal/accounts/NAME.json` and its stored
events, `~/.config/wallcal/data/agenda-NAME.json`. To withdraw
the permission too, use <https://myaccount.google.com/connections>.

## 5. Start

Replace `pi` with your user:

```bash
sudo systemctl enable --now wallcal@pi
```

Restart it after adding or removing accounts or changing the settings:

```bash
sudo systemctl restart wallcal@pi
```

## If something is wrong

Problems with an account or the weather appear in yellow at the bottom of the
screen. Everything else is in the log:

```bash
journalctl -u wallcal@pi -n 50
```

- `the screen is … pixels, but it has to be 1920,1080`: add
  `video=HDMI-A-1:1920x1080@60` to the end of the line in
  `/boot/firmware/cmdline.txt` and restart the Pi.
- `touch, mouse and keyboard: … permission denied`: the service file is from an
  earlier version. Install it again as in step 2, then run
  `sudo systemctl daemon-reload` and restart Wallcal.
- While Wallcal runs, the keyboard belongs to it, and Ctrl+Alt+F2 does not lead to
  another console. Use SSH.
- To see the picture without the screen, run `wallcal snapshot picture.png`.
- Scripts other than Latin, Greek and Cyrillic are left out of titles, because the
  built-in fonts have no such characters. Emoji are shown.

## Development

`go test ./...` runs the tests. `go test -run Render -artifacts .` also saves
sample pictures.

The emoji are from [Noto Color Emoji](https://github.com/googlefonts/noto-emoji) by
Google, under the SIL Open Font License in [emoji/LICENSE](emoji/LICENSE). To get newer
emoji, replace `emoji/NotoColorEmoji.ttf` and run the tests.

## License

[MIT](LICENSE), except for the emoji font, which has [its own license](emoji/LICENSE).
