import 'package:material_ui/material_ui.dart';

import 'api.dart';

class ApiScope extends InheritedNotifier<Api> {
  const ApiScope({super.key, required Api api, required super.child}) : super(notifier: api);

  static Api of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<ApiScope>()!.notifier!;
  static Api read(BuildContext context) => context.getInheritedWidgetOfExactType<ApiScope>()!.notifier!;
}
