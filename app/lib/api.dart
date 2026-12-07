import 'dart:async';
import 'dart:convert';
import 'dart:io' show Platform;

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

class ApiException implements Exception {
  ApiException(this.status, this.message);
  final int status;
  final String message;
  @override
  String toString() => message;
}

class Progress {
  Progress(this.position, this.duration, this.completed);
  final double position;
  final double duration;
  final bool completed;

  factory Progress.fromJson(Map<String, dynamic> j) =>
      Progress((j['position'] as num).toDouble(), (j['duration'] as num).toDouble(), j['completed'] as bool? ?? false);

  double get fraction => duration > 0 ? (position / duration).clamp(0, 1) : 0;
  bool get watched => completed && position == 0;
}

class Item {
  Item.fromJson(Map<String, dynamic> j)
    : id = j['id'] as int,
      kind = j['kind'] as String,
      seriesId = j['seriesId'] as int?,
      seriesTitle = j['seriesTitle'] as String? ?? '',
      title = j['title'] as String,
      year = j['year'] as int? ?? 0,
      season = j['season'] as int? ?? 0,
      episode = j['episode'] as int? ?? 0,
      duration = ((j['probe']?['duration'] ?? 0) as num).toDouble(),
      height = (j['probe']?['height'] ?? 0) as int,
      art = Map<String, String>.from(j['art'] ?? const {}),
      progress = j['progress'] == null ? null : Progress.fromJson(j['progress']);

  final int id;
  final String kind;
  final int? seriesId;
  final String seriesTitle;
  final String title;
  final int year;
  final int season;
  final int episode;
  final double duration;
  final int height;
  final Map<String, String> art;
  final Progress? progress;

  bool get isEpisode => kind == 'episode';
  String get name => isEpisode ? seriesTitle : title;
  String get code => 'S$season E$episode';
}

class Series {
  Series.fromJson(Map<String, dynamic> j)
    : id = j['id'] as int,
      title = j['title'] as String,
      year = j['year'] as int? ?? 0,
      seasons = j['seasons'] as int,
      episodes = j['episodes'] as int,
      watched = j['watched'] as int? ?? 0,
      newEpisodes = j['newEpisodes'] as int? ?? 0,
      art = Map<String, String>.from(j['art'] ?? const {});

  final int id;
  final String title;
  final int year;
  final int seasons;
  final int episodes;
  final int watched;
  final int newEpisodes;
  final Map<String, String> art;
}

class NextUp {
  NextUp(this.item, this.reason);
  final Item item;
  final String reason;
}

class Profile {
  Profile.fromJson(Map<String, dynamic> j)
    : id = j['id'] as int,
      name = j['name'] as String,
      color = j['color'] as String,
      hasPin = j['hasPin'] as bool? ?? false,
      prefs = Map<String, dynamic>.from(j['prefs'] ?? const {});

  final int id;
  final String name;
  final String color;
  final bool hasPin;
  final Map<String, dynamic> prefs;
}

class Track {
  Track.fromJson(Map<String, dynamic> j)
    : id = j['id'] as String,
      label = j['label'] as String,
      language = j['language'] as String,
      forced = j['forced'] as bool? ?? false,
      url = j['url'] as String;
  final String id;
  final String label;
  final String language;
  final bool forced;
  final String url;
}

class AudioTrack {
  AudioTrack.fromJson(Map<String, dynamic> j) : index = j['index'] as int, label = j['label'] as String, codec = j['codec'] as String;
  final int index;
  final String label;
  final String codec;
}

class PlayInfo {
  PlayInfo.fromJson(Map<String, dynamic> j)
    : mode = j['mode'] as String,
      reason = j['reason'] as String,
      url = j['url'] as String,
      session = j['session'] as String?,
      offset = (j['offset'] as num).toDouble(),
      start = (j['start'] as num).toDouble(),
      duration = (j['duration'] as num).toDouble(),
      audioIndex = j['audioIndex'] as int? ?? -1,
      audio = [for (final a in (j['audio'] as List? ?? [])) AudioTrack.fromJson(a)],
      subtitles = [for (final s in (j['subtitles'] as List? ?? [])) Track.fromJson(s)],
      next = j['next'] == null ? null : Item.fromJson(j['next']);

  final String mode;
  final String reason;
  final String url;
  final String? session;
  final double offset;
  final double start;
  final double duration;
  final int audioIndex;
  final List<AudioTrack> audio;
  final List<Track> subtitles;
  final Item? next;
}

/// Talks to one Lantern server. The address and session token are kept so
/// the app opens straight into the library next time.
class Api extends ChangeNotifier {
  String? base;
  String? token;
  Profile? me;

  static const _baseKey = 'server';
  static const _tokenKey = 'token';

