# How to use the harness

It turns one season of any anime into short vertical clips. Each clip teaches one Japanese word or phrase. Everything runs on your own PC.

First time on a new PC? Do the "Set up" part of [README.md](README.md) first.

## The short way

```sh
cd /home/cortex/projects/me/anime-harness
./anime-harness "/mnt/c/Users/Cortex/Downloads/epi1.mp4"
```

That is all. It makes every clip it can from the episode and prints where they are. Give it a folder instead to do a whole season:

```sh
./anime-harness "/mnt/c/Users/Cortex/Downloads/My Show"
```

- Put quotes around the path. The Windows path `C:\Users\Cortex\Downloads` is written `/mnt/c/Users/Cortex/Downloads`.
- Add `--clips 10` to get only the best 10.
- Press Ctrl-C to stop. Run the same command again to continue.
- Ollama must be running. If it is not, run `ollama serve` in another terminal.

## What each episode needs

- a video: `.mkv`, `.mp4`, `.m4v`, `.webm`, `.avi`, `.mov`, `.ts` or `.m2ts`
- Japanese audio (an English dub in the same file is ignored)
- English text subtitles, inside the video or in a file next to it with the same name: `epi1.mp4` and `epi1.srt` (or `.ass`, `.vtt`)

Subtitles that are part of the picture cannot be read.

For a season, put one season in one folder, with the episode number in each name, such as `Show - 01.mkv` or `Show S01E01.mkv`.

## Check and upload

The clips are in `export/<name>/`. The name comes from the file: `Show - 01.mkv` becomes `show-ep01`. A file called only `epi1.mp4` also gets the name of its folder: `downloads-epi1`. Choose your own with `--series myshow`.

| File | What it is |
|---|---|
| `clip.mp4` | the video to upload |
| `cover.jpg` | the cover picture |
| `post.txt` | title, description and hashtags to paste |
| `lesson.json` | everything the clip says, and its `lineId` |
| `quality.json` | the automatic checks, with what was measured |

`index.csv` lists all the clips. Its last column says `ok` or which automatic check failed, so watch those clips first. A failed check does not remove a clip. Watch each clip before you upload it: the Japanese is written down by a machine and can be wrong. Uploading is done by hand.

## The long way

The same work in two steps. `run` takes the best 50 of a season, at most 4 from one episode; `--clips 0` takes all.

```sh
./anime-harness ingest "/mnt/c/Users/Cortex/Downloads/My Show" --series myshow
./anime-harness run --series myshow --clips 50
```

In the rest of this page, `myshow` is the name of your show.

## Fix or change clips

**Change the lesson of a word:** edit `lessons/notes.json`. The notes are shared by all shows.

```json
"お礼": {
  "use": "Use it for the thanks you give someone who was kind to you.",
  "example": "お礼を言う",
  "exampleKana": "おれい を いう",
  "exampleEnglish": "to say thank you",
  "explain": "“{お礼|おれい}” is the thanks itself. Add “{言う|いう}”, to say, and you express it."
}
```

- `explain` says how the example differs from the word.
- Write Japanese inside `explain` as `{kanji|kana}`, so the Japanese voice says it.
- In `exampleKana`, put spaces between words, and write the particles は and へ as they sound: `わ`, `え`. The screen shows them correctly.
- Keep `use` and `explain` under about 75 letters, or the text gets small.

**Change the choices for one show:** create or edit `series/myshow.json`. Every part is optional:

```json
{
  "skip": ["ep06-0169"],
  "fix": [["wrong Japanese", "right Japanese"]],
  "clips": {
    "ep01-0003": { "word": "きっと", "hook": "You're 99% sure. Say it in Japanese!" },
    "ep01-0310": { "word": "お礼", "ask": "Stop using {ありがとう|ありがとう} / for every thank you!" }
  }
}
```

- `skip`: lines that must not be used. Find a clip's `lineId` in its `lesson.json`.
- `fix`: words that are always misheard in this show.
- `clips`: lines to use for sure, with the word to teach and your own title (8 words at most). Add `ask` to open the clip with the animated teacher.

Then use the same command again, or make just one clip as shown below. Only the clips that changed are made again.

If you added a `skip` or a `clips` line, the clip numbers can move and old folders stay behind. Delete `export/myshow/` first, and all clips are made again. Copy out anything you want to keep before that.

## Teach a phrase or a full sentence

Add it to `lessons/phrases.json`. The harness looks for it in every show and uses the clearest line that contains it.

