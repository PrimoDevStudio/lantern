# Changelog

## 1.1.1 - 2026-12-07

- Mobile app: a server address typed without `http://` or `https://` tries https first. Behind a proxy that redirects plain http, the profile list loaded but signing in failed
- Mobile app: the series title lines up with the rest of the page, and episodes no longer carry an empty circle each. Watched episodes get a tick; long-press an episode to mark it watched or not
- Mobile app builds with Dart 3.13 and on Windows

## 1.1.0 - 2026-12-07

- New web app layout: a side rail on desktop and a bottom bar on phones, a resume card, a Keep watching row, and each series as one swipeable row of episodes with a season menu
- New pages for Continue watching, and every list (films, series, search) uses the same wide cards with quality, progress and play on hover
- Optional posters, backdrops, descriptions and episode names from TMDB. Set `LANTERN_TMDB_TOKEN`; a match needs the same title and a year within one, and a `poster.jpg` or `fanart.jpg` next to your files always wins. "Fetch artwork again" in Settings redoes the lookups
- Films show a direct link to the original file, for VLC, mpv or anything that takes a link
- New colours and type across the web app and the mobile app's theme, and a new logo
- The sample library no longer draws titles on the video itself

## 1.0.1 - 2026-12-07

- Converted and repackaged streams now always carry AAC sound. MP3, Opus and FLAC were copied into the stream before, and some browsers refused to play it; files like old AVIs with MP3 audio now play.
- The web player uses hls.js wherever the browser supports it and keeps native HLS for iPhone Safari. Chrome's newer built-in HLS rejected some converted streams.
- Series without a poster.jpg get a still from their first episode as the poster, as films already did, instead of a blank tile.

## 1.0.0 - 2026-12-06

First release.

- Folder scanning for films and series, with artwork, thumbnails and external subtitles
- Direct play, remux and transcode chosen per device, with GPU encoder detection
- HLS sessions that start at any position and stop when idle
- Profiles with PINs, per-profile progress and language preferences
- Home with continue watching, next episodes and new seasons
- Web app with a custom player, keyboard shortcuts and session recovery
- Flutter app for Android and iOS with network discovery
- Sample library generator for trying it out
- Railway config and a public demo mode: generated sample library, open profiles, nightly reset
