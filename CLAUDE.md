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
| Teacher, 0-4 s | The animated teacher pops up in front of a blurred still of the scene, then points at the last part of his hook | Voice, a different hook in every clip: "Your ramen hit the floor. React in Japanese. Go!" |
| Scene | Opens on the strong line itself, no preview, and runs 2-3 s past it. The Japanese line above the picture lights up character by character as it is heard, English subtitles below. A clip without the teacher has a short title there instead | Only the voices: Demucs removes the music and effects |
| Board 1 | A plain dark blue screen: an emoji picture, the Japanese text very large, then small kana, romaji, and the meaning smaller than the romaji. The text zooms in when he says it, and a part of it grows each time he says that part. No paragraph of explanation: his words appear as subtitles, Japanese ones in romaji. The teacher stands below and explains | Voice: "orei. It means thanks", then when to use it |
| Slow replay | The line again, slower, in the middle of the board: Japanese above, romaji and English below | Only the voices, slowed |
| Board 2 | The longer text, or the casual or polite version, and how it differs | Voice |
| Conversation | Two speech bubbles from real life, when the lesson has a `talk` | The teacher says where, two Japanese voices speak |
| Quiz | A question and two answers from this lesson. A bar runs out for 2.2 s while he thinks, then the right answer turns green | Voice, soft ticks, the answer and why |

Aim for 25 to 35 s. A simple lesson may be shorter. No picture stays the same for more than 10 s.

Hooks rotate between four styles:

- Challenge: "You can't say konnichiwa. Now greet me!"
- Curiosity: "You've heard this in anime, but do you know what it means?"
- Common mistake: "Your coworker is going home. Don't say sayounara!"
- Real-life scenario: "You're meeting your Japanese boss at 8 AM. What do you say?"

A phrase has its own hook, `ask` in `lessons/phrases.json` or `series/<name>.json`. What comes after ` / ` is shown big while he points at it. Without one, code takes the next from a list in `internal/pipeline/ask.go`. The titles of clips without the teacher rotate through the same styles.

Everything the teacher says is shown word by word, two or three words at a time, each word popping in yellow at the moment it is spoken. The times come from Kokoro.

The teacher explains the board in every clip. He opens a word clip only when it has an `ask` in `series/<name>.json`. Without one, the clip opens on the scene. Keep his part between 3 and 4 s.

He is one SVG drawn in code, `assets/teacher/teacher.svg`: a young man with messy black hair, teal eyes and 30 outfits (half-zip hoodies in many colors, jackets, school uniforms, turtlenecks, yukata), with no letters on them. The clip number picks the outfit. The gray hoodie is only for the profile picture and is never used in a clip. His poses are idle, talk, point, explain, think, warn, happy, surprised and laugh. Code picks the pose from what happens: he warns in a hook about a mistake, listens during the conversation and thinks during the quiz. His mouth follows the loudness of the voice.

The voice is a local TTS model (Kokoro): Fenrir (`am_fenrir`) for English, he is the teacher's voice in the whole clip, and a blend of 70% Kumo (`jm_kumo`) and 30% Alpha (`jf_alpha`) for Japanese words, which sounds like a young man. Alpha alone is the other person in a conversation.

**`phrase`**: the same parts, but it teaches a set phrase (ありがとうございます) or a full sentence (俺は伝説の鍛冶職人だ). The board shows the whole phrase, then takes it apart or compares it with a polite or casual version. Phrases come from `lessons/phrases.json`, written by hand and shared by all shows. Code finds the clearest line that contains one. They come on top of the word clips, and the teacher always opens them.

What the voice says about a word comes from `lessons/notes.json`, written by hand. A word without a note gets an example sentence from the dictionary (Tatoeba, included in JMdict). Meanings still come from JMdict. A `talk` and a `quiz` are written by hand too. Without a `quiz`, code asks which of the two texts has the meaning of the last one. The answers are always texts of the lesson.

**`word-supercut`** (about 30%): one common word in 3 to 5 scenes from different episodes, then the word card.

Length 15 to 45 s.

## Stack

- Go: CLI, pipeline, job state, LLM client, dictionary, caption files, review page
- SQLite for state (`modernc.org/sqlite`, no CGO)
- `kagome` for splitting Japanese into words with readings
- JMdict for meanings. Record its attribution in `licenses.md` and in the clip description.
- Python only in `workers/` for WhisperX (alignment and missing subtitles), Kokoro (voice-over), Demucs (voices without music, included in torchaudio) and the teacher's frames
- Playwright with headless Chromium, only to turn the teacher SVG into PNG frames
- FFmpeg for everything else visual. Captions and cards are ASS subtitles rendered by libass.
- LLM through an OpenAI-compatible endpoint set in `.env`, served by Ollama on this machine.
- No Node, no Remotion.

## Local small models only

The harness never calls a cloud model or paid API. Once models are downloaded, `harness run` must work with the internet off.

| Job | Model |
|---|---|
| Score lines, choose meanings, write hooks | Qwen3.5 9B Q4 (partly in RAM) or a Qwen model of about 4B (fits in 6 GB) |
| Word timing, missing subtitles | Whisper `large-v3-turbo`, int8 |
| Voice-over | Kokoro 82M |
| Remove music from scenes | Hybrid Demucs (`HDEMUCS_HIGH_MUSDB_PLUS`) |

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
    harness run     --series <name> --only ep01-0310,ep07-0109   just these clips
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
    workers/vocals.py   voices of a scene without the music
    workers/teacher.py  frames of the animated teacher
    assets/teacher/     the teacher SVG
    lessons/notes.json  how to use each word, with an example and how they differ
    lessons/phrases.json  set phrases and full sentences
    series/<name>.json  names of characters, skip ranges, style, teacher hooks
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

**Lesson.** Kanji, kana and meaning of a word come from JMdict. Phrases are written by hand and checked against JMdict. Romaji is generated in code. The LLM may only choose which listed meaning fits, and write the hook and the question.

**Check.** After the render, `internal/pipeline/quality.go` measures the hook, pacing, subtitles, quiz and the video file, and writes `quality.json`. A failed check there is a warning for the review. Reject when: a cut lands inside a spoken word, length is outside 15 to 45 s, the word is not in the line, the caption does not match the audio after a WhisperX pass, the hook is over 8 words, or the text leaves the safe area.

**Render.** 1080x1920, 30 fps, H.264 and AAC, about -14 LUFS. Original frame in the middle, blurred copy behind it, hook above, captions and word card below. Keep the top 14%, the bottom 35% and the right edge free of important text. Bundle one Japanese font with a license that allows video use. The emoji pictures use Noto Color Emoji from the system.

**Export.** One folder per clip:

    017-daijoubu/
      clip.mp4
      cover.jpg
      post.txt      title, description, hashtags
      lesson.json
      quality.json  the automatic checks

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
