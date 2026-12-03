# Contributing to Instacube / Hashtag Cube Revival

Pull requests welcome, especially:

- hardware facts from other board revisions (with how you measured them)
- a working Option B device tree
- moments playback in the player
- new card kinds and themes (generated or properly licensed art only)
- history corrections, with a source

Ground rules:

- **No personal data in PRs.** No real photos of people, no Wi-Fi names, feed URLs, tokens, home paths or
  serial numbers. Use the generated samples or `example.com`.
- **No Instagram integration.** This project exists to make the hardware useful without it.
- Only public-domain or properly licensed music, lyrics, fonts and art.
- `cd player && make test` and `cd feed && ./preview.sh` should pass. CI runs both plus gitleaks.
