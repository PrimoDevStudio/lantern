import 'package:material_ui/material_ui.dart';

class Palette {
  static const bg = Color(0xFF101412);
  static const raise = Color(0xFF1C221E);
  static const line = Color(0xFF2F3831);
  static const ink = Color(0xFFEFF1E9);
  static const soft = Color(0xFFD2D9CD);
  static const muted = Color(0xFFA1AB9F);
  static const accent = Color(0xFFD7F176);
  static const warm = Color(0xFFD7F176);
}

ThemeData lanternTheme() {
  final base = ThemeData(
    brightness: Brightness.dark,
    fontFamily: 'Manrope',
    scaffoldBackgroundColor: Palette.bg,
    colorScheme: const ColorScheme.dark(primary: Palette.ink, onPrimary: Palette.bg, secondary: Palette.accent, surface: Palette.raise, onSurface: Palette.ink),
  );
  return base.copyWith(
    textTheme: base.textTheme.apply(bodyColor: Palette.ink, displayColor: Palette.ink),
    appBarTheme: const AppBarTheme(backgroundColor: Palette.bg, elevation: 0, scrolledUnderElevation: 0, centerTitle: false),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: Palette.bg,
      indicatorColor: Palette.raise,
      labelTextStyle: WidgetStateProperty.all(const TextStyle(fontSize: 12, fontWeight: FontWeight.w600)),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: Palette.raise,
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: Palette.line),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: Palette.line),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: Palette.ink,
        foregroundColor: Palette.bg,
        minimumSize: const Size(0, 48),
        shape: const StadiumBorder(),
        textStyle: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15, fontFamily: 'Manrope'),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: Palette.ink,
        minimumSize: const Size(0, 44),
        side: const BorderSide(color: Palette.line),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
        textStyle: const TextStyle(fontWeight: FontWeight.w500, fontSize: 13, fontFamily: 'Manrope'),
      ),
    ),
  );
}

Color hexColor(String hex) {
  final h = hex.replaceFirst('#', '');
  return Color(int.parse(h.length == 6 ? 'FF$h' : h, radix: 16));
}

const _tones = [0xFF5B4636, 0xFF2F3D33, 0xFF463A52, 0xFF56392F, 0xFF35505A, 0xFF8A7A3F, 0xFF4D5A3A, 0xFF5C3D58, 0xFF2E4A6B, 0xFF6B3A3A];

/// A stable colour for items without artwork.
Color tone(String title) {
  var h = 0;
  for (final c in title.codeUnits) {
    h = (h * 31 + c) & 0xFFFFFFFF;
  }
  return Color(_tones[h % _tones.length]);
}

String clock(double seconds) {
  final s = seconds < 0 ? 0 : seconds.floor();
  final h = s ~/ 3600, m = (s % 3600) ~/ 60, r = s % 60;
  final mm = h > 0 ? m.toString().padLeft(2, '0') : '$m';
  return '${h > 0 ? '$h:' : ''}$mm:${r.toString().padLeft(2, '0')}';
}

String minutes(double seconds) {
  final m = (seconds / 60).round();
  if (m < 60) return '$m min';
  return '${m ~/ 60} h ${m % 60} min';
}
