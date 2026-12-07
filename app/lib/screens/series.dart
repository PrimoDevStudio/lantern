import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../scope.dart';
import '../theme.dart';
import '../widgets/art.dart';
import 'player.dart';

class SeriesScreen extends StatefulWidget {
  const SeriesScreen({super.key, required this.id});
  final int id;
  @override
  State<SeriesScreen> createState() => _SeriesScreenState();
}

class _SeriesScreenState extends State<SeriesScreen> {
  Series? _series;
  List<Item> _episodes = [];
  Item? _upNext;
  int _season = 1;

  @override
  void initState() {
    super.initState();
    _load(pickSeason: true);
  }

  Future<void> _load({bool pickSeason = false}) async {
    final r = await ApiScope.read(context).get('/api/series/${widget.id}');
    setState(() {
      _series = Series.fromJson(r['series']);
      _episodes = [for (final e in r['episodes']) Item.fromJson(e)];
      _upNext = r['upNext'] == null ? null : Item.fromJson(r['upNext']);
      if (pickSeason) _season = _upNext?.season ?? (_episodes.isEmpty ? 1 : _episodes.first.season);
    });
  }

  Future<void> _play(Item e) async {
    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => PlayerScreen(itemId: e.id)));
    _load();
  }

  Future<void> _toggleWatched(Item e) async {
    await ApiScope.read(context).post('/api/items/${e.id}/watched', {'watched': !(e.progress?.watched ?? false)});
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final s = _series;
    if (s == null) return const Scaffold(body: Center(child: CircularProgressIndicator()));
    final seasons = {for (final e in _episodes) e.season}.toList()..sort();
    final eps = _episodes.where((e) => e.season == _season).toList();
    final start = _upNext ?? (_episodes.isEmpty ? null : _episodes.first);
    return Scaffold(
      body: CustomScrollView(
        slivers: [
          SliverAppBar(
            expandedHeight: 280,
            pinned: true,
            flexibleSpace: LayoutBuilder(
              builder: (context, box) {
                // Slide the title from the left margin to beside the back button as the bar collapses.
                final top = MediaQuery.paddingOf(context).top;
                final t = ((box.maxHeight - top - kToolbarHeight) / (280 - kToolbarHeight)).clamp(0.0, 1.0);
                return FlexibleSpaceBar(
                  centerTitle: false,
                  expandedTitleScale: 1.6,
                  titlePadding: EdgeInsetsDirectional.only(start: 56 - 36 * t, end: 20, bottom: 14),
                  title: Text(s.title, style: const TextStyle(fontWeight: FontWeight.w800)),
                  background: Stack(
                    fit: StackFit.expand,
                    children: [
                      Art(path: s.art['backdrop'], title: s.title, radius: 0, label: ''),
                      const DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(begin: Alignment.topCenter, end: Alignment.bottomCenter, colors: [Color(0x55141312), Palette.bg]),
                        ),
                      ),
                    ],
                  ),
                );
              },
            ),
          ),
          SliverPadding(
            padding: const EdgeInsets.fromLTRB(20, 4, 20, 8),
            sliver: SliverToBoxAdapter(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    [if (s.year > 0) '${s.year}', '${s.seasons} ${s.seasons == 1 ? 'season' : 'seasons'}', '${s.episodes} episodes'].join(', '),
                    style: const TextStyle(color: Palette.muted),
                  ),
                  const SizedBox(height: 14),
                  if (start != null)
                    FilledButton.icon(
                      onPressed: () => _play(start),
                      icon: const Icon(Icons.play_arrow_rounded),
                      label: Text(_upNext == null ? 'Play from the start' : '${(_upNext!.progress?.position ?? 0) > 0 ? 'Resume' : 'Play'} ${_upNext!.code}'),
                    ),
                  const SizedBox(height: 18),
                  if (seasons.length > 1)
                    SingleChildScrollView(
                      scrollDirection: Axis.horizontal,
                      child: Row(
                        children: [
                          for (final n in seasons)
                            Padding(
                              padding: const EdgeInsets.only(right: 8),
                              child: ChoiceChip(
                                label: Text('Season $n'),
                                selected: n == _season,
                                showCheckmark: false,
                                selectedColor: Palette.ink,
                                labelStyle: TextStyle(color: n == _season ? Palette.bg : Palette.muted, fontWeight: FontWeight.w600),
                                backgroundColor: Colors.transparent,
                                side: const BorderSide(color: Palette.line),
                                shape: const StadiumBorder(),
                                onSelected: (_) => setState(() => _season = n),
                              ),
                            ),
                        ],
                      ),
                    ),
                ],
              ),
            ),
          ),
          SliverList.builder(
            itemCount: eps.length,
            itemBuilder: (_, i) =>
                EpisodeRow(item: eps[i], current: eps[i].id == _upNext?.id, onTap: () => _play(eps[i]), onToggle: () => _toggleWatched(eps[i])),
          ),
          const SliverToBoxAdapter(child: SizedBox(height: 32)),
        ],
      ),
    );
  }
}

class EpisodeRow extends StatelessWidget {
  const EpisodeRow({super.key, required this.item, this.current = false, this.playing = false, required this.onTap, this.onToggle});
  final Item item;
  final bool current;
  final bool playing;
  final VoidCallback onTap;
  final VoidCallback? onToggle;

  @override
  Widget build(BuildContext context) {
    final p = item.progress;
    final status = playing
        ? 'Playing'
        : p != null && p.position > 0
        ? '${minutes(item.duration - p.position)} left'
        : p?.watched == true
        ? 'Watched'
        : minutes(item.duration);
    return Material(
      color: current || playing ? Palette.raise : Colors.transparent,
      child: InkWell(
        onTap: onTap,
        onLongPress: onToggle,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 10),
          child: Row(
            children: [
              SizedBox(
                width: 112,
                child: Art(
                  path: item.art['thumb'],
                  title: item.seriesTitle,
                  radius: 6,
                  label: '',
                  child: Stack(
                    children: [
                      if (p != null && p.position > 0) ProgressLine(p.fraction),
                      if (p?.watched == true && !playing) const ProgressLine(1, color: Color(0xFF6C665E)),
                    ],
                  ),
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '${item.episode}. ${item.title}',
                      style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13.5),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                    const SizedBox(height: 3),
                    Text(status, style: const TextStyle(color: Palette.muted, fontSize: 12.5)),
                  ],
                ),
              ),
              if (p?.watched == true && !playing)
                const Padding(
                  padding: EdgeInsets.only(left: 8),
                  child: Icon(Icons.check_rounded, size: 20, color: Palette.muted),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
