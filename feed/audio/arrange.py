#!/usr/bin/env python3
"""Original arrangements of public-domain Christmas tunes, rendered for the cube's small speaker.

Melodies are traditional (public domain). Arrangements are ours. Rendered with FluidSynth and the
FluidR3_GM soundfont (MIT license). Output: normalized mono Ogg Vorbis plus playlist.json.

Usage: python3 arrange.py [outdir]
Needs: pip install mido; apt install fluidsynth fluid-soundfont-gm ffmpeg
"""
import json, os, subprocess, sys, tempfile
import mido

SF2 = "/usr/share/sounds/sf2/FluidR3_GM.sf2"
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(os.path.abspath(__file__)), "tracks")

NOTE = {"C": 0, "C#": 1, "D": 2, "D#": 3, "E": 4, "F": 5, "F#": 6, "G": 7, "G#": 8, "A": 9, "A#": 10, "B": 11}
def pitch(n):  # "C5" -> 72
    name, octv = n[:-1], int(n[-1])
    return 12 * (octv + 1) + NOTE[name]

CHORDS = {  # root pitch class + intervals
    "C": (0, [0, 4, 7]), "F": (5, [0, 4, 7]), "G": (7, [0, 4, 7]), "G7": (7, [0, 4, 7, 10]),
    "D7": (2, [0, 4, 7, 10]), "E7": (4, [0, 4, 7, 10]), "Am": (9, [0, 3, 7]), "Dm": (2, [0, 3, 7]),
    "Gm": (7, [0, 3, 7]), "Eb": (3, [0, 4, 7]), "D": (2, [0, 4, 7]), "Cm": (0, [0, 3, 7]), "Bb": (10, [0, 4, 7]),
}

def mel(s):
    """'E5 E5 E5:2 | ...' -> [(pitch, beats)]. Bars are only for readability."""
    out = []
    for tok in s.replace("|", " ").split():
        n, _, d = tok.partition(":")
        out.append((None if n == "r" else pitch(n), float(d) if d else 1.0))
    return out

def chords(s):
    out = []
    for tok in s.replace("|", " ").split():
        c, _, d = tok.partition(":")
        out.append((c, float(d)))
    return out

