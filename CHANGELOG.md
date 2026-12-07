# Changelog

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
