import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_web_plugins/url_strategy.dart';
import 'package:material_ui/material_ui.dart';

import 'core/router.dart';
import 'core/theme_mode.dart';
import 'design_system/theme.dart';
import 'features/auth/session.dart';

void main() {
  usePathUrlStrategy();
  // Failed loads are retried by the 10 s poll and the Retry buttons, not by
  // Riverpod's automatic backoff.
  runApp(ProviderScope(retry: (_, _) => null, child: const GoOpsApp()));
}

/// The GoOps client.
class GoOpsApp extends ConsumerWidget {
  /// Creates the app.
  const GoOpsApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final loading = ref.watch(sessionProvider.select((s) => s.isLoading && !s.hasValue));
    final theme = ref.watch(themeModeProvider);
    // Always the router, so the deep link in the address bar survives the
    // session check; the routes are only built once the session is known.
    return MaterialApp.router(
      builder: (context, child) => loading ? const Scaffold(body: SizedBox.shrink()) : child!,
      title: 'GoOps',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(Brightness.light),
      darkTheme: buildTheme(Brightness.dark),
      themeMode: theme,
      routerConfig: ref.watch(routerProvider),
    );
  }
}
