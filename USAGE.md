# How to use the harness

It turns one season of any anime into short vertical clips. Each clip teaches one Japanese word. Everything runs on your own PC.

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

`index.csv` lists all the clips. Watch each clip before you upload it: the Japanese is written down by a machine and can be wrong. Uploading is done by hand.

## The long way

The same work in two steps. `run` takes the best 50 of a season, at most 4 from one episode; `--clips 0` takes all.

```sh
./anime-harness ingest "/mnt/c/Users/Cortex/Downloads/My Show" --series myshow
./anime-harness run --series myshow --clips 50
```

In the rest of this page, `myshow` is the name of your show.

## Fix or change clips

**Change what the voice says about a word:** edit `lessons/notes.json`. The notes are shared by all shows.

**Change the choices for one show:** create or edit `series/myshow.json`. Every part is optional:

```json
{
  "skip": ["ep06-0169"],
  "fix": [["wrong Japanese", "right Japanese"]],
  "clips": {
    "ep01-0003": { "word": "きっと", "hook": "The scariest enemy isn't a monster" }
  }
}
```

- `skip`: lines that must not be used. Find a clip's `lineId` in its `lesson.json`.
- `fix`: words that are always misheard in this show.
- `clips`: lines to use for sure, with the word to teach and your own title (8 words at most).

Then use the same command again. Only the clips that changed are made again.

If you added a `skip` or a `clips` line, the clip numbers can move and old folders stay behind. Delete `export/myshow/` first, and all clips are made again. Copy out anything you want to keep before that.

## Good to know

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
| very few clips | The subtitles may not match the sound. Try another subtitle file and add `--force` |

Other errors name a log file, usually `data/myshow/ep01/job.log`. The reason is at the end of it.
