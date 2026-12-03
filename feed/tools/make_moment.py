#!/usr/bin/env python3
"""Turn any short video into a cube "moment" (mjpeg-concat + moment.json).

  python3 tools/make_moment.py clip.mp4 moments/rain --id rain --title "Rain" --seconds 12 [--audio clip.ogg]

Why this format: the player decodes frames with Go's image/jpeg on a 1 GHz Cortex-A8. A 600x600 frame
takes about 160 ms, so frames are 300x300 (pixel-doubled to fill the visible square) at 8 fps, stored as
complete baseline JPEGs back to back. frame_bytes[] lets the player seek without parsing.
Needs ffmpeg on PATH.
"""
import argparse, hashlib, io, json, os, subprocess, tempfile, glob
from PIL import Image

ap = argparse.ArgumentParser()
ap.add_argument("video"); ap.add_argument("outdir")
ap.add_argument("--id", required=True); ap.add_argument("--title", default="")
ap.add_argument("--seconds", type=float, default=12.0, help="loop length taken from the start of the clip")
ap.add_argument("--fps", type=int, default=8); ap.add_argument("--size", type=int, default=300)
ap.add_argument("--quality", type=int, default=80); ap.add_argument("--version", default="v1")
ap.add_argument("--audio", help="optional audio file; re-encoded to 44.1 kHz stereo Vorbis")
a = ap.parse_args()
os.makedirs(a.outdir, exist_ok=True)

with tempfile.TemporaryDirectory() as td:
    vf = f"fps={a.fps},scale={a.size}:{a.size}:force_original_aspect_ratio=increase,crop={a.size}:{a.size}"
    subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-t", str(a.seconds), "-i", a.video, "-vf", vf,
                    os.path.join(td, "f%05d.png")], check=True)
    frames, sizes = [], []
    for p in sorted(glob.glob(os.path.join(td, "f*.png"))):
        b = io.BytesIO()
        Image.open(p).convert("RGB").save(b, "JPEG", quality=a.quality, progressive=False, optimize=True)
        frames.append(b.getvalue()); sizes.append(len(frames[-1]))

vname = f"{a.id}-{a.version}.mjpg"
blob = b"".join(frames)
open(os.path.join(a.outdir, vname), "wb").write(blob)
meta = {"id": a.id, "title": a.title or a.id,
        "video": {"file": vname, "format": "mjpeg-concat", "width": a.size, "height": a.size, "scale": 600 // a.size,
                  "x": 100, "y": 0, "fps": a.fps, "frames": len(frames), "loop": True, "frame_bytes": sizes,
                  "sha256": hashlib.sha256(blob).hexdigest()}}
if a.audio:
    aname = f"{a.id}-{a.version}.ogg"
    apath = os.path.join(a.outdir, aname)
    # 44.1 kHz is not optional: the cube's AudioFlinger rejects anything above 2x its 44.1 kHz output.
    subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-i", a.audio, "-ac", "2", "-ar", "44100",
                    "-c:a", "libvorbis", "-q:a", "4", apath], check=True)
    dur = float(subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", apath],
                               capture_output=True, text=True, check=True).stdout)
    meta["audio"] = {"file": aname, "seconds": round(dur, 1), "sha256": hashlib.sha256(open(apath, "rb").read()).hexdigest()}
json.dump(meta, open(os.path.join(a.outdir, "moment.json"), "w"))
print(f"{len(frames)} frames, {len(blob)//1024} KB -> {a.outdir}")
