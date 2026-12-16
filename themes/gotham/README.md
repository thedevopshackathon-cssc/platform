# Gotham theme pack (edition 1)

Operation Gotham is a dark base with one signal-yellow accent. All artwork is original: there is no bat
emblem and no character art. Batman, Gotham and related names belong to Warner Bros. and DC, so keep
visible branding generic and check with your faculty before wide publicity or commercial sponsorship.

## What is in this folder

- `theme.yaml`: tokens, effect switches, vocabulary and every line of public copy.
- `assets/logo.webp`, `assets/mark.webp`, `assets/favicon.png`: the owner-supplied logo (yellow mark, white name).
- `assets/mesh.svg`: the hidden pattern revealed by the cursor.
- `assets/waiting.webp`: the not-released and frozen illustration.
- `assets/social.png`: the 1200 by 630 share card.
- `assets/fonts/`: self-hosted fonts, all SIL Open Font License: Archivo (display), Schibsted Grotesk (body text),
  Martian Mono (description, numbers, code and terminal).

## How to edit

1. Colours and fonts: change the values under `tokens`. Text colours must keep a 4.5:1 contrast ratio
   against `bg`; `pnpm test` fails if they do not.
2. Story: change `vocab`. Challenge files and copy refer to `{{vocab.city}}` and friends, so one edit
   re-skins everything that uses them.
3. Effects: turn any of `effects` off. Visitors who ask their device to reduce motion never see motion
   effects, whatever is set here.
4. To start a new theme, copy `themes/_template`, rename it, and set `theme:` in `config/event.yaml`.
