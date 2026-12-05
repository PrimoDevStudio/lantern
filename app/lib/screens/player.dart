import 'dart:async';

import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';
import 'package:video_player/video_player.dart';

import '../api.dart';
import '../scope.dart';
import '../theme.dart';
import 'series.dart';

class PlayerScreen extends StatefulWidget {
  const PlayerScreen({super.key, required this.itemId, this.fromStart = false});
  final int itemId;
  final bool fromStart;
  @override
  State<PlayerScreen> createState() => _PlayerScreenState();
}

class _PlayerScreenState extends State<PlayerScreen> with WidgetsBindingObserver {
  late Api _api;
  late int _itemId;
  Item? _item;
  PlayInfo? _play;
  VideoPlayerController? _video;
  List<Item> _season = [];
  String? _error;
  String? _subtitle;
  bool _controls = true;
  bool _fullscreen = false;
  double? _dragAt;
  Timer? _hide;
  Timer? _save;
  double _lastSaved = -1;

  double get _position => (_play?.offset ?? 0) + (_video?.value.position.inMilliseconds ?? 0) / 1000;
  double get _total => _play?.duration ?? _item?.duration ?? 0;

  @override
  void initState() {
    super.initState();
    _itemId = widget.itemId;
    WidgetsBinding.instance.addObserver(this);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _api = ApiScope.read(context);
      _open(widget.fromStart ? 0 : null);
    });
    _save = Timer.periodic(const Duration(seconds: 10), (_) => _report());
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _report(force: true);
    _stopSession();
    _video?.dispose();
    _hide?.cancel();
    _save?.cancel();
    SystemChrome.setPreferredOrientations([]);
    SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    super.dispose();
  }

  // When the app comes back from the background the server may have stopped
  // an idle conversion; start again where we were rather than showing an
  // error.
  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.paused) {
      _report(force: true);
    } else if (state == AppLifecycleState.resumed && _play?.session != null) {
      http.get(Uri.parse(_api.url('/hls/${_play!.session}/index.m3u8')), headers: _api.headers).then((r) {
        if (r.statusCode == 404 && mounted) _start(_position, _play?.audioIndex);
      });
    }
  }

  Future<void> _open(double? offset) async {
    try {
      final it = Item.fromJson(await _api.get('/api/items/$_itemId'));
      setState(() => _item = it);
      if (it.seriesId != null) {
        final r = await _api.get('/api/series/${it.seriesId}');
        setState(() => _season = [for (final e in r['episodes']) Item.fromJson(e)].where((e) => e.season == it.season).toList());
      }
      await _start(offset, null);
    } catch (e) {
      setState(() => _error = e.toString());
    }
  }

  Future<void> _start(double? offset, int? audioIndex) async {
    setState(() => _error = null);
    try {
      final body = <String, dynamic>{'caps': _api.caps};
      if (offset != null) body['offset'] = offset;
      if (audioIndex != null) body['audioIndex'] = audioIndex;
      if (_play?.session != null) body['replace'] = _play!.session;
      final p = PlayInfo.fromJson(await _api.post('/api/items/$_itemId/play', body));
      final old = _video;
      final c = VideoPlayerController.networkUrl(
        Uri.parse(_api.url(p.url)),
        httpHeaders: {'Authorization': 'Bearer ${_api.token}'},
        formatHint: p.mode == 'direct' ? null : VideoFormat.hls,
      );
      await c.initialize();
      if (p.start > 0) await c.seekTo(Duration(milliseconds: (p.start * 1000).round()));
      c.addListener(_onTick);
      setState(() {
        _play = p;
        _video = c;
      });
      await old?.dispose();
      if (_subtitle == null) _pickSubtitle(p);
      await _loadSubtitle();
      await c.play();
      _poke();
    } catch (e) {
      setState(() => _error = e is ApiException ? e.message : 'This video could not be played.');
    }
  }

  void _pickSubtitle(PlayInfo p) {
    final prefs = _api.me?.prefs ?? {};
    final on = prefs['subtitlesOn'] == true;
    final lang = (prefs['subtitleLang'] ?? 'en') as String;
    final match = p.subtitles.where((s) => !s.forced && s.language.startsWith(lang)).firstOrNull;
    final forced = p.subtitles.where((s) => s.forced).firstOrNull;
    _subtitle = on ? (match ?? forced)?.id ?? '' : forced?.id ?? '';
  }

  Future<void> _loadSubtitle() async {
    final c = _video;
    final track = _play?.subtitles.where((s) => s.id == _subtitle).firstOrNull;
    if (c == null) return;
    if (track == null) {
      await c.setClosedCaptionFile(null);
      return;
    }
    final res = await http.get(Uri.parse(_api.url(track.url)), headers: _api.headers);
    if (res.statusCode == 200) await c.setClosedCaptionFile(Future.value(WebVTTCaptionFile(res.body)));
  }

  void _onTick() {
    final v = _video?.value;
    if (v == null) return;
    if (v.isCompleted && _play?.next != null) {
      _video!.removeListener(_onTick);
      _goNext();
      return;
    }
    if (mounted) setState(() {});
  }

  Future<void> _report({bool force = false}) async {
    if (_item == null || _play == null) return;
    final pos = _position;
    if (pos <= 0 || (!force && (pos - _lastSaved).abs() < 5)) return;
    _lastSaved = pos;
    try {
      await _api.post('/api/items/$_itemId/progress', {'position': pos, 'duration': _total});
    } catch (_) {}
  }

  void _stopSession() {
    final s = _play?.session;
    if (s != null) _api.delete('/api/sessions/$s').catchError((_) {});
  }

  Future<void> _seek(double target) async {
    final p = _play, c = _video;
    if (p == null || c == null) return;
    target = target.clamp(0, _total - 1);
    if (p.mode == 'direct') {
      await c.seekTo(Duration(milliseconds: (target * 1000).round()));
      return;
    }
    final rel = target - p.offset;
    final available = c.value.duration.inMilliseconds / 1000;
    if (rel >= 0 && rel < available - 2) {
      await c.seekTo(Duration(milliseconds: (rel * 1000).round()));
    } else {
      await _start(target, p.audioIndex);
    }
  }

  Future<void> _goNext() async {
    final n = _play?.next;
    if (n == null) return;
    await _report(force: true);
    _stopSession();
    final old = _video;
    setState(() {
      _itemId = n.id;
      _play = null;
      _video = null;
      _subtitle = null;
    });
    await old?.dispose();
    await _open(null);
  }

  Future<void> _switchTo(Item e) async {
    if (e.id == _itemId) return;
    await _report(force: true);
    _stopSession();
    final old = _video;
    setState(() {
      _itemId = e.id;
      _play = null;
      _video = null;
    });
    await old?.dispose();
    await _open(null);
  }

  void _poke() {
    setState(() => _controls = true);
    _hide?.cancel();
    _hide = Timer(const Duration(seconds: 3), () {
      if (mounted && (_video?.value.isPlaying ?? false) && _dragAt == null) setState(() => _controls = false);
    });
  }

  void _toggleFullscreen() {
    setState(() => _fullscreen = !_fullscreen);
    if (_fullscreen) {
      SystemChrome.setPreferredOrientations([DeviceOrientation.landscapeLeft, DeviceOrientation.landscapeRight]);
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
    } else {
      SystemChrome.setPreferredOrientations([]);
      SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
    }
  }

  Future<void> _chooseSubtitles() async {
    final p = _play;
    if (p == null) return;
    final picked = await showModalBottomSheet<String>(
      context: context,
      backgroundColor: Palette.raise,
      builder: (_) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          children: [
            const ListTile(
              title: Text('Subtitles', style: TextStyle(fontWeight: FontWeight.w700)),
            ),
            _option('Off', '', _subtitle ?? ''),
            for (final s in p.subtitles) _option(s.label, s.id, _subtitle ?? ''),
            if (p.subtitles.isEmpty)
              const ListTile(
                title: Text('No subtitles in this file', style: TextStyle(color: Palette.muted)),
              ),
          ],
        ),
      ),
    );
    if (picked == null) return;
    setState(() => _subtitle = picked);
    await _loadSubtitle();
    final prefs = Map<String, dynamic>.from(_api.me?.prefs ?? {});
    prefs['subtitlesOn'] = picked.isNotEmpty;
    final t = p.subtitles.where((s) => s.id == picked).firstOrNull;
    if (t != null) prefs['subtitleLang'] = t.language.length > 2 ? t.language.substring(0, 2) : t.language;
    try {
      _api.me = Profile.fromJson(await _api.put('/api/me/prefs', prefs));
    } catch (_) {
      // Not worth interrupting playback for.
    }
  }

  Future<void> _chooseAudio() async {
    final p = _play;
    if (p == null || p.audio.length < 2) return;
    final picked = await showModalBottomSheet<String>(
      context: context,
      backgroundColor: Palette.raise,
      builder: (_) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          children: [
            const ListTile(
              title: Text('Audio', style: TextStyle(fontWeight: FontWeight.w700)),
            ),
            for (final a in p.audio) _option(a.label, '${a.index}', '${p.audioIndex}'),
          ],
        ),
      ),
    );
    if (picked != null && int.parse(picked) != p.audioIndex) await _start(_position, int.parse(picked));
  }

  Widget _option(String label, String value, String current) => ListTile(
    title: Text(
      label,
      style: TextStyle(fontWeight: value == current ? FontWeight.w700 : FontWeight.w500, color: value == current ? Palette.accent : Palette.ink),
    ),
    trailing: value == current ? const Icon(Icons.check, color: Palette.accent) : null,
    onTap: () => Navigator.pop(context, value),
  );

  String _audioLabel() {
    final p = _play;
    if (p == null || p.audio.isEmpty) return 'Audio';
    final a = p.audio.where((x) => x.index == p.audioIndex).firstOrNull ?? p.audio.first;
    return 'Audio: ${a.codec.toUpperCase()}';
  }

  String _subtitleLabel() {
    final t = _play?.subtitles.where((s) => s.id == _subtitle).firstOrNull;
    return t == null ? 'Subtitles: Off' : 'Subtitles: ${t.language.substring(0, t.language.length.clamp(0, 2)).toUpperCase()}';
  }

  Widget _videoArea() {
    final c = _video;
    final playing = c?.value.isPlaying ?? false;
    final at = _dragAt ?? _position;
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: _poke,
      onDoubleTapDown: (d) {
        final w = context.size?.width ?? 400;
        _seek(_position + (d.localPosition.dx < w / 2 ? -10 : 10));
      },
      child: Container(
        color: const Color(0xFF0B0B0A),
        child: Stack(
          alignment: Alignment.center,
          children: [
            if (c != null && c.value.isInitialized)
              Center(
                child: AspectRatio(aspectRatio: c.value.aspectRatio, child: VideoPlayer(c)),
              )
            else if (_error == null)
              const CircularProgressIndicator(color: Palette.ink),
            if (c != null)
              Positioned(
                left: 16,
                right: 16,
                bottom: 34,
                child: ClosedCaption(
                  text: c.value.caption.text,
                  textStyle: const TextStyle(fontSize: 16, color: Colors.white, backgroundColor: Color(0x8C000000)),
                ),
              ),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.all(20),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(_error!, textAlign: TextAlign.center),
                    const SizedBox(height: 10),
                    OutlinedButton(onPressed: () => _start(_position, _play?.audioIndex), child: const Text('Try again')),
                  ],
                ),
              ),
            AnimatedOpacity(
              opacity: _controls ? 1 : 0,
              duration: const Duration(milliseconds: 200),
              child: IgnorePointer(
                ignoring: !_controls,
                child: Stack(
                  children: [
                    Positioned(
                      left: 4,
                      top: 4,
                      child: SafeArea(
                        child: IconButton(tooltip: 'Back', onPressed: () => Navigator.maybePop(context), icon: const Icon(Icons.arrow_back)),
                      ),
                    ),
                    Positioned(
                      right: 8,
                      top: 8,
                      child: SafeArea(
                        child: _RoundButton(
                          icon: _fullscreen ? Icons.fullscreen_exit : Icons.fullscreen,
                          label: _fullscreen ? 'Exit full screen' : 'Full screen',
                          onTap: _toggleFullscreen,
                        ),
                      ),
                    ),
                    if (_error == null)
                      Center(
                        child: _RoundButton(
                          size: 56,
                          icon: playing ? Icons.pause : Icons.play_arrow,
                          label: playing ? 'Pause' : 'Play',
                          onTap: () {
                            if (c == null) return;
                            playing ? c.pause() : c.play();
                            if (playing) _report(force: true);
                            _poke();
                          },
                        ),
                      ),
                    Positioned(
                      left: 12,
                      right: 12,
                      bottom: 6,
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          SliderTheme(
                            data: SliderTheme.of(context).copyWith(
                              trackHeight: 3,
                              thumbShape: const RoundSliderThumbShape(enabledThumbRadius: 6),
                              overlayShape: const RoundSliderOverlayShape(overlayRadius: 12),
                              activeTrackColor: Palette.accent,
                              inactiveTrackColor: const Color(0x40ECE8E1),
                              thumbColor: Palette.accent,
                            ),
                            child: SizedBox(
                              height: 20,
                              child: Slider(
                                value: _total > 0 ? at.clamp(0, _total) : 0,
                                max: _total > 0 ? _total : 1,
                                onChangeStart: (v) => setState(() => _dragAt = v),
                                onChanged: (v) => setState(() => _dragAt = v),
                                onChangeEnd: (v) {
                                  setState(() => _dragAt = null);
                                  _seek(v);
                                  _poke();
                                },
                              ),
                            ),
                          ),
                          Padding(
                            padding: const EdgeInsets.symmetric(horizontal: 12),
                            child: Row(
                              children: [
                                Text(clock(at), style: const TextStyle(fontSize: 11.5, color: Palette.soft)),
                                const Spacer(),
                                Text('-${clock(_total - at)}', style: const TextStyle(fontSize: 11.5, color: Palette.soft)),
                              ],
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final it = _item;
    if (_fullscreen) {
      return Scaffold(backgroundColor: Colors.black, body: _videoArea());
    }
    final mode = _play == null ? '' : _play!.reason.substring(0, 1).toLowerCase() + _play!.reason.substring(1);
    return Scaffold(
      body: SafeArea(
        bottom: false,
        child: Column(
          children: [
            AspectRatio(aspectRatio: 16 / 9, child: _videoArea()),
            Expanded(
              child: ListView(
                padding: EdgeInsets.zero,
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(20, 18, 20, 6),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (it != null && it.isEpisode) Text(it.seriesTitle, style: const TextStyle(color: Palette.muted, fontSize: 13)),
                        const SizedBox(height: 4),
                        Text(
                          it == null ? '' : (it.isEpisode ? '${it.code}. ${it.title}' : it.title),
                          style: const TextStyle(fontSize: 21, fontWeight: FontWeight.w700, height: 1.25),
                        ),
                        const SizedBox(height: 4),
                        if (it != null)
                          Text(
                            [minutes(it.duration), if (it.height >= 1000) '1080p' else if (it.height >= 700) '720p', if (mode.isNotEmpty) mode].join(', '),
                            style: const TextStyle(color: Palette.muted, fontSize: 13),
                          ),
                      ],
                    ),
                  ),
                  Padding(
                    padding: const EdgeInsets.fromLTRB(20, 12, 20, 0),
                    child: Row(
                      children: [
                        Expanded(
                          child: OutlinedButton(onPressed: _chooseSubtitles, child: Text(_subtitleLabel())),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: OutlinedButton(onPressed: (_play?.audio.length ?? 0) > 1 ? _chooseAudio : null, child: Text(_audioLabel())),
                        ),
                        if (_play?.next != null) ...[
                          const SizedBox(width: 8),
                          Expanded(
                            child: OutlinedButton(onPressed: _goNext, child: const Text('Next episode')),
                          ),
                        ],
                      ],
                    ),
                  ),
                  if (_season.isNotEmpty) ...[
                    Padding(
                      padding: const EdgeInsets.fromLTRB(20, 22, 20, 10),
                      child: Text('Season ${it?.season}', style: const TextStyle(fontWeight: FontWeight.w600)),
                    ),
                    for (final e in _season) EpisodeRow(item: e, playing: e.id == _itemId, onTap: () => _switchTo(e)),
                  ],
                  const SizedBox(height: 24),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _RoundButton extends StatelessWidget {
  const _RoundButton({required this.icon, required this.label, required this.onTap, this.size = 44});
  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final double size;

  @override
  Widget build(BuildContext context) => Semantics(
    button: true,
    label: label,
    child: Material(
      color: const Color(0xB3141312),
      shape: const CircleBorder(),
      child: InkWell(
        customBorder: const CircleBorder(),
        onTap: onTap,
        child: SizedBox(
          width: size,
          height: size,
          child: Icon(icon, size: size * 0.42, color: Palette.ink),
        ),
      ),
    ),
  );
}
