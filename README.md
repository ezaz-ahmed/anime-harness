# Anime Japanese Clip Harness

A local tool that turns a full anime season into 40-50 short vertical clips that teach Japanese.

It reads the subtitles, picks the most memorable lines, and adds a hook, captions and a word card with the reading and meaning. Everything runs on my own PC (RTX 3050, 6 GB) with small local models, using Go, FFmpeg, WhisperX and Qwen, with no paid APIs.

I review each clip, and the approved ones are exported ready to upload to Facebook Reels, YouTube Shorts and TikTok.

## Set up

    mkdir -p data/dict
    curl -fL -o data/dict/JMdict_e.gz http://ftp.edrdg.org/pub/Nihongo/JMdict_e.gz
    for n in 5 4; do curl -fL -o data/dict/n$n.csv https://raw.githubusercontent.com/elzup/jlpt-word-list/master/src/n$n.csv; done
    (cd workers && uv sync)
    ollama pull qwen3.5:4b
    go build -o bin/harness ./cmd/harness

FFmpeg must be on the PATH. A static build in `bin/` works: `export PATH=$PWD/bin:$PATH`.

## Use

    bin/harness ingest <season-folder> --series tempal
    bin/harness run --series tempal --clips 50

Clips go to `export/<series>/`. Hand-made choices go in `series/<series>.json`. What the voice says about each word is in `lessons/notes.json`.

The full spec is in [CLAUDE.md](CLAUDE.md). `legacy/` holds the old Svelte movie app that used to live in this repo.