# Each tune: meter (beats per bar), pickup beats, melody, chords (chords start after the pickup).
TUNES = {
    "jingle-bells": dict(
        title="Jingle Bells", year="1857, James Lord Pierpont", bpb=4, pickup=0,
        melody=mel("""G4 E5 D5 C5 | G4:3 G4:0.5 G4:0.5 | G4 E5 D5 C5 | A4:4 |
                      A4 F5 E5 D5 | B4:4 | G5 G5 F5 D5 | E5:4 |
                      G4 E5 D5 C5 | G4:3 G4:0.5 G4:0.5 | G4 E5 D5 C5 | A4:3 A4 |
                      A4 F5 E5 D5 | G5 G5 G5 G5 | A5 G5 F5 D5 | C5:2 r:2 |
                      E5 E5 E5:2 | E5 E5 E5:2 | E5 G5 C5:1.5 D5:0.5 | E5:4 |
                      F5 F5 F5:1.5 F5:0.5 | F5 E5 E5 E5:0.5 E5:0.5 | E5 D5 D5 E5 | D5:2 G5:2 |
                      E5 E5 E5:2 | E5 E5 E5:2 | E5 G5 C5:1.5 D5:0.5 | E5:4 |
                      F5 F5 F5 F5 | F5 E5 E5 E5:0.5 E5:0.5 | G5 G5 F5 D5 | C5:4"""),
        chords=chords("""C:4 C:4 C:4 F:4 F:4 G:4 G7:4 C:4 C:4 C:4 C:4 F:4 F:4 G7:4 G7:4 C:4
                         C:4 C:4 C:4 C:4 F:4 C:4 D7:4 G7:4 C:4 C:4 C:4 C:4 F:4 C:4 G7:4 C:4""")),
    "o-christmas-tree": dict(
        title="O Christmas Tree", year="traditional German", bpb=3, pickup=1,
        melody=mel("""G4 | C5:0.75 C5:0.25 C5 D5 | E5:0.75 E5:0.25 E5:1.5 E5:0.5 | D5 E5 F5:0.5 B4:0.5 | D5 C5 G4 |
                      C5:0.75 C5:0.25 C5 D5 | E5:0.75 E5:0.25 E5:1.5 E5:0.5 | D5 E5 F5:0.5 B4:0.5 | D5 C5:2"""),
        chords=chords("C:3 C:3 G7:3 G7:1 C:2 C:3 C:3 G7:3 G7:1 C:2")),
    "carol-of-the-bells": dict(
        title="Carol of the Bells (Shchedryk)", year="1916, Mykola Leontovych", bpb=3, pickup=0,
        melody=mel(" | ".join(["A#4 A4:0.5 A#4:0.5 G4"] * 16)),
        counter=mel("r:12 D5:3 C5:3 A#4:3 A4:3 D5:3 C5:3 A#4:3 A4:3 G4:9 r:3"),
        chords=chords("Gm:3 Gm:3 Gm:3 Gm:3 Gm:3 F:3 Eb:3 D:3 Gm:3 F:3 Eb:3 D:3 Gm:3 Gm:3 Gm:3 Gm:3")),
    "deck-the-halls": dict(
        title="Deck the Halls", year="traditional Welsh", bpb=4, pickup=0,
        melody=mel("""G5:1.5 F5:0.5 E5 D5 | C5 D5 E5 C5 | D5:0.5 E5:0.5 F5:0.5 D5:0.5 E5:1.5 D5:0.5 | C5 B4 C5:2 |
                      G5:1.5 F5:0.5 E5 D5 | C5 D5 E5 C5 | D5:0.5 E5:0.5 F5:0.5 D5:0.5 E5:1.5 D5:0.5 | C5 B4 C5:2 |
                      D5:1.5 E5:0.5 F5 D5 | E5:1.5 F5:0.5 G5 D5 | E5:0.5 F#5:0.5 G5 A5:0.5 B5:0.5 C6 | B5 A5 G5:2 |
                      G5:1.5 F5:0.5 E5 D5 | C5 D5 E5 C5 | A5:0.5 A5:0.5 A5:0.5 A5:0.5 G5:1.5 F5:0.5 | E5 D5 C5:2"""),
        chords=chords("""C:4 C:4 G7:2 C:2 C:1 G7:1 C:2
                         C:4 C:4 G7:2 C:2 C:1 G7:1 C:2
                         G7:4 C:2 G:2 D7:2 G:2 G:1 D7:1 G:2
                         C:4 C:4 F:2 C:2 C:1 G7:1 C:2""")),
    "we-wish-you": dict(
        title="We Wish You a Merry Christmas", year="traditional English", bpb=3, pickup=1,
        melody=mel("""G4 | C5 C5:0.5 D5:0.5 C5:0.5 B4:0.5 | A4 A4 A4 | D5 D5:0.5 E5:0.5 D5:0.5 C5:0.5 | B4 G4 G4 |
                      E5 E5:0.5 F5:0.5 E5:0.5 D5:0.5 | C5 A4 G4:0.5 G4:0.5 | A4 D5 B4 | C5:2"""),
        chords=chords("C:3 F:3 D7:3 G:3 E7:3 Am:3 F:1 G7:2 C:2")),
    "auld-lang-syne": dict(
        title="Auld Lang Syne", year="traditional Scottish", bpb=4, pickup=1,
        melody=mel("""G4 | C5:1.5 C5:0.5 C5 E5 | D5:1.5 C5:0.5 D5 E5 | C5:1.5 C5:0.5 E5 G5 | A5:3 A5 |
                      G5:1.5 E5:0.5 E5 C5 | D5:1.5 C5:0.5 D5 E5:0.5 D5:0.5 | C5:1.5 A4:0.5 A4 G4 | C5:3 A5 |
                      G5:1.5 E5:0.5 E5 C5 | D5:1.5 C5:0.5 D5 A5 | G5:1.5 E5:0.5 E5 G5 | A5:3 C6 |
                      G5:1.5 E5:0.5 E5 C5 | D5:1.5 C5:0.5 D5 E5:0.5 D5:0.5 | C5:1.5 A4:0.5 A4 G4 | C5:3"""),
        chords=chords("""C:4 G7:4 C:4 F:4 C:4 G7:4 F:3 G7:1 C:4
                         C:4 G7:3 F:1 C:4 F:4 C:4 G7:4 F:3 G7:1 C:3""")),
}

