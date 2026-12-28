# Anime Japanese Clip Harness

Input: one season of anime (about 24 episodes).
Output: 40 to 50 upload-ready vertical clips that each teach one piece of Japanese, with captions, cover, title and description.

Uploading is manual. Do not build publishing.

Code runs the pipeline. The LLM only makes creative choices. Dictionary facts come from a dictionary, never from the LLM.

## Channel

- Theme: learn Japanese with anime
- Teaching language: English
- Viewer: a beginner who loves anime (JLPT N5 to N4)
- Platforms: Facebook Reels first, also usable as YouTube Shorts and TikTok

## Clip formats

**`one-line`** (about 70% of clips): one memorable line, one word or phrase taught.

| Part | On screen | Sound |
|---|---|---|
| Scene | Opens on the strong line itself, no preview, and runs 2-3 s past it. English subtitles, short title above | Original |
| Word card | Frozen frame: kanji, kana, romaji, meaning, then a short example | Voice: "tsuyoi means strong", when to use it, an example |
| Slow replay | The line again, slower: Japanese with the word highlighted, English above | Original, slowed |
| Question | "Can you use "tsuyoi" in a sentence?" | Voice |

The voice is a local TTS model (Kokoro): an English voice, and a Japanese voice for Japanese words.
What the voice says about a word comes from `lessons/notes.json`, written by hand. A word without a note gets an example sentence from the dictionary (Tatoeba, included in JMdict). Meanings still come from JMdict.

**`word-supercut`** (about 30%): one common word in 3 to 5 scenes from different episodes, then the word card.

Length 15 to 45 s.

## Stack

- Go: CLI, pipeline, job state, LLM client, dictionary, caption files, review page
- SQLite for state (`modernc.org/sqlite`, no CGO)
- `kagome` for splitting Japanese into words with readings
- JMdict for meanings. Record its attribution in `licenses.md` and in the clip description.
- Python only in `workers/` for WhisperX (alignment and missing subtitles) and Kokoro (voice-over)
- FFmpeg for everything visual. Captions and cards are ASS subtitles rendered by libass.
- LLM through an OpenAI-compatible endpoint set in `.env`, served by Ollama on this machine.
- No Node, no Remotion.

## Local small models only

The harness never calls a cloud model or paid API. Once models are downloaded, `harness run` must work with the internet off.

| Job | Model |
|---|---|
| Score lines, choose meanings, write hooks | Qwen3.5 9B Q4 (partly in RAM) or a Qwen model of about 4B (fits in 6 GB) |
| Word timing, missing subtitles | Whisper `large-v3-turbo`, int8 |
| Voice-over | Kokoro 82M |

Test both LLM sizes on the same 30 lines that I have rated. Keep the smaller one if its choices are about as good.

Small models need small tasks:

- One question per call. Never ask for scoring, translation and a hook together.
- Do everything possible in code first: length, level, timing, names, repeats.
- Give 5 good and 5 bad examples in each prompt.
- Prefer choosing over writing: "A or B?", "which of these 4 meanings?"
- Write 5 hooks, then pick the best in a separate call.
- Use structured output with a JSON schema, low temperature and a short context.

Go calls FFmpeg and Python with `exec.CommandContext`. Every call has a timeout, and its stderr is saved to the job log.

I am learning Go. Prefer the standard library, small packages and clear code. When you use a Go idea for the first time (context, channels, worker pools, error wrapping), explain it in 2 lines.

## Machine

- RAM 32 GB, RTX 3050 with 6 GB VRAM
- One model on the GPU at a time. Unload before the next step.
- CPU steps may run in parallel with a small worker pool. GPU steps run one at a time.

## Commands

    harness <video-or-folder>              every possible clip, in one step
    harness ingest  <season-folder> --series <name>
    harness run     --series <name> --clips 50
    harness review  --series <name>        opens a local page
    harness export  --series <name>
    harness status  --series <name>

`run` can be stopped and started again at any time.

