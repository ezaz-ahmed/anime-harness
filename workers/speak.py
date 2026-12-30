"""Speak lesson texts: English with an English voice, Japanese with a Japanese voice.

usage: speak.py jobs.json
  jobs.json  [{"out": "voice.wav", "parts": [{"text": "強い", "kana": "つよい"}, {"text": "means strong."}]}]
             a part with "kana" is Japanese; "other": true takes the second Japanese voice
             "pause": seconds of silence after a part; "ticks": true lets a soft clock tick in it
             "speed" next to "parts": speed of the English voice
Writes each WAV (24 kHz mono) and, next to it, voice.wav.json:
  {"parts": [...], "starts": [seconds each part begins], "words": [[{"text": "means", "at": 1.2}, ...] for each part], "length": seconds}
"""
import json
import os
import sys

import jaconv
import numpy as np
import pyopenjtalk
import soundfile
from kokoro import KModel, KPipeline
from misaki.cutlet import HEPBURN, Cutlet

RATE = 24000
ENGLISH = "am_fenrir"
JAPANESE = {"jm_kumo": 0.7, "jf_alpha": 0.3}  # Kumo alone is very deep and sounds old; the blend is a young man
OTHER = "jf_alpha"  # the other person in a conversation
JAPANESE_SPEED = 0.95


def sounds(text):
    """How text is read, without the differences that only spelling makes: れい/れえ, いう/ゆう, soft vowels."""
    out = pyopenjtalk.g2p(text, kana=False).lower()
    return out.replace("e i", "e e").replace("o u", "o o").replace("y u u", "i u")


def readable(part):
    """The kanji give the best accent; fall back to kana when they would be read wrongly."""
    if sounds(part["text"]) == sounds(part["kana"].replace(" ", "")):
        return part["text"]
    print(f"kana used for {part['text']} ({part['kana']})", file=sys.stderr)
    return part["kana"].replace(" ", "")


def sound_table():
    """misaki's kana table for Kokoro 1.0. Its own constructor needs a 500 MB dictionary, so skip that.

    misaki's other reader writes sounds for a newer model: Kokoro 1.0 drops every "g" and "ryo" from it.
    """
    table = Cutlet.__new__(Cutlet)
    table.table, table.exceptions = dict(HEPBURN), {}
    return table


def phonemes(table, known, text):
    words = []
    for w in pyopenjtalk.run_frontend(text):
        kana = "".join(c for c in jaconv.kata2hira(w["pron"]) if "ぁ" <= c <= "ゖ" or c == "ー")
        if kana.startswith("ー") and words:
            words[-1] += "ː"
            kana = kana[1:]
        words.append("".join(
            table._get_single_mapping(kana[i - 1] if i else None, k, kana[i + 1] if i + 1 < len(kana) else None)
            for i, k in enumerate(kana)))
    out = " ".join(w for w in words if w) + "."
    if not set(out) <= set(known):
        raise ValueError(f"{text}: Kokoro does not know {set(out) - set(known)}")
    return out


def trim(audio):
    """The sound without the silence around it, and how many samples were cut from its start."""
    loud = np.flatnonzero(np.abs(audio) > 0.003)
    if not len(loud):
        return audio, 0
    first = max(0, loud[0] - 1200)
    return audio[first: loud[-1] + 1800], first


def word_times(results):
    """English words with the second each one begins. Punctuation stays with its word."""
    words, offset, joined = [], 0, False
    for r in results:
        for t in r.tokens:
            if joined:
                words[-1]["text"] += t.text
            else:
                at = t.start_ts if t.start_ts is not None else 0
                words.append({"text": t.text, "at": max(offset + at, words[-1]["at"] if words else 0)})
            joined = not t.whitespace
        joined = False
        offset += len(r.audio) / RATE
    return words


def silence(seconds, ticks):
    out = np.zeros(int(RATE * seconds), np.float32)
    if ticks:  # two short, soft clicks a second
        t = np.arange(int(RATE * 0.03)) / RATE
        for at in np.arange(0.2, seconds - 0.1, 0.5):
            i = int(at * RATE)
            out[i:i + len(t)] = 0.06 * np.sin(2 * np.pi * 1100 * t) * np.exp(-t * 180)
    return out


def main(jobs_path):
    with open(jobs_path, encoding="utf-8") as f:
        jobs = json.load(f)
    model = KModel(repo_id="hexgrad/Kokoro-82M").to("cuda").eval()
    english = KPipeline("a", repo_id="hexgrad/Kokoro-82M", model=model)
    japanese = sound_table()
    other_voice = english.load_voice(OTHER)
    japanese_voice = sum(english.load_voice(v) * share for v, share in JAPANESE.items())
    for job in jobs:
        audio, starts, words, length = [], [], [], 0
        for p in job["parts"]:
            if "kana" in p:
                spoken = [KPipeline.infer(model, phonemes(japanese, model.vocab, readable(p)), other_voice if p.get("other") else japanese_voice, JAPANESE_SPEED)]
                said = [{"text": p["text"], "at": 0}]
            else:
                spoken = list(english(p["text"], voice=ENGLISH, speed=job.get("speed", 1.0)))
                said = word_times(spoken)
            sound, early = trim(np.concatenate([r.audio.numpy() for r in spoken]))
            sound = sound * (0.12 / max(1e-4, np.sqrt(np.mean(sound**2))))  # both voices equally loud
            starts.append(length / RATE)
            words.append([{"text": w["text"], "at": (length + max(0, w["at"] * RATE - early)) / RATE} for w in said])
            pause = silence(p.get("pause", 0.12), p.get("ticks"))
            audio += [sound, pause]
            length += len(sound) + len(pause)
        soundfile.write(job["out"] + ".tmp", np.clip(np.concatenate(audio), -1, 1), RATE, format="WAV", subtype="PCM_16")
        os.replace(job["out"] + ".tmp", job["out"])
        with open(job["out"] + ".json.tmp", "w", encoding="utf-8") as f:
            json.dump({"parts": job["parts"], "speed": job.get("speed", 1.0), "starts": starts, "words": words, "length": length / RATE}, f, ensure_ascii=False)
        os.replace(job["out"] + ".json.tmp", job["out"] + ".json")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit(__doc__)
    main(sys.argv[1])