# Styles: GM programs. Melody octave shift, accompaniment kind, tempo.
STYLES = {
    "music-box": dict(label="Music Box", mel_prog=10, acc_prog=10, mel_oct=12, acc="block-high", bpm=84, vel=(88, 52)),
    "soft-piano": dict(label="Soft Piano", mel_prog=0, acc_prog=0, mel_oct=0, acc="broken", bpm=76, vel=(80, 48)),
    "harp-celesta": dict(label="Harp and Celesta", mel_prog=8, acc_prog=46, mel_oct=12, acc="arp", bpm=80, vel=(84, 58)),
    "vibes-guitar": dict(label="Vibraphone and Guitar", mel_prog=11, acc_prog=24, mel_oct=0, acc="broken", bpm=78, vel=(82, 56)),
    "flute-strings": dict(label="Flute and Strings", mel_prog=73, acc_prog=48, mel_oct=0, acc="pad", bpm=72, vel=(78, 50)),
}
CTR_PROG = {"music-box": 8, "soft-piano": 48, "harp-celesta": 10, "vibes-guitar": 73, "flute-strings": 46}

TPB = 480

def build(tune, style):
    mid = mido.MidiFile(ticks_per_beat=TPB)
    bpm = style["bpm"] * (0.85 if tune["bpb"] == 3 else 1.0) if False else style["bpm"]
    events = []  # (tick, kind, channel, data)
    def note(ch, start_beats, beats, p, v):
        s = int(start_beats * TPB); e = int((start_beats + beats) * TPB) - 10
        events.append((s, 1, ch, p, v)); events.append((e, 0, ch, p, 0))

    melody, chs, bpb, pickup = tune["melody"], tune["chords"], tune["bpb"], tune["pickup"]
    mel_len = sum(d for _, d in melody)
    intro = bpb * 2
    passes = 3 if mel_len < 40 else 2
    t = 0.0
    # intro: first chord, two bars, accompaniment only
    def accompany(start, chord_list, soft=1.0):
        pos = start
        for name, beats in chord_list:
            root, ivs = CHORDS[name]
            v = int(style["vel"][1] * soft)
            bass = 36 + root if root < 8 else 36 + root - 12 + 12  # C2..G2 range
            bass = 36 + root
            note(1, pos, min(beats, bpb), bass, v + 6)
            tones = [48 + root + i for i in ivs]
            if style["acc"] == "block-high":
                for b in range(int(beats)):
                    if b % bpb == 0:
                        for p in tones[:3]:
                            note(1, pos + b, 1.0, p + 24, v - 8)
            elif style["acc"] == "broken":
                seq = [tones[0], tones[2 % len(tones)], tones[1], tones[2 % len(tones)]]
                k = 0
                for half in range(int(beats * 2)):
                    note(1, pos + half * 0.5, 0.9, seq[k % 4] + 12, v - 4); k += 1
            elif style["acc"] == "pad":
                for p in tones[:3]:
                    note(1, pos, beats, p + 12, v - 10)
            elif style["acc"] == "arp":
                seq = tones[:3] + [tones[0] + 12]
                k = 0
                for half in range(int(beats * 2)):
                    note(1, pos + half * 0.5, 1.4, seq[k % 4] + 12, v - 6); k += 1
            pos += beats
        return pos

    first = tune["chords"][0][0]
    t = accompany(0, [(first, bpb), (first, bpb)], soft=0.8)
    for pas in range(passes):
        mstart = t
        # melody
        pos = mstart
        for i, (p, d) in enumerate(melody):
            if p is not None:
                shift = style["mel_oct"] + (12 if (pas == 1 and style["acc"] == "broken") else 0)
                v = style["vel"][0] - (6 if pas == 0 else 0)
                note(0, pos, d * 0.95, p + shift - (12 if p + shift > 96 else 0), v)
            pos += d
        accompany(mstart + pickup, chs, soft=1.0 if pas == 1 else 0.85)
        if tune.get("counter") and pas >= 1:
            cpos = mstart
            for p, d in tune["counter"]:
                if p is not None:
                    note(2, cpos, d * 0.98, p + 12, style["vel"][1] + 6)
                cpos += d
        t = mstart + mel_len
        if pickup and pas < passes - 1:
            t -= 0  # pickup of next pass sits in the final bar's rest
    # final chord, held
    root, ivs = CHORDS["C"]
    for p in [36, 48, 55, 60, 64]:
        note(1, t + (0 if pickup == 0 else 0), bpb * 2, p + (12 if style["acc"] == "block-high" else 0), style["vel"][1])
    total_beats = t + bpb * 2 + 2

    tr = mido.MidiTrack(); mid.tracks.append(tr)
    # gentle ritardando over the last 4 bars
    tempo_changes = [(0, bpm)]
    for k in range(4):
        tempo_changes.append((int((total_beats - bpb * (4 - k) - 2) * TPB), bpm * (1 - 0.05 * (k + 1))))
    msgs = [(0, mido.Message("program_change", channel=0, program=style["mel_prog"])),
            (0, mido.Message("program_change", channel=1, program=style["acc_prog"])),
            (0, mido.Message("program_change", channel=2, program=CTR_PROG.get(style.get("id", ""), 48))),
            (0, mido.Message("control_change", channel=2, control=91, value=90)),
            (0, mido.Message("control_change", channel=0, control=91, value=70)),
            (0, mido.Message("control_change", channel=1, control=91, value=80)),
            (0, mido.Message("control_change", channel=1, control=7, value=96))]
    for tick, b in tempo_changes:
        msgs.append((max(tick, 0), mido.MetaMessage("set_tempo", tempo=mido.bpm2tempo(b))))
    for s, on, ch, p, v in events:
        msgs.append((s, mido.Message("note_on", channel=ch, note=max(0, min(127, p)), velocity=v if on else 0)))
    msgs.sort(key=lambda x: (x[0], 0 if x[1].type in ("program_change", "control_change", "set_tempo") else 1))
    last = 0
    for tick, m in msgs:
        tr.append(m.copy(time=tick - last)); last = tick
    tr.append(mido.MetaMessage("end_of_track", time=TPB * 2))
    return mid

