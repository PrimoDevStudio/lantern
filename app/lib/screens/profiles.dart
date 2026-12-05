import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../scope.dart';
import '../theme.dart';

class ProfilesScreen extends StatefulWidget {
  const ProfilesScreen({super.key});
  @override
  State<ProfilesScreen> createState() => _ProfilesScreenState();
}

class _ProfilesScreenState extends State<ProfilesScreen> {
  List<Profile>? _profiles;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final list = await ApiScope.read(context).profiles();
      setState(() => _profiles = list);
    } catch (e) {
      setState(() => _error = e.toString());
    }
  }

  Future<void> _choose(Profile p) async {
    final api = ApiScope.read(context);
    var pin = '';
    if (p.hasPin) {
      final entered = await showDialog<String>(
        context: context,
        builder: (_) => _PinDialog(profile: p),
      );
      if (entered == null) return;
      pin = entered;
    }
    try {
      await api.login(p, pin);
    } catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.toString())));
    }
  }

  @override
  Widget build(BuildContext context) {
    final api = ApiScope.of(context);
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text('Who is watching?', style: TextStyle(fontSize: 28, fontWeight: FontWeight.w800)),
                const SizedBox(height: 28),
                if (_error != null) Text(_error!, style: const TextStyle(color: Palette.muted)),
                if (_profiles == null && _error == null) const CircularProgressIndicator(),
                Wrap(
                  spacing: 22,
                  runSpacing: 22,
                  alignment: WrapAlignment.center,
                  children: [
                    for (final p in _profiles ?? <Profile>[])
                      InkWell(
                        borderRadius: BorderRadius.circular(18),
                        onTap: () => _choose(p),
                        child: Padding(
                          padding: const EdgeInsets.all(6),
                          child: Column(
                            children: [
                              Container(
                                width: 96,
                                height: 96,
                                alignment: Alignment.center,
                                decoration: BoxDecoration(color: hexColor(p.color), borderRadius: BorderRadius.circular(20)),
                                child: Text(
                                  p.name[0],
                                  style: const TextStyle(fontSize: 38, fontWeight: FontWeight.w800, color: Colors.white),
                                ),
                              ),
                              const SizedBox(height: 10),
                              Text(p.name, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15)),
                              if (p.hasPin) const Text('PIN', style: TextStyle(color: Palette.muted, fontSize: 11.5)),
                            ],
                          ),
                        ),
                      ),
                  ],
                ),
                const SizedBox(height: 36),
                TextButton(
                  onPressed: api.forgetServer,
                  child: Text('Not ${Uri.tryParse(api.base ?? '')?.host ?? 'this server'}? Change server', style: const TextStyle(color: Palette.muted)),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PinDialog extends StatefulWidget {
  const _PinDialog({required this.profile});
  final Profile profile;
  @override
  State<_PinDialog> createState() => _PinDialogState();
}

class _PinDialogState extends State<_PinDialog> {
  final _c = TextEditingController();

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: Palette.raise,
      title: Text('PIN for ${widget.profile.name}'),
      content: TextField(
        controller: _c,
        autofocus: true,
        obscureText: true,
        keyboardType: TextInputType.number,
        maxLength: 4,
        textAlign: TextAlign.center,
        style: const TextStyle(fontSize: 26, letterSpacing: 14),
        onChanged: (v) {
          if (v.length == 4) Navigator.pop(context, v);
        },
      ),
      actions: [TextButton(onPressed: () => Navigator.pop(context), child: const Text('Cancel'))],
    );
  }
}
