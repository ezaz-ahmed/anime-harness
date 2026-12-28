# How to use the harness

It turns one season of any anime into short vertical clips. Each clip teaches one Japanese word. Everything runs on your own PC.

First time on a new PC? Do the "Set up" part of [README.md](README.md) first.

## 1. Open the project

Do this in every new terminal:

```sh
cd /home/cortex/projects/me/anime-harness
export PATH=$PWD/bin:$PATH
```

The second line lets the harness find FFmpeg. Ollama must be running too. If it is not, run `ollama serve` in another terminal.

## 2. Prepare the season folder

Put one season in one folder. Each episode needs:

- a video (`.mkv`, `.mp4`, `.webm`, `.avi`, `.mov`, `.ts`) with the episode number in its name, such as `Show - 01.mkv` or `Show S01E01.mkv`
- Japanese audio (an English dub in the same file is ignored)
- English text subtitles, inside the video or as an `.srt`, `.ass` or `.vtt` file next to it

A Windows folder such as `C:\Users\Cortex\Downloads\My Show` is written `/mnt/c/Users/Cortex/Downloads/My Show` here.

## 3. Make the clips

Choose a short name for the show, using only letters, digits, `-` and `_`. Use the same name in both commands.

```sh
bin/harness ingest "/mnt/c/Users/Cortex/Downloads/My Show" --series myshow
bin/harness run --series myshow --clips 50
```

`ingest` listens to the episodes and writes down the Japanese. `run` picks the lines, adds the voice and makes the clips.

Press Ctrl-C to stop at any time. Run the same command again to continue. Keep the video files where they are until the clips are done.

## 4. Check and upload

The clips are in `export/myshow/`. In Windows Explorer, open:

    \\wsl.localhost\Ubuntu-24.04\home\cortex\projects\me\anime-harness\export\myshow

| File | What it is |
|---|---|
| `clip.mp4` | the video to upload |
| `cover.jpg` | the cover picture |
| `post.txt` | title, description and hashtags to paste |
| `lesson.json` | everything the clip says, and its `lineId` |

`index.csv` lists all the clips. Watch each clip before you upload it: the Japanese is written down by a machine and can be wrong. Uploading is done by hand.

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

Then use `run` again. Only the clips that changed are made again.

If you added a `skip` or a `clips` line, the clip numbers can move and old folders stay behind. Delete `export/myshow/` before you use `run`, and all clips are made again. Copy out anything you edited by hand first.

## Good to know

- A word is taught only once across all shows. To allow a show's words again, delete `data/myshow/taught.json`.
- Do not delete `data/`. It holds the dictionary, the written-down episodes and the list of taught words.
- `--force` does the finished steps again. It is slow.
- After you change Go code, build again: `go build -o bin/harness ./cmd/harness`

## When something goes wrong

| Message | What to do |
|---|---|
| `connection refused` with port 11434 | Ollama is not running: `ollama serve` |
| `"ffmpeg"` or `"ffprobe": executable file not found` | Do step 1 again |
| `no English text subtitles` | Put an `.srt` or `.ass` file next to the video, with the same name |
| `no Japanese audio track` | This file only has a dub, find another version |
| `no episode number in the file name` | Rename the file, for example `Show - 01.mkv` |
| `already holds ...` | Another show uses this `--series` name, choose a new one |
| very few clips | The subtitles may not match the sound. Try another subtitle file and run `ingest` with `--force` |

Other errors name a log file, usually `data/myshow/ep01/job.log`. The reason is at the end of it.
