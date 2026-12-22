# Chat Wrapped

Chat Wrapped turns a WhatsApp chat export into a set of story-like slides. It shows your message count, who talks most, your busiest day, your hours, emojis, top words, streaks, replies, stickers, awards, and a chat summary called "How you two chat".

## Features

- Mobile-first dark interface with vertical slides and a down arrow button on each slide.
- Supports `.txt`, `.zip`, and `.gz` WhatsApp exports.
- Finds dates, names, messages, media counts, emojis, words, phrases, reply times, streaks, and comebacks.
- Shows a share card that you can save as an image.
- Plays three background songs at random in a row. Use **Change song** to switch to a different track, and **Play music** / **Pause music** to control sound.
- Shows a playful message when an export is empty because disappearing messages was on.
- Uses the Playfair Display font for the chat summary, with Georgia as a fallback.

## Use

1. Run the app and open http://localhost:8080.
2. In WhatsApp, open the chat, tap **Export chat**, and choose **Without media**.
3. Choose the exported file on the home page.
4. Scroll through the slides, or tap the down arrow button at the bottom of each slide.

The file stays in memory and is not stored.

Your result and the other person's result may differ. One of you may have lost some chats, or the export may cover a different time. Each result only shows the messages in that person's export.

If the export is empty, check whether disappearing messages was on. Turn it off in the chat settings, export again, and upload the new file.

## Run and test

Run: `go run .` then open http://localhost:8080.

Test: `go test ./...`
