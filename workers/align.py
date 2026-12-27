"""Transcribe the Japanese spoken in each subtitle cue and time every character.

usage: align.py audio.wav cues.json out.json
  audio.wav  16 kHz mono 16-bit
  cues.json  [{"start": 4.79, "end": 10.57}, ...] in seconds, from the English subtitles
  out.json   one item per cue, same order; "ja" is "" when nothing was heard
"""
import gc
import json
import os
import sys
import wave

import numpy as np
import torch
import whisperx
from faster_whisper import BatchedInferencePipeline, WhisperModel


def load_wav(path):
    # whisperx.load_audio needs an ffmpeg on PATH; the harness already hands us the right format.
    with wave.open(path, "rb") as w:
        if (w.getframerate(), w.getnchannels(), w.getsampwidth()) != (16000, 1, 2):
            raise SystemExit(f"{path}: want 16 kHz mono 16-bit WAV")
        return np.frombuffer(w.readframes(w.getnframes()), np.int16).astype(np.float32) / 32768


def main(audio_path, cues_path, out_path):
    audio = load_wav(audio_path)
    with open(cues_path, encoding="utf-8") as f:
        cues = json.load(f)

    # One clip per cue: letting WhisperX pick its own chunks merges speakers and the times drift.
    clips = [{"start": max(0, c["start"] - 0.1), "end": min(len(audio) / 16000, c["end"] + 0.2)} for c in cues]
    # faster-whisper crashes when overlapping cues add up to more than the audio, so add silence at the end.
    missing = sum(c["end"] - c["start"] for c in clips) - len(audio) / 16000
    heard = np.pad(audio, (0, max(0, int((missing + 1) * 16000))))
    model = WhisperModel("large-v3-turbo", device="cuda", compute_type="int8")
    segments, _ = BatchedInferencePipeline(model).transcribe(
        heard, language="ja", clip_timestamps=clips, batch_size=4, without_timestamps=True)
    lines = [{**c, "ja": "", "confidence": None, "chars": []} for c in cues]
    for s in segments:
        i = min(range(len(clips)), key=lambda i: abs(clips[i]["start"] - s.start) + abs(clips[i]["end"] - s.end))
        lines[i]["ja"] += s.text.strip()
        lines[i]["confidence"] = round(float(np.exp(s.avg_logprob)), 2)

    # One model on the GPU at a time.
    del model
    gc.collect()
    torch.cuda.empty_cache()

    align_model, meta = whisperx.load_align_model("ja", "cuda")
    for line, clip in zip(lines, clips):
        if line["ja"]:
            timed = whisperx.align([{**clip, "text": line["ja"]}], align_model, meta, audio, "cuda")
            line["chars"] = [w for s in timed["segments"] for w in s["words"]]

    tmp = out_path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(lines, f, ensure_ascii=False, indent=1, default=float)
    os.replace(tmp, out_path)


if __name__ == "__main__":
    if len(sys.argv) != 4:
        raise SystemExit(__doc__)
    main(*sys.argv[1:])