def render(mid, out_ogg):
    with tempfile.TemporaryDirectory() as td:
        mp, wav = os.path.join(td, "a.mid"), os.path.join(td, "a.wav")
        mid.save(mp)
        subprocess.run(["fluidsynth", "-ni", "-g", "0.7", "-r", "44100", "-R", "1", "-C", "0",
                        "-F", wav, SF2, mp], check=True, capture_output=True)
        # mono, gentle high-pass for a small speaker, loudness normalized, short fades
        subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-i", wav, "-ac", "1",
                        "-af", "highpass=f=160,loudnorm=I=-18:TP=-2:LRA=11,afade=t=in:d=0.5,silenceremove=stop_periods=-1:stop_duration=1.5:stop_threshold=-55dB",
                        "-ar", "44100", "-c:a", "libvorbis", "-q:a", "4", out_ogg], check=True)  # -ar 44100: loudnorm upsamples to 192k and the cube rejects that
    dur = float(subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", out_ogg],
                               capture_output=True, text=True, check=True).stdout.strip())
    return dur

def main():
    os.makedirs(OUT, exist_ok=True)
    playlist = []
    tunes, styles = list(TUNES), list(STYLES)
    order = [(tunes[i % len(tunes)], styles[(i + i // len(tunes)) % len(styles)]) for i in range(len(tunes) * len(styles))]
    for tid, sid in order:
        tune, style = TUNES[tid], dict(STYLES[sid], id=sid)
        fn = f"{tid}--{sid}.ogg"
        dur = render(build(tune, style), os.path.join(OUT, fn))
        playlist.append(dict(file=fn, title=f"{tune['title']} ({style['label']})", tune=tid, style=sid,
                             seconds=round(dur, 1), source=f"Traditional melody ({tune['year']}), public domain. Arrangement original.",
                             license="Public domain melody; arrangement from instacube-revival; rendered with FluidR3_GM (MIT)."))
        print(f"{fn}  {dur:5.1f}s")
    json.dump(dict(version=1, crossfade_seconds=2.0, gapless=True, tracks=playlist),
              open(os.path.join(OUT, "playlist.json"), "w"), indent=2)
    print("total", round(sum(t["seconds"] for t in playlist) / 60, 1), "min")

if __name__ == "__main__":
    main()