## Layout

    cmd/harness/
    internal/pipeline/  steps, resume, logging
    internal/subs/      read SRT, ASS and embedded tracks
    internal/ja/        kagome, JMdict, level lists
    internal/llm/       client, prompts, response checks
    internal/render/    ASS writer, FFmpeg commands
    internal/review/    local web page
    workers/align.py    Japanese text and timing
    workers/speak.py    voice-over
    lessons/notes.json  how to use each word, with an example
    series/<name>.json  names of characters, skip ranges, style
    data/<name>/ep01/   all outputs for one episode
    export/<name>/      finished clips
    eval/ratings.csv

## Pipeline

| # | Step | Scope | Writes |
|---|---|---|---|
| 1 | ingest | episode | `meta.json`, audio, embedded subtitles |
| 2 | subtitles | episode | `lines.json`: Japanese, English, start, end |
| 3 | analyse | episode | `words.json`: base form, reading, level, entry ID |
| 4 | scenes | episode | `shots.json`: shot changes, silences, opening and ending ranges |
| 5 | candidates | episode | `candidates.json`: 5 to 6 per episode |
| 6 | select | season | `selection.json`: the best 60 |
| 7 | lesson | clip | `lesson.json`: word card, hook, translation, question |
| 8 | check | clip | pass or reject with a reason |
| 9 | render | clip | `clip.mp4`, `cover.jpg` |
| 10 | review | clip | approved, rejected or edited |
| 11 | export | season | `export/<name>/` |

## Step rules

**Subtitles.** Use this order: embedded Japanese track, Japanese file next to the video, WhisperX. For English: subtitle track or file, else the LLM translates and the clip is marked `machine-translated`. Subtitle files are often offset. Align them to the audio before use.

**Scenes.** Find the opening and ending by matching repeated audio across episodes. Allow manual ranges in `series/<name>.json`.

**Candidates.** Code first keeps lines that are 2 to 12 words, mostly beginner level, and clearly spoken. The LLM then scores only those, with the 5 lines before and after as context.

    { "lineId": "ep03-0142",
      "targetEntryId": 1234567,
      "format": "one-line",
      "scores": { "emotion": 1-5, "standsAlone": 1-5, "useful": 1-5 },
      "reason": "one sentence" }

**Select.** Rank across the season. At most 4 clips per episode, no target word twice, no two clips from the same scene, no major ending spoilers. Build supercuts from the word index of all episodes.

**Lesson.** Kanji, kana and meaning come from JMdict. Romaji is generated in code. The LLM may only choose which listed meaning fits, and write the hook and the question.

**Check.** Reject when: a cut lands inside a spoken word, length is outside 15 to 45 s, the word is not in the line, the caption does not match the audio after a WhisperX pass, the hook is over 8 words, or the text leaves the safe area.

**Render.** 1080x1920, 30 fps, H.264 and AAC, about -14 LUFS. Original frame in the middle, blurred copy behind it, hook above, captions and word card below. Keep the top 14%, the bottom 35% and the right edge free of important text. Bundle one Japanese font with a license that allows video use.

**Export.** One folder per clip:

    017-daijoubu/
      clip.mp4
      cover.jpg
      post.txt      title, description, hashtags
      lesson.json

Plus `index.csv` with episode, time, word, format and status.

## General rules

1. A step is skipped when its output exists and is valid. `--force` reruns it.
2. Write to a temp file, then rename.
3. Check every LLM response in code. Retry twice, then mark the item failed and continue with the others.
4. One bad episode or clip never stops the season.
5. The LLM never writes timestamps or dictionary facts.
6. Series-specific choices live in `series/<name>.json`.

## Build order

Stop after each phase and show me the result.

- [ ] Phase 1: one episode, one hand-picked line, one finished `one-line` clip. Proves subtitles, word card and render.
- [ ] Phase 2: one episode in, 5 clips out, automatically.
- [ ] Phase 3: review page and export.
- [ ] Phase 4: `word-supercut` across 3 episodes.
- [ ] Phase 5: full season, 60 rendered, 40 to 50 kept.

## Done when

- a full season runs unattended and survives a forced restart
- at least 40 of 60 clips are approved in review
- 0 wrong readings or meanings in 20 clips checked by someone who knows Japanese

## Your first task

1. Check Go, FFmpeg (with libass and NVENC), Python, CUDA and Ollama. Report what is missing.
2. Inspect one episode I give you. List its video, audio and subtitle tracks.
3. Print 20 lines with Japanese, English and times so I can check that they line up.
4. Stop and show me.
