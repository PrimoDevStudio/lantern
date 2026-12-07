<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo/logo-dark.svg">
    <img src="docs/logo/logo-light.svg" alt="Lantern" height="48">
  </picture>
</h1>

A small, self-hosted media server for your own films and series. It plays the original file whenever the device can, converts only when it has to, and comes with a web app and a Flutter app for phones.

One Go binary with the web app built in. About 20 MB of memory when idle on a 30-title library. MIT licensed.

![Home](docs/home.png)

<p>
  <img src="docs/app-home.png" alt="Mobile app home" width="250">
  <img src="docs/app-episodes.png" alt="Mobile app episode list" width="250">
  <img src="docs/series.png" alt="Series page" width="420">
</p>

## Why

Before writing it I went through what people say about Plex, Jellyfin and Emby on Reddit and forums. These came up over and over:

| Complaint | Lantern |
|---|---|
| Remote streaming moved behind a subscription | Watching away from home is free. Put it behind your own reverse proxy or Tailscale; there is no relay service and no account. |
| Home screens push recommendations, rentals and live TV ahead of your own files | Home is your library: what you are part-way through, the next episode, what was added. Nothing else. |
| Hardware transcoding needs a paid pass | GPU encoders (NVENC, Quick Sync, VA-API, VideoToolbox, AMF) are detected at start-up and used automatically, with a software fallback. |
| Continue watching misses things, or loses its place on a rewatch | Resume and next-episode rules are covered by tests: part-way items, the next unwatched episode, out-of-order viewing, rewatches carrying on in order, new seasons. |
| Subtitle and audio choices reset every time | Each profile remembers its subtitle and audio language. Forced subtitles appear on their own when they match your audio. |
| Clients vary wildly in features | One web app and one Flutter app, both talking to the same small API, with resume shared between them. |
| A busy server makes the whole UI hang | The Go server stays light. Conversions run in their own ffmpeg processes with a limit, and idle ones are stopped. |
| Dated, cluttered interfaces | A calm, artwork-led design that someone who has never used a media server can find their way around. |

## How playback is decided

For every play request the client says what it can decode. The server picks the cheapest way to get the file there:

| Mode | When | Cost |
|---|---|---|
| Direct | Container, video and audio all supported | None, the file is served with range requests |
| Remux | Video is fine but the container or audio is not (an MKV, AC-3 sound in a browser) | Tiny: video is copied into HLS, audio converted if needed |
| Transcode | The device cannot decode the video (HEVC in Chrome, 10-bit H.264, HDR on an SDR screen) or it needs a lower bitrate | Real work, done on the GPU when there is one |

The player shows which one is happening and why, for example "Original picture, AC-3 audio converted on the fly". The decision is a pure function in [`internal/playback`](internal/playback/decide.go) with table tests.

Seeking in a converted stream works like this: each session starts at an offset. Jumps inside what has already been produced seek locally; jumps further ahead start a new session at that point. Copying video can only start on a keyframe, so the server finds the keyframe with ffprobe and tells the client the real start. Subtitles are shifted to match.

## Features

- Scans folders for films and series. It understands `S01E02`, `1x02`, `Season 1/03 Title`, years in names and folders, release-name noise, and double episodes
- Picks up `poster.jpg` and `fanart.jpg` next to your files, and takes a still from every file for episode thumbnails
- Optional posters, backdrops, descriptions and episode names from TMDB with your own free API token. A title is only used when the name and year match, and your own artwork always wins
- Each series is one swipeable row with a season menu; films, series and anything in progress each have their own page
- Every film has a direct link to the original file, for VLC, mpv or any player that takes a link
- Embedded text subtitles and `.srt`/`.vtt` files next to the video, converted to WebVTT
- Multiple audio tracks, chosen per profile language
- Profiles with optional PINs; progress per profile
- Web player with keyboard shortcuts, picture in picture, media keys, next-episode countdown and recovery when a sleeping tab lost its session
- The mobile app finds the server on your network by itself (mDNS)
- Rescans every 15 minutes and only re-reads files that changed; files on a drive that is unplugged keep their progress and come back with it

