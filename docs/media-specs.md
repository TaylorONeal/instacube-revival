# Media specs for the Instacube / Hashtag Cube

What the cube (A13, Android 4.0.4 userland, the reference player) can actually play, and how to encode it.

## Slides (images)

| | Spec | Why |
|---|---|---|
| Size | **800x600** exactly | full framebuffer; anything else is letterboxed |
| Visible part | centered 600x600 (x 100..699), rounded corners | the bezel, see [hardware.md](hardware.md) |
| Format | **baseline** JPEG, quality 80 to 88 | Go's decoder handles progressive too, but baseline is faster on the A8 |
| File size | 50 to 250 KB | smaller files decode faster on the single A8 core and use less of `/cache` |
| Color | sRGB, no ICC tricks, no alpha | |
| Metadata | strip it (`tools/prep_photos.py` does) | EXIF can hold GPS location |
| Photos | fit the whole photo inside 600x600, fill the rest with a blurred copy (render.py does this) | never crop faces, never show black bars |

## Music

| | Spec | Why |
|---|---|---|
| Container / codec | **Ogg Vorbis** (`.ogg`) | `stagefright` plays it natively; MP3 and AAC also work |
| Sample rate | **44.1 kHz** (48 kHz also OK) | **anything above 88.2 kHz is rejected** by AudioFlinger ("Sample rate out of range", status -22) and the track exits instantly with no sound |
| Channels | mono or stereo | there's one small speaker |
| Loudness | about -18 LUFS integrated, -2 dBTP | the speaker distorts early |
| EQ | high-pass around 160 Hz | the speaker can't reproduce bass; removing it buys headroom |
| Bitrate | Vorbis `-q:a 4` (about 128 kbps) | plenty for this speaker |

```bash
# any file -> cube-ready track
ffmpeg -i in.wav -ac 1 -af "highpass=f=160,loudnorm=I=-18:TP=-2:LRA=11" -ar 44100 -c:a libvorbis -q:a 4 out.ogg
```

> [!WARNING]
> ffmpeg's `loudnorm` filter **upsamples to 192 kHz internally** and keeps that rate unless you add
> `-ar 44100` after it. That exact mistake made every track on our cube silent. Always set `-ar 44100` last.
> If your ffmpeg has no libvorbis, `-c:a vorbis -strict -2` (the native encoder) works too.

Check a file: `ffprobe -v error -show_entries stream=sample_rate,channels -of csv=p=0 out.ogg` should print
`44100,1` or `44100,2`.

Playlist entries need `file`, `title`, `seconds` and `sha256`; `audio/arrange.py` writes a correct
`playlist.json`. Only publish music you have the rights to: public-domain melodies with your own
arrangement, your own recordings, or openly licensed tracks. Keep commercial music you own off a public feed.

## Video ("moments")

The A13 has a hardware video decoder, but nothing in the reference player uses it, and the Android
stack that would is broken on most units. So moments use a format the CPU can handle:

| | Spec | Why |
|---|---|---|
| Format | `mjpeg-concat`: complete baseline JPEG frames back to back in one file | trivial to seek and decode with no codec library |
| Frame size | **300x300**, shown pixel-doubled to 600x600 at x=100 | a 600x600 frame takes about 160 ms to decode in Go on the A13; 300x300 is a quarter of the pixels |
| Frame rate | **8 fps** | leaves CPU for the crossfade and audio |
| Length | short loop, e.g. 12 s (96 frames) repeated | about 2.6 MB for 96 frames at quality 80 |
| Audio | separate Ogg Vorbis, **44.1 kHz**, fades baked in | same rule as music |
| Names | versioned (`fireplace-v2.mjpg`) | the cube caches moment files forever |

```bash
cd feed && python3 tools/make_moment.py clip.mp4 moments/rain --id rain --title "Rain" --seconds 12 --audio rain.wav
```

Then reference it from your theme's `moments` (see [themes.md](themes.md)). Remember that the reference
player doesn't play moments yet; this is the agreed format for when it does.

If you go with Option B (Linux), you can use proper video instead: H.264 at 600x600 through the `cedrus`
V4L2 decoder, or a small MJPEG at 25 fps decoded by `ffmpeg`/`mpv` straight to the framebuffer.

## Player binary

- `GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0`, static, stripped. About 6 MB including the CA bundle.
- Embeds a current Mozilla CA bundle (Android 4.0's trust store expired years ago, so TLS to modern
  hosts fails without it).
- Needs the system clock to be roughly right for TLS; that's why it syncs SNTP before the first fetch.
