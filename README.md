# WA-Wrapped

WA-Wrapped is a simple web app that turns a WhatsApp chat export into a set of story-like slides. It shows your message count, who talks most, your busiest day, your hours, emojis, top words, streaks, replies, stickers, awards, and a chat summary called "How you two chat".

![WA-Wrapped preview](static/img/WA-Wrapped.png)

## Features

- Mobile-first dark interface with vertical slides and a down arrow button on each slide.
- Supports `.txt`, `.zip`, and `.gz` WhatsApp exports.
- Finds dates, names, messages, media counts, emojis, words, phrases, reply times, streaks, and comebacks.
- Shows a share card that you can save as an image.
- Plays three background songs at random in a row. Use **Change song** to switch to a different track, and **Play music** / **Pause music** to control sound.
- Shows a playful message when an export is empty because disappearing messages was on.

## Use

1. Make sure Go 1.26 or later is installed. Check with `go version`.
2. Clone the repo and enter its folder:

   ```sh
   git clone https://github.com/nduagoziem/wa-wrapped.git
   cd wa-wrapped
   ```

3. Run the app with `go run .` and open http://localhost:8080.
4. Tests: `go test ./...`
5. In WhatsApp, open the chat, tap **Export chat**, and choose **Without media**.
6. Choose the exported file on the home page.
7. Scroll through the slides, or tap the down arrow button at the bottom of each slide.

The file stays in memory and is not stored.

Your result and the other person's result may differ. One of you may have lost some chats, or the export may cover a different time. Each result only shows the messages in that person's export.

If the export is empty, check whether disappearing messages was on. Turn it off in the chat settings, export again, and upload the new file.

## Install

For Linux and macOS, install the latest release if you prefer to run the binary:

```sh
curl -fsSL https://raw.githubusercontent.com/nduagoziem/wa-wrapped/main/install.sh | sh
```

For Windows, run this in PowerShell:

```powershell
powershell -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/nduagoziem/wa-wrapped/main/install.ps1 | iex"
```

Or download the latest release for your OS directly [here](https://github.com/nduagoziem/wa-wrapped/releases/latest).
