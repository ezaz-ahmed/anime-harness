# Anime Japanese Clip Harness

A local tool that turns a full anime season into 40-50 short vertical clips that teach Japanese.

It reads the subtitles, picks the most memorable lines, and adds a hook, captions and a short lesson. An animated teacher explains the word or phrase on a board. Everything runs on my own PC (RTX 3050, 6 GB) with small local models, using Go, FFmpeg, WhisperX, Kokoro and Qwen, with no paid APIs.

I review each clip, and the approved ones are exported ready to upload to Facebook Reels, YouTube Shorts and TikTok.

## Set up

    mkdir -p data/dict
    curl -fL -o data/dict/JMdict_e_examp.gz http://ftp.edrdg.org/pub/Nihongo/JMdict_e_examp.gz
    for n in 5 4; do curl -fL -o data/dict/n$n.csv https://raw.githubusercontent.com/elzup/jlpt-word-list/master/src/n$n.csv; done
    (cd workers && uv sync && .venv/bin/playwright install chromium-headless-shell)
    ollama pull qwen3.5:4b
    sudo apt install fonts-noto-color-emoji    # the pictures on the board
    go build -o anime-harness ./cmd/harness

FFmpeg must be on the PATH or in `bin/` (`bin/ffmpeg` and `bin/ffprobe`).

## Use

    ./anime-harness "path/to/epi1.mp4"        every possible clip from one episode
    ./anime-harness "path/to/season folder"   the same for a season
    ./anime-harness run --series myshow --only ep01-0310,ep07-0109    just these clips

Step-by-step guide: [USAGE.md](USAGE.md).

It works with any anime. Each episode needs:

- a video file (mkv, mp4, webm, avi, mov, ts); in a season folder, with an episode number in its name
- a Japanese audio track (an English dub next to it is ignored)
- English text subtitles, inside the video or as an .srt, .ass or .vtt file next to it

Every clip has the same parts: a hook, the scene, what the text means, the line again slowly, a second text to compare, a short conversation if the lesson has one, and a quiz with its answer.

Clips go to `export/<name>/`. There are two kinds:

- **Word:** one word, then a longer text with it, and how the two differ. The texts are in `lessons/notes.json`; other words get an example sentence from the dictionary.
- **Phrase:** a set phrase or a full sentence, taken apart or compared with its polite or casual version. The texts are in `lessons/phrases.json`. These clips come on top of `--clips`.

A word is taught only once across all series. `data/<name>/taught.json` lists the words of each show; delete it to allow them again. Lines forced in by hand are always kept.

Each finished clip is checked automatically: hook length, pacing, subtitle speed, time to think in the quiz, format, playback and loudness. The results are in `quality.json` and in the last column of `index.csv`.

`series/<name>.json` is optional. It holds hand-made choices for one show: lines to skip, words Whisper mishears, lines to force in, hooks for the teacher. See `series/tempal.json`.

## Sound

Only the voices of the anime are kept. `workers/vocals.py` removes the music and most effects with Hybrid Demucs, on the GPU. This makes the lines clearer and removes the soundtrack, but the picture and the voices still belong to the makers of the show.

## The teacher

He explains the board in every clip. He also opens every phrase clip, and each word clip with an `ask` in `series/<name>.json`, with a different hook each time, like "Your ramen hit the floor. React in Japanese. Go!", in the first 4 seconds. Everything he says appears word by word as he says it.

He is one file, `assets/teacher/teacher.svg`. Open it in a browser to see all his expressions and his 30 outfits: half-zip hoodies in many colors, varsity and denim jackets, school uniforms, turtlenecks and yukata. The first one, the gray hoodie, is only for the profile picture and never appears in a clip. Clip 002 gets the second outfit, 003 the third, and so on; clips 001 and 031 wear the olive jacket. To add or change one, edit the `outfits` list in that file. `workers/teacher.py` draws his frames, and his voice is Kokoro's Fenrir, with a young male blend for Japanese. Voices and speed are set in `workers/speak.py`.

The full spec is in [CLAUDE.md](CLAUDE.md). `legacy/` holds the old Svelte movie app that used to live in this repo.
