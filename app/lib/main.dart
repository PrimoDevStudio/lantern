import 'package:material_ui/material_ui.dart';

import 'api.dart';
import 'scope.dart';
import 'screens/connect.dart';
import 'screens/profiles.dart';
import 'screens/shell.dart';
import 'theme.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  final api = Api();
  runApp(LanternApp(api: api));
  api.restore();
}

class LanternApp extends StatelessWidget {
  const LanternApp({super.key, required this.api});
  final Api api;

  @override
  Widget build(BuildContext context) {
    return ApiScope(
      api: api,
      child: MaterialApp(title: 'Lantern', debugShowCheckedModeBanner: false, theme: lanternTheme(), home: const _Root()),
    );
  }
}

class _Root extends StatelessWidget {
  const _Root();

  @override
  Widget build(BuildContext context) {
    final api = ApiScope.of(context);
    final Widget page;
    if (api.base == null) {
      page = const ConnectScreen();
    } else if (api.token == null) {
      page = ProfilesScreen(key: ValueKey(api.base));
    } else {
      page = Shell(key: ValueKey('${api.base}${api.me?.id}'));
    }
    return AnimatedSwitcher(duration: const Duration(milliseconds: 250), child: page);
  }
}
