# Anime Japanese Clip Harness

A local tool that turns a full anime season into 40-50 short vertical clips that teach Japanese.

It reads the subtitles, picks the most memorable lines, and adds a hook, captions and a word card with the reading and meaning. Everything runs on my own PC (RTX 3050, 6 GB) with small local models, using Go, FFmpeg, WhisperX and Qwen, with no paid APIs.

I review each clip, and the approved ones are exported ready to upload to Facebook Reels, YouTube Shorts and TikTok.

## Set up

    mkdir -p data/dict
    curl -fL -o data/dict/JMdict_e_examp.gz http://ftp.edrdg.org/pub/Nihongo/JMdict_e_examp.gz
    for n in 5 4; do curl -fL -o data/dict/n$n.csv https://raw.githubusercontent.com/elzup/jlpt-word-list/master/src/n$n.csv; done
    (cd workers && uv sync)
    ollama pull qwen3.5:4b
    go build -o anime-harness ./cmd/harness

FFmpeg must be on the PATH or in `bin/` (`bin/ffmpeg` and `bin/ffprobe`).

## Use

    ./anime-harness "path/to/epi1.mp4"        every possible clip from one episode
    ./anime-harness "path/to/season folder"   the same for a season

Step-by-step guide: [USAGE.md](USAGE.md).

It works with any anime. Each episode needs:

- a video file (mkv, mp4, webm, avi, mov, ts); in a season folder, with an episode number in its name
- a Japanese audio track (an English dub next to it is ignored)
- English text subtitles, inside the video or as an .srt, .ass or .vtt file next to it

Clips go to `export/<name>/`. What the voice says about each word is in `lessons/notes.json`; other words get an example sentence from the dictionary.

A word is taught only once across all series. `data/<name>/taught.json` lists the words of each show; delete it to allow them again. Lines forced in by hand are always kept.

`series/<name>.json` is optional. It holds hand-made choices for one show: lines to skip, words Whisper mishears, lines to force in. See `series/tempal.json`.

The full spec is in [CLAUDE.md](CLAUDE.md). `legacy/` holds the old Svelte movie app that used to live in this repo.
