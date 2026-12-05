import 'package:material_ui/material_ui.dart';

import '../scope.dart';
import '../theme.dart';

/// Artwork from the server with a plain coloured fallback.
class Art extends StatelessWidget {
  const Art({super.key, required this.path, required this.title, this.ratio = 16 / 9, this.radius = 12, this.label, this.child});

  final String? path;
  final String title;
  final double ratio;
  final double radius;
  final String? label;
  final Widget? child;

  @override
  Widget build(BuildContext context) {
    final api = ApiScope.of(context);
    final fallback = Container(
      color: tone(title),
      alignment: Alignment.bottomLeft,
      padding: const EdgeInsets.all(10),
      child: Text(label ?? title, style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 14, height: 1.2)),
    );
    return AspectRatio(
      aspectRatio: ratio,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(radius),
        child: Stack(
          fit: StackFit.expand,
          children: [
            if (path == null || path!.isEmpty)
              fallback
            else
              Image.network(
                api.url(path!),
                headers: {'Authorization': 'Bearer ${api.token}'},
                fit: BoxFit.cover,
                gaplessPlayback: true,
                errorBuilder: (_, _, _) => fallback,
                frameBuilder: (context, child, frame, sync) => AnimatedOpacity(
                  opacity: frame == null && !sync ? 0 : 1,
                  duration: const Duration(milliseconds: 200),
                  child: Container(color: tone(title), child: child),
                ),
              ),
            ?child,
          ],
        ),
      ),
    );
  }
}

class ProgressLine extends StatelessWidget {
  const ProgressLine(this.fraction, {super.key, this.height = 3, this.color = Palette.accent});
  final double fraction;
  final double height;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.bottomLeft,
      child: FractionallySizedBox(
        widthFactor: fraction.clamp(0, 1),
        child: Container(height: height, color: color),
      ),
    );
  }
}

class Tag extends StatelessWidget {
  const Tag(this.text, {super.key, this.dark = false});
  final String text;
  final bool dark;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(color: dark ? const Color(0xB8121110) : Palette.ink, borderRadius: BorderRadius.circular(5)),
      child: Text(
        text,
        style: TextStyle(fontSize: 11.5, fontWeight: FontWeight.w700, color: dark ? Palette.ink : Palette.bg),
      ),
    );
  }
}
