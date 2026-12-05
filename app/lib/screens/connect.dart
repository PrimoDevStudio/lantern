import 'package:material_ui/material_ui.dart';

import '../discovery.dart';
import '../scope.dart';
import '../theme.dart';

class ConnectScreen extends StatefulWidget {
  const ConnectScreen({super.key});
  @override
  State<ConnectScreen> createState() => _ConnectScreenState();
}

class _ConnectScreenState extends State<ConnectScreen> {
  final _address = TextEditingController();
  List<FoundServer>? _found;
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _scan();
  }

  Future<void> _scan() async {
    setState(() => _found = null);
    final list = await discover();
    if (mounted) setState(() => _found = list);
  }

  Future<void> _connect(String url) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ApiScope.read(context).useServer(url);
    } catch (e) {
      setState(
        () => _error = e is FormatException
            ? 'That address did not answer like a Lantern server.'
            : 'Could not reach $url. Check the address and that you are on the same network.',
      );
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(22, 40, 22, 24),
          children: [
            const Text('Lantern', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 22)),
            const SizedBox(height: 28),
            const Text('Connect to your server', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 28, height: 1.15)),
            const SizedBox(height: 8),
            const Text(
              'Servers on your network show up here. Away from home, enter the address you use in the browser.',
              style: TextStyle(color: Palette.muted, height: 1.5),
            ),
            const SizedBox(height: 24),
            Row(
              children: [
                const Text('On this network', style: TextStyle(fontWeight: FontWeight.w700)),
                const Spacer(),
                if (_found == null)
                  const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2))
                else
                  TextButton(
                    onPressed: _scan,
                    child: const Text('Look again', style: TextStyle(color: Palette.muted)),
                  ),
              ],
            ),
            const SizedBox(height: 8),
            if (_found != null && _found!.isEmpty)
              const Padding(
                padding: EdgeInsets.symmetric(vertical: 10),
                child: Text('None found yet.', style: TextStyle(color: Palette.muted)),
              ),
            for (final s in _found ?? <FoundServer>[])
              Card(
                color: Palette.raise,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                  side: const BorderSide(color: Palette.line),
                ),
                child: ListTile(
                  title: Text(s.name, style: const TextStyle(fontWeight: FontWeight.w700)),
                  subtitle: Text(s.url, style: const TextStyle(color: Palette.muted)),
                  trailing: const Icon(Icons.chevron_right),
                  onTap: _busy ? null : () => _connect(s.url),
                ),
              ),
            const SizedBox(height: 24),
            TextField(
              controller: _address,
              keyboardType: TextInputType.url,
              autocorrect: false,
              decoration: const InputDecoration(labelText: 'Server address', hintText: '192.168.1.20:8420'),
              onSubmitted: _busy ? null : _connect,
            ),
            const SizedBox(height: 12),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Text(_error!, style: const TextStyle(color: Color(0xFFFF8A73))),
              ),
            FilledButton(onPressed: _busy ? null : () => _connect(_address.text), child: Text(_busy ? 'Connecting' : 'Connect')),
          ],
        ),
      ),
    );
  }
}