```json
{
  "ask": "Anime heroes love this line. / Do you know what it means?",
  "rows": [
    { "ja": "俺に任せろ", "kana": "おれ に まかせろ", "english": "leave it to me", "explain": "A bold line for a hero.", "icon": "🦸" },
    { "ja": "任せてください", "kana": "まかせて ください", "english": "please leave it to me", "explain": "The polite way.", "icon": "💼" }
  ],
  "talk": {
    "where": "Your friend is moving house.",
    "lines": [
      { "ja": "荷物が重いよ", "kana": "にもつ が おもい よ", "english": "My bags are heavy." },
      { "ja": "俺に任せろ", "kana": "おれ に まかせろ", "english": "Leave it to me!" }
    ]
  },
  "quiz": {
    "ask": "Your boss needs help. Which one is safe?",
    "right": "任せてください",
    "wrong": "俺に任せろ",
    "why": "At work, always the polite one."
  }
}
```

- The first row is the phrase, spelled as it is in the show. To find lines, look at `ja` in `data/myshow/ep01/lines.json`.
- The other rows take it apart, or compare it with a polite or casual version. One is best: with a conversation and a quiz the clip is then about 35 seconds.
- `talk` is a conversation of exactly two lines. Leave it out if you do not need one.
- `quiz` ends the clip. `right` and `wrong` must be the `ja` of two rows. Leave it out and the clip asks which text has the meaning of the last row.
- `talk` and `quiz` also work for a word in `lessons/notes.json`; there the two texts are the word and its `example`.
- `ask` is the hook. He points at what comes after ` / `, and that part is shown big. Write Japanese in it as `{ありがとう|ありがとう}`: the Japanese voice says it and the screen shows romaji. Keep it under about 11 words, so he is done in 4 seconds. Leave it out to get one from the list.
- `icon` is the picture on the board, any emoji. For words, it is `icon` and `exampleIcon` in `lessons/notes.json`.
- Write Japanese inside `explain` as `{俺|おれ}`. The Japanese voice says it, and that part of the text on the board grows.
- Nothing checks the meanings here, so look them up in a dictionary.
- These clips come on top of `--clips`.

## Add the teacher to the start of a word clip

He explains the board in every clip, and he always opens phrase clips. In a word clip you can also let him open it. He appears in the first 4 seconds and opens with your hook. Then the clip goes on as usual.

1. Find the clip's `lineId` and `head` (the word) in its `lesson.json`.
2. In `series/myshow.json`, under `clips`, add that line with the word and an `ask`, as in the example above. The rules for `ask` are under "Teach a phrase".
3. Make just that clip:

```sh
./anime-harness run --series myshow --only ep01-0310
```

For more clips, put commas between them: `--only ep01-0310,ep07-0109`. `--only` leaves the other clips, `index.csv` and the list of taught words as they are. The show must be ingested first.

To see his expressions, open `assets/teacher/teacher.svg` in a browser.

## Good to know

- A new voice or speed in `workers/speak.py` or a new drawing of the teacher does not remake finished clips. Delete `export/myshow/` and the `clips` folders in `data/myshow/ep*/`, then run again.

- A word is taught only once across all shows. To allow a show's words again, delete `data/myshow/taught.json`.
- Do not delete `data/`. It holds the dictionary, the written-down episodes and the list of taught words.
- `--force` does the finished steps again. It is slow.
- After you change Go code, build again: `go build -o anime-harness ./cmd/harness`

## When something goes wrong

| Message | What to do |
|---|---|
| `the local model is not available` | Run `ollama serve`. If it still fails, run `ollama pull qwen3.5:4b` |
| `"ffmpeg"` or `"ffprobe": executable file not found` | Put FFmpeg in the `bin/` folder, see README.md |
| `no English text subtitles` | Put an `.srt` or `.ass` file next to the video, with the same name |
| `no Japanese audio track` | This file only has a dub, find another version |
| `no episode number in the file name` | Rename the file, for example `Show - 01.mkv` |
| `already holds ...` | Another video already has this name, add `--series` with a new one |
| `line ... is not among the selected clips` | Add the line under `clips` in `series/myshow.json`, and check that `word` is the `head` in `lesson.json` |
| `Executable doesn't exist` in a `job.log` | Run `workers/.venv/bin/playwright install chromium-headless-shell` |
| very few clips | The subtitles may not match the sound. Try another subtitle file and add `--force` |

Other errors name a log file, usually `data/myshow/ep01/job.log`. The reason is at the end of it.
