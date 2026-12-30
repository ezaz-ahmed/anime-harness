"""Draw the animated teacher as transparent PNG frames.

usage: teacher.py jobs.json
  jobs.json  [{"voice": "voice.wav", "out": "folder", "seconds": 2.1, "width": 1080, "rise": true,
               "keys": [[0, "surprised"], [0.4, "talk"]]}]
  keys: from which second he holds which pose, see assets/teacher/teacher.svg. rise: he comes up from below.
Writes folder/0000.png, 0001.png, ... at 30 frames per second.
"""
import json
import os
import sys

import numpy as np
import soundfile
from playwright.sync_api import sync_playwright

FPS = 30
RISE = 0.2  # seconds he takes to come up
EDGE = " ".join(f"drop-shadow({x}px {y}px 0 #fff)" for x, y in [(6, 0), (-6, 0), (0, 6), (0, -6)])  # black hair on a dark scene


def loudness(path):
    """One number from 0 to 1 per frame. It opens his mouth."""
    audio, rate = soundfile.read(path)
    step = rate // FPS
    loud = np.array([np.sqrt(np.mean(audio[i:i + step] ** 2)) for i in range(0, len(audio), step)])
    loud = np.convolve(loud, np.ones(5) / 5, "same")  # his mouth follows syllables, not every small sound
    return np.clip(loud / max(1e-4, np.percentile(loud, 95)), 0, 1).tolist()


def main(jobs_path):
    with open(jobs_path, encoding="utf-8") as f:
        jobs = json.load(f)
    with open("assets/teacher/teacher.svg", encoding="utf-8") as f:
        svg = f.read()
    with sync_playwright() as p:
        browser = p.chromium.launch()
        for job in jobs:
            loud = loudness(job["voice"])
            width = job["width"]
            os.makedirs(job["out"], exist_ok=True)
            page = browser.new_page(viewport={"width": width, "height": round(width * 1480 / 1080)})
            page.set_content(f"<style>body{{margin:0;overflow:hidden}}#teacher{{display:block;width:{width}px;filter:{EDGE}}}</style>{svg}")
            for i in range(round(job["seconds"] * FPS)):
                t = i / FPS
                low = 900 * max(0, 1 - t / RISE) ** 2 if job["rise"] else 0
                page.evaluate("([k, t, l, y]) => { teacher.at(k, t, l); document.getElementById('teacher').style.transform = `translateY(${y}px)` }",
                              [job["keys"], t, loud[i] if i < len(loud) else 0, low])
                page.screenshot(path=f"{job['out']}/{i:04}.png", omit_background=True)
            page.close()
        browser.close()


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit(__doc__)
    main(sys.argv[1])
