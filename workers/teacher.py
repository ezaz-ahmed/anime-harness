"""Draw the animated teacher as transparent PNG frames.

usage: teacher.py jobs.json
  jobs.json  [{"voice": "voice.wav", "out": "folder", "seconds": 2.1, "width": 1080, "rise": true,
               "outfit": 1, "top": 0, "pictures": [[0, "🙇"]],
               "keys": [[0, "surprised"], [0.4, "talk"]]}]
  keys: from which second he holds which pose, see assets/teacher/teacher.svg. rise: he comes up from below.
  outfit: number of his outfit, from 1. After the last one it starts again. Outfit 1 is never worn in a clip.
  pictures: from which second which emoji is shown. With pictures, the frames are 1080 wide and he stands "top" below their upper edge.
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


PICTURE = 210  # height of an emoji
# The page's own script: his pose, how far he still has to rise, and the picture that pops in and then floats.
DRAW = """([keys, t, loud, low, pictures]) => {
  teacher.at(keys, t, loud);
  document.getElementById('teacher').style.transform = `translateY(${low}px)`;
  const now = pictures.filter(p => p[0] <= t).pop(), box = document.getElementById('picture');
  if (!now) { box.textContent = ''; return; }
  const s = t - now[0], spring = 1 - Math.exp(-9 * s) * Math.cos(16 * s);
  box.textContent = now[1];
  box.style.transform = `translateY(${8 * Math.sin(3 * s)}px) rotate(${3 * Math.sin(2.2 * s)}deg) scale(${Math.max(0, spring)})`;
}"""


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
            pictures, top = job.get("pictures") or [], job.get("top", 0)
            page = browser.new_page(viewport={"width": 1080 if pictures else width, "height": top + round(width * 1480 / 1080)})
            page.set_content(f"""<style>body{{margin:0;overflow:hidden}}
                #teacher{{display:block;width:{width}px;margin:{top}px auto 0;filter:{EDGE}}}
                #picture{{position:absolute;top:10px;width:100%;text-align:center;font:{PICTURE * 0.85}px/{PICTURE}px 'Noto Color Emoji'}}</style>
                {svg}<div id="picture"></div>""")
            # the gray hoodie, position 0, is only for the profile picture: those clips get the olive jacket
            page.evaluate("n => teacher.wear(n % teacher.outfits.length || 15)", job.get("outfit", 1) - 1)
            for i in range(round(job["seconds"] * FPS)):
                t = i / FPS
                low = 900 * max(0, 1 - t / RISE) ** 2 if job["rise"] else 0
                page.evaluate(DRAW, [job["keys"], t, loud[i] if i < len(loud) else 0, low, pictures])
                page.screenshot(path=f"{job['out']}/{i:04}.png", omit_background=True)
            page.close()
        browser.close()


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit(__doc__)
    main(sys.argv[1])
