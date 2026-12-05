import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../scope.dart';
import '../theme.dart';
import '../widgets/art.dart';
import 'film.dart';
import 'player.dart';
import 'series.dart';

class Shell extends StatefulWidget {
  const Shell({super.key});
  @override
  State<Shell> createState() => _ShellState();
}

class _ShellState extends State<Shell> {
  int _tab = 0;
  // Bumped when returning from the player so progress shows straight away.
  int _refresh = 0;

  void refresh() => setState(() => _refresh++);

  @override
  Widget build(BuildContext context) {
    final pages = [
      HomeTab(key: ValueKey('home$_refresh'), onChanged: refresh),
      SeriesTab(key: ValueKey('series$_refresh'), onChanged: refresh),
      FilmsTab(key: ValueKey('films$_refresh'), onChanged: refresh),
      SearchTab(onChanged: refresh),
    ];
    return Scaffold(
      body: IndexedStack(index: _tab, children: pages),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        height: 64,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: const [
          NavigationDestination(icon: Icon(Icons.home_outlined), selectedIcon: Icon(Icons.home), label: 'Home'),
          NavigationDestination(icon: Icon(Icons.tv_outlined), selectedIcon: Icon(Icons.tv), label: 'Series'),
          NavigationDestination(icon: Icon(Icons.movie_outlined), selectedIcon: Icon(Icons.movie), label: 'Films'),
          NavigationDestination(icon: Icon(Icons.search), label: 'Search'),
        ],
      ),
    );
  }
}

Future<void> openItem(BuildContext context, Item it, VoidCallback onChanged) async {
  await Navigator.of(context).push(MaterialPageRoute(builder: (_) => PlayerScreen(itemId: it.id)));
  onChanged();
}

Future<void> openSeries(BuildContext context, int id, VoidCallback onChanged) async {
  await Navigator.of(context).push(MaterialPageRoute(builder: (_) => SeriesScreen(id: id)));
  onChanged();
}

Future<void> openFilm(BuildContext context, int id, VoidCallback onChanged) async {
  await Navigator.of(context).push(MaterialPageRoute(builder: (_) => FilmScreen(id: id)));
  onChanged();
}

class HomeTab extends StatefulWidget {
  const HomeTab({super.key, required this.onChanged});
  final VoidCallback onChanged;
  @override
  State<HomeTab> createState() => _HomeTabState();
}

class _HomeTabState extends State<HomeTab> {
  List<NextUp>? _next;
  List<Series> _series = [];
  List<Item> _films = [];
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final h = await ApiScope.read(context).get('/api/home');
      setState(() {
        _next = [for (final n in h['upNext']) NextUp(Item.fromJson(n['item']), n['reason'])];
        _series = [for (final s in h['recentSeries']) Series.fromJson(s)];
        _films = [for (final f in h['recentFilms']) Item.fromJson(f)];
        _error = null;
      });
    } catch (e) {
      setState(() => _error = e.toString());
    }
  }

  @override
  Widget build(BuildContext context) {
    final api = ApiScope.of(context);
    if (_error != null) return _ErrorView(message: _error!, onRetry: _load);
    if (_next == null) return const Center(child: CircularProgressIndicator());
    final hero = _next!.isNotEmpty ? _next!.first : null;
    return RefreshIndicator(
      onRefresh: _load,
      child: CustomScrollView(
        slivers: [
          SliverToBoxAdapter(
            child: hero == null ? SafeArea(child: _TopBar(name: api.me?.name ?? '')) : _Hero(next: hero, onChanged: widget.onChanged),
          ),
          if (_next!.length > 1) ...[
            const _Heading('Up next'),
            SliverToBoxAdapter(
              child: SizedBox(
                height: 178,
                child: ListView.separated(
                  padding: const EdgeInsets.symmetric(horizontal: 20),
                  scrollDirection: Axis.horizontal,
                  itemCount: _next!.length - 1,
                  separatorBuilder: (_, _) => const SizedBox(width: 14),
                  itemBuilder: (_, i) => _WideCard(next: _next![i + 1], onChanged: widget.onChanged),
                ),
              ),
            ),
          ],
          if (_series.isNotEmpty) ...[
            const _Heading('Series'),
            _PosterRow(
              children: [
                for (final s in _series)
                  _Poster(
                    title: s.title,
                    path: s.art['poster'],
                    badge: s.newEpisodes > 0 ? '${s.newEpisodes} new' : null,
                    onTap: () => openSeries(context, s.id, widget.onChanged),
                  ),
              ],
            ),
          ],
          if (_films.isNotEmpty) ...[
            const _Heading('Films'),
            _PosterRow(
              children: [
                for (final f in _films)
                  _Poster(title: f.title, path: f.art['poster'] ?? f.art['thumb'], onTap: () => openFilm(context, f.id, widget.onChanged)),
              ],
            ),
          ],
          const SliverToBoxAdapter(child: SizedBox(height: 32)),
        ],
      ),
    );
  }
}

