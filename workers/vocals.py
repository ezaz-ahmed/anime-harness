"""Keep only the voices of a scene: music and most effects are removed.

usage: vocals.py jobs.json
  jobs.json  [{"video": "ep.mkv", "audio": 0, "start": 12.5, "length": 6.0, "out": "vocals.wav"}]
             audio is the position of the track among the audio tracks
Writes each WAV (44.1 kHz stereo, exactly that long) and, next to it, vocals.wav.json with its job.
"""
import json
import os
import subprocess
import sys

import numpy as np
import soundfile
import torch
from torchaudio.pipelines import HDEMUCS_HIGH_MUSDB_PLUS as DEMUCS

RATE = DEMUCS.sample_rate
MARGIN = 2  # seconds of sound around the scene, so the model does not start in the middle of a word


def load(job, start, length):
    raw = subprocess.run(
        ["ffmpeg", "-nostdin", "-v", "error", "-ss", f"{start:.3f}", "-t", f"{length:.3f}", "-i", job["video"],
         "-map", f"0:a:{job['audio']}", "-ac", "2", "-ar", str(RATE), "-f", "f32le", "-"],
        check=True, stdout=subprocess.PIPE).stdout
    if not raw:
        raise ValueError(f"no sound at {start:.1f} s in {job['video']}")
    return torch.from_numpy(np.frombuffer(raw, np.float32).copy()).view(-1, 2).T


def main(jobs_path):
    with open(jobs_path, encoding="utf-8") as f:
        jobs = json.load(f)
    model = DEMUCS.get_model().to("cuda").eval()
    voices = model.sources.index("vocals")
    for job in jobs:
        before = min(MARGIN, job["start"])
        # shortcut: the scene goes through the model in one piece, cut it into chunks if scenes grow beyond 30 s
        mix = load(job, job["start"] - before, before + job["length"] + MARGIN)
        mean, std = mix.mean(), mix.std() + 1e-8
        with torch.inference_mode():
            out = model(((mix - mean) / std)[None].to("cuda"))[0, voices].cpu() * std + mean
        first, n = round(before * RATE), round(job["length"] * RATE)
        scene = out[:, first:first + n].T.numpy()
        scene = np.pad(scene, ((0, n - len(scene)), (0, 0)))  # the end of the episode
        soundfile.write(job["out"] + ".tmp", np.clip(scene, -1, 1), RATE, format="WAV", subtype="PCM_16")
        os.replace(job["out"] + ".tmp", job["out"])
        with open(job["out"] + ".json.tmp", "w", encoding="utf-8") as f:
            json.dump(job, f, ensure_ascii=False)
        os.replace(job["out"] + ".json.tmp", job["out"] + ".json")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit(__doc__)
    main(sys.argv[1])
