# Theme template

A complete, working, neutral light theme. Copy this folder to start a new edition.

1. `Copy-Item themes/_template themes/my-theme -Recurse` (or `cp -r` on macOS and Linux).
2. Set `theme: my-theme` in `config/event.yaml`.
3. Edit `theme.yaml`: colours and fonts under `tokens`, story words under `vocab`, and all public text
   under `copy`. Every key must stay present. The loader tells you which one is missing.
4. Replace `assets/emblem.svg`, `assets/favicon.svg` and `assets/social.png` (1200 by 630) with original
   artwork. Never use another organisation's logo or characters.
5. Put self-hosted `.woff2` fonts in `assets/fonts/` and list them under `fonts` in `theme.yaml`.
6. Run `pnpm check`. It fails if text contrast drops below 4.5:1 or a file is missing.

The tests load every folder in `themes/`, so a broken theme fails CI.