  Future<void> restore() async {
    final p = await SharedPreferences.getInstance();
    base = p.getString(_baseKey);
    token = p.getString(_tokenKey);
    if (base != null && token != null) {
      try {
        me = Profile.fromJson(await get('/api/me'));
      } on ApiException catch (e) {
        if (e.status == 401) token = null;
      } catch (_) {
        // Server unreachable: keep the token and let the user retry.
      }
    }
    notifyListeners();
  }

  Future<void> useServer(String url) async {
    final typed = url.trim().replaceAll(RegExp(r'/+$'), '');
    // A bare host gets https first. Plain http stays as the fallback for
    // servers on the home network, and a proxy that redirects http to https
    // only does that for GETs, so logins would fail on the http address.
    final candidates = typed.startsWith('http') ? [typed] : ['https://$typed', 'http://$typed'];
    String? u;
    Object? failure;
    for (final c in candidates) {
      try {
        final res = await http.get(Uri.parse('$c/api/server')).timeout(const Duration(seconds: 6));
        final info = res.statusCode == 200 ? jsonDecode(res.body) : null;
        if (info is Map && info['product'] == 'lantern') {
          u = c;
          break;
        }
        failure = ApiException(res.statusCode, 'That address is not a Lantern server.');
      } catch (e) {
        failure = e;
      }
    }
    if (u == null) {
      if (failure is ApiException) throw failure;
      throw ApiException(0, 'Could not reach a Lantern server at that address.');
    }
    base = u;
    token = null;
    me = null;
    final p = await SharedPreferences.getInstance();
    await p.setString(_baseKey, u);
    await p.remove(_tokenKey);
    notifyListeners();
  }

  Future<void> forgetServer() async {
    final p = await SharedPreferences.getInstance();
    await p.remove(_baseKey);
    await p.remove(_tokenKey);
    base = null;
    token = null;
    me = null;
    notifyListeners();
  }

  Map<String, String> get headers => {'Content-Type': 'application/json', if (token != null) 'Authorization': 'Bearer $token'};

  String url(String path) => '$base$path';

  Future<dynamic> _send(String method, String path, [Object? body]) async {
    final req = http.Request(method, Uri.parse(url(path)))..headers.addAll(headers);
    if (body != null) req.body = jsonEncode(body);
    final streamed = await req.send().timeout(const Duration(seconds: 40));
    final res = await http.Response.fromStream(streamed);
    if (res.statusCode == 204) return null;
    final data = res.body.isEmpty ? null : jsonDecode(res.body);
    if (res.statusCode >= 400) {
      if (res.statusCode == 401 && token != null) {
        token = null;
        me = null;
        notifyListeners();
      }
      throw ApiException(res.statusCode, (data is Map ? data['error'] : null) ?? 'Request failed (${res.statusCode})');
    }
    return data;
  }

  Future<dynamic> get(String path) => _send('GET', path);
  Future<dynamic> post(String path, [Object? body]) => _send('POST', path, body ?? {});
  Future<dynamic> put(String path, Object body) => _send('PUT', path, body);
  Future<dynamic> delete(String path) => _send('DELETE', path);

  Future<List<Profile>> profiles() async => [for (final p in await get('/api/profiles')) Profile.fromJson(p)];

  Future<void> login(Profile p, String pin) async {
    final res = await post('/api/profiles/${p.id}/login', {'pin': pin, 'device': 'Lantern app'});
    token = res['token'] as String;
    me = Profile.fromJson(res['profile']);
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_tokenKey, token!);
    notifyListeners();
  }

  Future<void> logout() async {
    try {
      await post('/api/logout');
    } catch (_) {}
    token = null;
    me = null;
    final prefs = await SharedPreferences.getInstance();
    await prefs.remove(_tokenKey);
    notifyListeners();
  }

  /// What this device can play without the server converting anything.
  /// ExoPlayer on Android handles MKV and more codecs than AVPlayer on iOS.
  Map<String, dynamic> get caps {
    if (kIsWeb) {
      return {
        'containers': ['mp4'],
        'videoCodecs': ['h264'],
        'audioCodecs': ['aac', 'mp3'],
      };
    }
    if (Platform.isIOS) {
      return {
        'containers': ['mp4', 'mov'],
        'videoCodecs': ['h264', 'hevc'],
        'audioCodecs': ['aac', 'mp3', 'ac3', 'eac3', 'flac'],
        'hdr': true,
      };
    }
    return {
      'containers': ['mp4', 'mkv', 'webm'],
      'videoCodecs': ['h264', 'hevc', 'vp9'],
      'audioCodecs': ['aac', 'mp3', 'opus', 'flac', 'vorbis'],
    };
  }
}
