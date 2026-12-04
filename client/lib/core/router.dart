import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../features/auth/login_screen.dart';
import '../features/auth/session.dart';
import '../features/design/design_screen.dart';
import '../features/devices/device_screen.dart';
import '../features/devices/devices_screen.dart';
import '../features/monitoring/monitoring_screen.dart';
import '../features/networks/networks_screen.dart';
import '../features/overview/overview_screen.dart';
import '../features/planned/planned_screen.dart';
import '../features/shell/app_shell.dart';

/// Rebuilds the router's redirect when the session changes.
class _SessionListenable extends ChangeNotifier {
  _SessionListenable(Ref ref) {
    ref.listen(sessionProvider, (_, _) => notifyListeners());
  }
}

NoTransitionPage<void> _page(GoRouterState s, Widget child) => NoTransitionPage(key: s.pageKey, child: child);

/// Routes (path URLs, deep links): `/`, `/devices`, `/devices/:id`,
/// `/networks`, `/monitoring`, the planned sections, `/design`, `/login`.
final routerProvider = Provider<GoRouter>((ref) {
  final refresh = _SessionListenable(ref);
  ref.onDispose(refresh.dispose);
  return GoRouter(
    refreshListenable: refresh,
    redirect: (context, state) {
      final session = ref.read(sessionProvider);
      if (session.isLoading && !session.hasValue) return null;
      final signedIn = session.value != null;
      final atLogin = state.matchedLocation == '/login';
      if (!signedIn && !atLogin) {
        final from = state.uri.toString();
        return from == '/' ? '/login' : '/login?from=${Uri.encodeComponent(from)}';
      }
      if (signedIn && atLogin) return state.uri.queryParameters['from'] ?? '/';
      return null;
    },
    routes: [
      GoRoute(path: '/login', pageBuilder: (c, s) => _page(s, const LoginScreen())),
      ShellRoute(
        pageBuilder: (c, s, child) => _page(s, AppShell(location: s.matchedLocation, child: child)),
        routes: [
          GoRoute(path: '/', pageBuilder: (c, s) => _page(s, const OverviewScreen())),
          GoRoute(
            path: '/devices',
            pageBuilder: (c, s) => _page(s, DevicesScreen(networkId: s.uri.queryParameters['network'], status: s.uri.queryParameters['status'])),
            routes: [
              GoRoute(
                path: ':id',
                pageBuilder: (c, s) => _page(s, DeviceScreen(id: s.pathParameters['id']!)),
              ),
            ],
          ),
          GoRoute(path: '/networks', pageBuilder: (c, s) => _page(s, const NetworksScreen())),
          GoRoute(path: '/monitoring', pageBuilder: (c, s) => _page(s, const MonitoringScreen())),
          for (final p in PlannedSection.values) GoRoute(path: p.path, pageBuilder: (c, s) => _page(s, PlannedScreen(p))),
          GoRoute(path: '/design', pageBuilder: (c, s) => _page(s, const DesignScreen())),
        ],
      ),
    ],
    errorPageBuilder: (c, s) => _page(s, const PlannedScreen(PlannedSection.notFound)),
  );
});
