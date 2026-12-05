import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../scope.dart';
import '../theme.dart';
import '../widgets/art.dart';
import 'player.dart';

class FilmScreen extends StatefulWidget {
  const FilmScreen({super.key, required this.id});
  final int id;
  @override
  State<FilmScreen> createState() => _FilmScreenState();
}

class _FilmScreenState extends State<FilmScreen> {
  Item? _film;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final f = await ApiScope.read(context).get('/api/items/${widget.id}');
    setState(() => _film = Item.fromJson(f));
  }

  Future<void> _play({bool fromStart = false}) async {
    await Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => PlayerScreen(itemId: widget.id, fromStart: fromStart),
      ),
    );
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final f = _film;
    if (f == null) return const Scaffold(body: Center(child: CircularProgressIndicator()));
    final resume = (f.progress?.position ?? 0) > 0;
    return Scaffold(
      body: CustomScrollView(
        slivers: [
          SliverAppBar(
            expandedHeight: 320,
            pinned: true,
            flexibleSpace: FlexibleSpaceBar(
              background: Stack(
                fit: StackFit.expand,
                children: [
                  Art(path: f.art['backdrop'], title: f.title, radius: 0, label: ''),
                  const DecoratedBox(
                    decoration: BoxDecoration(
                      gradient: LinearGradient(begin: Alignment.topCenter, end: Alignment.bottomCenter, colors: [Color(0x33141312), Palette.bg]),
                    ),
                  ),
                ],
              ),
            ),
          ),
          SliverPadding(
            padding: const EdgeInsets.all(20),
            sliver: SliverToBoxAdapter(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(f.title, style: const TextStyle(fontSize: 32, fontWeight: FontWeight.w800, height: 1.05)),
                  const SizedBox(height: 8),
                  Text(
                    [
                      if (f.year > 0) '${f.year}',
                      minutes(f.duration),
                      if (f.height >= 2000) '4K' else if (f.height >= 1000) '1080p' else if (f.height >= 700) '720p',
                    ].join(', '),
                    style: const TextStyle(color: Palette.muted),
                  ),
                  const SizedBox(height: 18),
                  FilledButton.icon(
                    onPressed: _play,
                    icon: const Icon(Icons.play_arrow_rounded),
                    label: Text(resume ? 'Resume, ${minutes(f.duration - f.progress!.position)} left' : 'Play'),
                  ),
                  if (resume) ...[const SizedBox(height: 10), OutlinedButton(onPressed: () => _play(fromStart: true), child: const Text('Start over'))],
                  const SizedBox(height: 10),
                  OutlinedButton(
                    onPressed: () async {
                      await ApiScope.read(context).post('/api/items/${f.id}/watched', {'watched': !(f.progress?.watched ?? false)});
                      _load();
                    },
                    child: Text(f.progress?.watched == true ? 'Mark as not watched' : 'Mark as watched'),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
