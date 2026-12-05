# Lantern app

Flutter client for Lantern servers, for Android and iOS phones and tablets.

- Finds servers on the local network (mDNS, `_lantern._tcp`), or connects to any address
- Profiles with PINs, the same as the web app
- Home with continue watching and next episodes, series and films, search
- Native players (ExoPlayer, AVPlayer) with HLS when the server converts, subtitles and audio track choice
- Resume position synced with the server, so you can stop on the TV and carry on on your phone
- Restarts playback cleanly when the app comes back from the background

## Run

```bash
flutter pub get
flutter run
```

On first launch, pick your server from the list or type its address, for example `192.168.1.20:8420`.

## Test

```bash
flutter analyze
flutter test
```