## Quick start

With Docker (ffmpeg included):

```bash
git clone https://github.com/primodevstudio/lantern.git
cd lantern
# edit the media path in compose.yaml
docker compose up -d
```

Open http://localhost:8420 and create your profile.

From source (Go 1.26+, Node 20+, ffmpeg):

```bash
make demo
```

That generates a small sample library (abstract colour clips, a few formats on purpose so you can see all three playback modes), builds Lantern and serves it at http://localhost:8420.

Your own library:

```bash
make build
LANTERN_LIBRARY=/media/films,/media/series ./bin/lantern serve
```

## Configuration

Everything is set through environment variables; see [.env.example](.env.example).

| Variable | Default | Purpose |
|---|---|---|
| `LANTERN_LIBRARY` | | Folders to scan, comma separated. Required. |
| `LANTERN_ADDR` | `:8420` | Listen address. When unset, `PORT` is used if set (as on Railway) |
| `LANTERN_DATA` | `./data` | Database, artwork and conversion cache |
| `LANTERN_NAME` | computer name | Shown in the apps |
| `LANTERN_ENCODER` | `auto` | `auto`, `software`, or an encoder such as `h264_nvenc` |
| `LANTERN_MAX_TRANSCODES` | `2` | Conversions allowed at once |
| `LANTERN_SCAN_MINUTES` | `15` | How often to look for new files |
| `LANTERN_DISCOVERY` | `1` | Announce on the local network for the app |
| `LANTERN_TMDB_TOKEN` | | TMDB API read access token. Turns on posters, backdrops, descriptions and episode names from TMDB |
| `LANTERN_LANGUAGE` | `en-US` | Language for those descriptions |

### Watching away from home

Put Lantern behind a reverse proxy with HTTPS (Caddy, nginx, Traefik) or use Tailscale. Every request after picking a profile needs a session, and profiles can have PINs; for anything exposed to the internet, also add authentication at the proxy. Each profile can set a lower quality for slow connections.

## Deploying on Railway

The service builds from the `Dockerfile`; set the health check path to `/healthz`. Lantern is meant to sit next to your media, so a cloud deploy mostly makes sense as a demo:

1. New service from this repo, with a volume mounted at `/data` and `RAILWAY_RUN_UID=0` (Railway volumes are owned by root and the image runs as an unprivileged user).
2. Set `LANTERN_DEMO=1`.

In demo mode Lantern generates the sample library into the volume on first start (a few minutes, in the background; the server is up straight away), creates two profiles without PINs, and stops anyone adding PINs or removing profiles so the demo stays open for the next visitor. Watch history and profiles reset on every start and at 03:00 UTC, and only one video is converted at a time.

## Layout

```
cmd/lantern          serve, demo
internal/library     file name parsing, ffprobe
internal/scanner     folder scanning, artwork, thumbnails
internal/store       SQLite (pure Go): library, profiles, progress, up next
internal/playback    direct / remux / transcode decision
internal/transcode   GPU encoder detection, ffmpeg HLS sessions, idle cleanup
internal/subtitles   WebVTT conversion and shifting
internal/server      HTTP API, media, artwork
dashboard/           Nuxt web app, built into web/dist and embedded
app/                 Flutter app for Android and iOS
```

## Development

```bash
make test                       # Go tests (the server tests use ffmpeg)
cd dashboard && npm run dev     # web app against a server on :8420
cd app && flutter run           # mobile app
```

## Roadmap

- TV layout for the Flutter app (Android TV, Apple TV)
- Picture in picture and lock-screen controls in the mobile app
- Burning in image-based subtitles (PGS, VobSub)
- Offline downloads in the app

## Credits

With `LANTERN_TMDB_TOKEN` set, artwork and descriptions come from [TMDB](https://www.themoviedb.org/). This product uses the TMDB API but is not endorsed or certified by TMDB.

## Licence

MIT. See [LICENSE](LICENSE). Manrope is used under the SIL Open Font License.