class _TopBar extends StatelessWidget {
  const _TopBar({required this.name});
  final String name;
  @override
  Widget build(BuildContext context) {
    final api = ApiScope.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 14, 12, 6),
      child: Row(
        children: [
          const Text('Lantern', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 20)),
          const Spacer(),
          PopupMenuButton<String>(
            tooltip: 'Profile',
            color: Palette.raise,
            onSelected: (v) => v == 'switch' ? api.logout() : api.forgetServer(),
            itemBuilder: (_) => const [
              PopupMenuItem(value: 'switch', child: Text('Switch profile')),
              PopupMenuItem(value: 'server', child: Text('Change server')),
            ],
            child: CircleAvatar(
              radius: 18,
              backgroundColor: hexColor(api.me?.color ?? '#c9533c'),
              child: Text(
                name.isEmpty ? '' : name[0],
                style: const TextStyle(fontWeight: FontWeight.w700, color: Colors.white),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _Hero extends StatelessWidget {
  const _Hero({required this.next, required this.onChanged});
  final NextUp next;
  final VoidCallback onChanged;

  @override
  Widget build(BuildContext context) {
    final it = next.item;
    final api = ApiScope.of(context);
    final label = switch (next.reason) {
      'continue' => 'Continue where you left off',
      'new-season' => 'New season',
      _ => 'Up next',
    };
    final left = it.progress != null && it.progress!.position > 0 ? '${minutes(it.duration - it.progress!.position)} left' : null;
    return SizedBox(
      height: 460,
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (it.art['backdrop'] != null)
            Image.network(
              api.url(it.art['backdrop']!),
              headers: {'Authorization': 'Bearer ${api.token}'},
              fit: BoxFit.cover,
              errorBuilder: (_, _, _) => Container(color: tone(it.name)),
            )
          else
            Container(color: tone(it.name)),
          const DecoratedBox(
            decoration: BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.topCenter,
                end: Alignment.bottomCenter,
                colors: [Color(0x66141312), Color(0x33141312), Palette.bg],
                stops: [0, 0.45, 1],
              ),
            ),
          ),
          SafeArea(
            child: Align(
              alignment: Alignment.topCenter,
              child: _TopBar(name: api.me?.name ?? ''),
            ),
          ),
          Positioned(
            left: 20,
            right: 20,
            bottom: 18,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  label,
                  style: const TextStyle(color: Palette.warm, fontWeight: FontWeight.w600),
                ),
                const SizedBox(height: 8),
                Text(it.name, style: const TextStyle(fontSize: 38, fontWeight: FontWeight.w800, height: 1.02, letterSpacing: -1)),
                const SizedBox(height: 8),
                Text(
                  it.isEpisode ? 'Season ${it.season}, episode ${it.episode}. ${it.title}.' : [if (it.year > 0) it.year, minutes(it.duration)].join(', '),
                  style: const TextStyle(color: Palette.soft, fontSize: 15, height: 1.5),
                ),
                const SizedBox(height: 16),
                Row(
                  children: [
                    FilledButton.icon(
                      onPressed: () => openItem(context, it, onChanged),
                      icon: const Icon(Icons.play_arrow_rounded),
                      label: Text(left != null ? 'Resume, $left' : 'Play'),
                    ),
                    const SizedBox(width: 10),
                    if (it.seriesId != null)
                      OutlinedButton(
                        style: OutlinedButton.styleFrom(
                          minimumSize: const Size(0, 48),
                          shape: const StadiumBorder(),
                          side: const BorderSide(color: Color(0x80ECE8E1)),
                        ),
                        onPressed: () => openSeries(context, it.seriesId!, onChanged),
                        child: const Text('All episodes', style: TextStyle(fontSize: 15, fontWeight: FontWeight.w600)),
                      ),
                  ],
                ),
                if (it.progress != null && it.progress!.position > 0) ...[
                  const SizedBox(height: 14),
                  SizedBox(
                    width: 220,
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(2),
                      child: LinearProgressIndicator(
                        value: it.progress!.fraction,
                        minHeight: 4,
                        color: Palette.accent,
                        backgroundColor: const Color(0x40ECE8E1),
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _Heading extends StatelessWidget {
  const _Heading(this.text);
  final String text;
  @override
  Widget build(BuildContext context) => SliverPadding(
    padding: const EdgeInsets.fromLTRB(20, 26, 20, 12),
    sliver: SliverToBoxAdapter(
      child: Text(text, style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
    ),
  );
}

class _WideCard extends StatelessWidget {
  const _WideCard({required this.next, required this.onChanged});
  final NextUp next;
  final VoidCallback onChanged;

  @override
  Widget build(BuildContext context) {
    final it = next.item;
    final badge = switch (next.reason) {
      'next' => 'Next episode',
      'new-season' => 'New season',
      _ => null,
    };
    final sub = it.isEpisode ? '${it.code}, ${it.title}' : 'Film, ${minutes(it.duration - (it.progress?.position ?? 0))} left';
    return SizedBox(
      width: 220,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: () => openItem(context, it, onChanged),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Art(
              path: it.art['thumb'],
              title: it.name,
              child: Stack(
                children: [
                  if (badge != null) Positioned(right: 8, top: 8, child: Tag(badge)),
                  if (it.progress != null && it.progress!.position > 0) ProgressLine(it.progress!.fraction, height: 4),
                ],
              ),
            ),
            const SizedBox(height: 9),
            Text(
              it.name,
              style: const TextStyle(fontWeight: FontWeight.w700),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            Text(
              sub,
              style: const TextStyle(color: Palette.muted, fontSize: 12.5),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ],
        ),
      ),
    );
  }
}

class _PosterRow extends StatelessWidget {
  const _PosterRow({required this.children});
  final List<Widget> children;
  @override
  Widget build(BuildContext context) => SliverToBoxAdapter(
    child: SizedBox(
      height: 200,
      child: ListView.separated(
        padding: const EdgeInsets.symmetric(horizontal: 20),
        scrollDirection: Axis.horizontal,
        itemCount: children.length,
        separatorBuilder: (_, _) => const SizedBox(width: 12),
        itemBuilder: (_, i) => children[i],
      ),
    ),
  );
}

class _Poster extends StatelessWidget {
  const _Poster({required this.title, this.path, this.badge, this.sub, required this.onTap});
  final String title;
  final String? path;
  final String? badge;
  final String? sub;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => SizedBox(
    width: 112,
    child: InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Art(
            path: path,
            title: title,
            ratio: 2 / 3,
            radius: 10,
            child: badge == null ? null : Positioned(left: 6, bottom: 6, child: Tag(badge!, dark: true)),
          ),
          const SizedBox(height: 7),
          Text(
            title,
            style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
          if (sub != null) Text(sub!, style: const TextStyle(color: Palette.muted, fontSize: 12)),
        ],
      ),
    ),
  );
}

class _Grid extends StatelessWidget {
  const _Grid({required this.children});
  final List<Widget> children;
  @override
  Widget build(BuildContext context) => GridView.count(
    padding: const EdgeInsets.fromLTRB(20, 8, 20, 32),
    crossAxisCount: MediaQuery.of(context).size.width > 700 ? 5 : 3,
    mainAxisSpacing: 16,
    crossAxisSpacing: 12,
    childAspectRatio: 0.52,
    children: children,
  );
}

class SeriesTab extends StatefulWidget {
  const SeriesTab({super.key, required this.onChanged});
  final VoidCallback onChanged;
  @override
  State<SeriesTab> createState() => _SeriesTabState();
}

class _SeriesTabState extends State<SeriesTab> {
  List<Series>? _list;
  @override
  void initState() {
    super.initState();
    ApiScope.read(context).get('/api/series').then((l) => setState(() => _list = [for (final s in l) Series.fromJson(s)]));
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      title: const Text('Series', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 24)),
    ),
    body: _list == null
        ? const Center(child: CircularProgressIndicator())
        : _Grid(
            children: [
              for (final s in _list!)
                _Poster(
                  title: s.title,
                  path: s.art['poster'],
                  badge: s.newEpisodes > 0 ? '${s.newEpisodes} new' : null,
                  sub: s.watched == s.episodes ? 'Watched' : '${s.seasons} ${s.seasons == 1 ? 'season' : 'seasons'}',
                  onTap: () => openSeries(context, s.id, widget.onChanged),
                ),
            ],
          ),
  );
}

class FilmsTab extends StatefulWidget {
  const FilmsTab({super.key, required this.onChanged});
  final VoidCallback onChanged;
  @override
  State<FilmsTab> createState() => _FilmsTabState();
}

class _FilmsTabState extends State<FilmsTab> {
  List<Item>? _list;
  @override
  void initState() {
    super.initState();
    ApiScope.read(context).get('/api/films').then((l) => setState(() => _list = [for (final s in l) Item.fromJson(s)]));
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(
      title: const Text('Films', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 24)),
    ),
    body: _list == null
        ? const Center(child: CircularProgressIndicator())
        : _Grid(
            children: [
              for (final f in _list!)
                _Poster(
                  title: f.title,
                  path: f.art['poster'] ?? f.art['thumb'],
                  sub: f.progress?.watched == true ? 'Watched' : (f.year > 0 ? '${f.year}' : null),
                  onTap: () => openFilm(context, f.id, widget.onChanged),
                ),
            ],
          ),
  );
}

class SearchTab extends StatefulWidget {
  const SearchTab({super.key, required this.onChanged});
  final VoidCallback onChanged;
  @override
  State<SearchTab> createState() => _SearchTabState();
}

class _SearchTabState extends State<SearchTab> {
  Timer? _debounce;
  List<Series> _series = [];
  List<Item> _films = [];
  List<Item> _episodes = [];
  String _q = '';

  void _search(String q) {
    _q = q;
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 250), () async {
      if (q.trim().isEmpty) {
        setState(() {
          _series = [];
          _films = [];
          _episodes = [];
        });
        return;
      }
      final r = await ApiScope.read(context).get('/api/search?q=${Uri.encodeQueryComponent(q)}');
      if (!mounted || q != _q) return;
      setState(() {
        _series = [for (final s in r['series']) Series.fromJson(s)];
        _films = [for (final f in r['films']) Item.fromJson(f)];
        _episodes = [for (final e in r['episodes']) Item.fromJson(e)];
      });
    });
  }

  @override
  Widget build(BuildContext context) => Scaffold(
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(20),
        children: [
          TextField(
            autofocus: false,
            decoration: const InputDecoration(hintText: 'Search your library', prefixIcon: Icon(Icons.search)),
            onChanged: _search,
          ),
          const SizedBox(height: 18),
          for (final s in _series)
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: SizedBox(
                width: 40,
                child: Art(path: s.art['poster'], title: s.title, ratio: 2 / 3, radius: 6, label: ''),
              ),
              title: Text(s.title, style: const TextStyle(fontWeight: FontWeight.w700)),
              subtitle: const Text('Series', style: TextStyle(color: Palette.muted)),
              onTap: () => openSeries(context, s.id, widget.onChanged),
            ),
          for (final f in _films)
            ListTile(
              contentPadding: EdgeInsets.zero,
              leading: SizedBox(
                width: 40,
                child: Art(path: f.art['poster'] ?? f.art['thumb'], title: f.title, ratio: 2 / 3, radius: 6, label: ''),
              ),
              title: Text(f.title, style: const TextStyle(fontWeight: FontWeight.w700)),
              subtitle: Text(f.year > 0 ? 'Film, ${f.year}' : 'Film', style: const TextStyle(color: Palette.muted)),
              onTap: () => openFilm(context, f.id, widget.onChanged),
            ),
          for (final e in _episodes)
            ListTile(
              contentPadding: EdgeInsets.zero,
              title: Text('${e.seriesTitle}, ${e.code}', style: const TextStyle(fontWeight: FontWeight.w700)),
              subtitle: Text(e.title, style: const TextStyle(color: Palette.muted)),
              onTap: () => openItem(context, e, widget.onChanged),
            ),
        ],
      ),
    ),
  );
}

class _ErrorView extends StatelessWidget {
  const _ErrorView({required this.message, required this.onRetry});
  final String message;
  final VoidCallback onRetry;
  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(24),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            message,
            textAlign: TextAlign.center,
            style: const TextStyle(color: Palette.muted),
          ),
          const SizedBox(height: 14),
          OutlinedButton(onPressed: onRetry, child: const Text('Try again')),
        ],
      ),
    ),
  );
}
