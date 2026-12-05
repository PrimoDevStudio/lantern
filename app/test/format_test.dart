import 'package:flutter_test/flutter_test.dart';
import 'package:lantern/api.dart';
import 'package:lantern/theme.dart';

void main() {
  test('clock formats positions', () {
    expect(clock(0), '0:00');
    expect(clock(65), '1:05');
    expect(clock(3725), '1:02:05');
  });

  test('minutes formats durations', () {
    expect(minutes(2700), '45 min');
    expect(minutes(5400), '1 h 30 min');
  });

  test('items parse from the server format', () {
    final it = Item.fromJson({
      'id': 4,
      'kind': 'episode',
      'seriesId': 2,
      'seriesTitle': 'The Quiet Coast',
      'title': 'The lighthouse keeper',
      'season': 2,
      'episode': 4,
      'probe': {'duration': 2580.5, 'height': 1080},
      'art': {'thumb': '/art/item/4/thumb'},
      'progress': {'position': 1500, 'duration': 2580.5, 'completed': false},
    });
    expect(it.name, 'The Quiet Coast');
    expect(it.code, 'S2 E4');
    expect(it.progress!.fraction, closeTo(0.58, 0.01));
    expect(it.progress!.watched, isFalse);
  });

  test('tone is stable per title', () {
    expect(tone('Night Ferry'), tone('Night Ferry'));
  });
}
