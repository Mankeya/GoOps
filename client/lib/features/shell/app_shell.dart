import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/format.dart';
import '../../core/network.dart';
import '../../core/polling.dart';
import '../../core/theme_mode.dart';
import '../../design_system/components.dart';
import '../../design_system/tokens.dart';
import '../auth/session.dart';
import '../fleet/fleet.dart';

/// A navigation destination.
class NavItem {
  /// Creates an item.
  const NavItem(this.route, this.label, this.icon);

  /// Top-level path.
  final String route;

  /// Label (glossary term).
  final String label;

  /// Icon.
  final IconData icon;
}

/// Workspace section of the sidebar.
const workspaceNav = [
  NavItem('/', 'Overview', Ico.layoutGrid),
  NavItem('/devices', 'Devices', Ico.server),
  NavItem('/networks', 'Networks', Ico.network),
  NavItem('/agents', 'Agents', Ico.cpu),
];

/// Operations section of the sidebar.
const operationsNav = [
  NavItem('/monitoring', 'Monitoring', Ico.activity),
  NavItem('/incidents', 'Incidents', Ico.circleAlert),
  NavItem('/topology', 'Topology', Ico.workflow),
  NavItem('/reports', 'Reports', Ico.chartNoAxesColumn),
];

/// Bottom section of the sidebar.
const bottomNav = [NavItem('/settings', 'Settings', Ico.settings), NavItem('/design', 'Design tokens', Ico.swatchBook)];

/// The label of the destination that owns [location].
String sectionOf(String location) {
  for (final n in [...workspaceNav, ...operationsNav, ...bottomNav]) {
    if (n.route == '/' ? location == '/' : location.startsWith(n.route)) return n.label;
  }
  return 'Overview';
}

/// App shell: sidebar (drawer below 840 px), top bar with breadcrumb and the
/// stale banner, and the scrolling page.
class AppShell extends ConsumerWidget {
  /// Creates the shell around [child].
  const AppShell({super.key, required this.location, required this.child});

  /// Current path.
  final String location;

  /// The page.
  final Widget child;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final t = context.tokens;
    final expanded = context.sizeClass == SizeClass.expanded;
    final sidebar = _Sidebar(location: location);
    final body = Column(
      children: [
        _TopBar(section: sectionOf(location), showMenu: !expanded),
        const _StaleBanner(),
        Expanded(child: child),
      ],
    );
    return Shortcuts(
      shortcuts: const {SingleActivator(LogicalKeyboardKey.keyR, alt: true): _RefreshIntent()},
      child: Actions(
        actions: {_RefreshIntent: CallbackAction<_RefreshIntent>(onInvoke: (_) => ref.invalidate(pollTickProvider))},
        child: Scaffold(
          backgroundColor: t.bgCanvas,
          drawer: expanded ? null : Drawer(child: sidebar),
          body: expanded
              ? Row(
                  children: [
                    sidebar,
                    Expanded(child: body),
                  ],
                )
              : body,
        ),
      ),
    );
  }
}

class _RefreshIntent extends Intent {
  const _RefreshIntent();
}

class _Sidebar extends ConsumerWidget {
  const _Sidebar({required this.location});
  final String location;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final t = context.tokens;
    final fleet = ref.watch(fleetProvider).value;
    final user = ref.watch(sessionProvider).value;
    final dark = Theme.of(context).brightness == Brightness.dark;
    void go(String route) {
      Scaffold.maybeOf(context)?.closeDrawer();
      context.go(route);
    }

    Widget item(NavItem n, {Widget? trailing}) {
      final active = sectionOf(location) == n.label;
      return Padding(
        padding: const EdgeInsets.only(bottom: 2),
        child: Hoverable(
          onTap: () => go(n.route),
          semanticLabel: n.label,
          builder: (context, hover) => Container(
            height: Shape.control,
            padding: const EdgeInsets.symmetric(horizontal: Space.s2),
            decoration: BoxDecoration(color: active || hover ? t.bgHover : null, borderRadius: BorderRadius.circular(Shape.radiusSm)),
            child: Row(
              children: [
                Icon(n.icon, size: 16, color: active ? t.textPrimary : t.textDisabled),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(n.label, style: (active ? Typo.bodyStrong : Typo.body).copyWith(color: active || hover ? t.textPrimary : t.textSecondary)),
                ),
                ?trailing,
              ],
            ),
          ),
        ),
      );
    }

    Widget label(String text) => Padding(
      padding: const EdgeInsets.fromLTRB(Space.s2, 0, Space.s2, Space.s1),
      child: Text(text, style: Typo.caption.copyWith(color: t.textDisabled)),
    );

    final down = fleet?.count(StatusKind.offline) ?? 0;
    return Container(
      width: Shape.sidebar,
      decoration: BoxDecoration(
        color: t.bgSurface,
        border: Border(right: BorderSide(color: t.borderSubtle)),
      ),
      padding: const EdgeInsets.symmetric(horizontal: Space.s3, vertical: Space.s4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Hoverable(
            onTap: () => go('/'),
            semanticLabel: 'GoOps home',
            builder: (context, _) => SizedBox(
              height: Shape.control,
              child: Row(
                children: [
                  const SizedBox(width: Space.s2),
                  Container(
                    width: 22,
                    height: 22,
                    decoration: BoxDecoration(
                      border: Border.all(color: t.borderStrong),
                      borderRadius: BorderRadius.circular(Shape.radiusSm),
                    ),
                    child: Icon(Ico.radar, size: 13, color: t.textSecondary),
                  ),
                  const SizedBox(width: Space.s2),
                  Text('GoOps', style: Typo.brand.copyWith(color: t.textPrimary)),
                ],
              ),
            ),
          ),
          const SizedBox(height: Space.s5),
          Expanded(
            child: ListView(
              children: [
                label('Workspace'),
                for (final n in workspaceNav) item(n, trailing: n.route == '/devices' && fleet != null ? GoCount(fleet.devices.length) : null),
                const SizedBox(height: Space.s5),
                label('Operations'),
                for (final n in operationsNav) item(n, trailing: n.route == '/monitoring' && down > 0 ? GoCount(down, alert: true) : null),
              ],
            ),
          ),
          for (final n in bottomNav) item(n),
          Hoverable(
            onTap: () => ref.read(themeModeProvider.notifier).toggle(Theme.of(context).brightness),
            semanticLabel: dark ? 'Light mode' : 'Dark mode',
            builder: (context, hover) => Container(
              height: Shape.control,
              padding: const EdgeInsets.symmetric(horizontal: Space.s2),
              decoration: BoxDecoration(color: hover ? t.bgHover : null, borderRadius: BorderRadius.circular(Shape.radiusSm)),
              child: Row(
                children: [
                  Icon(dark ? Ico.sun : Ico.moon, size: 16, color: t.textDisabled),
                  const SizedBox(width: 10),
                  Text(dark ? 'Light mode' : 'Dark mode', style: Typo.body.copyWith(color: hover ? t.textPrimary : t.textSecondary)),
                ],
              ),
            ),
          ),
          const SizedBox(height: Space.s3),
          Container(
            padding: const EdgeInsets.only(top: Space.s3, left: Space.s2),
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: t.borderSubtle)),
            ),
            child: Row(
              children: [
                CircleAvatar(
                  radius: 14,
                  backgroundColor: t.bgSelected,
                  child: Text(user?.initials ?? '', style: Typo.initials.copyWith(color: t.textSecondary)),
                ),
                const SizedBox(width: Space.s2),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        user?.email ?? '',
                        style: Typo.label.copyWith(color: t.textPrimary, height: 16 / 13),
                        overflow: TextOverflow.ellipsis,
                      ),
                      Text(user == null ? '' : (user.isAdmin ? 'Admin' : 'Read only'), style: Typo.meta.copyWith(color: t.textSecondary)),
                    ],
                  ),
                ),
                ActionsMenu(tooltip: 'Account', actions: [MenuAction('Sign out', Ico.logOut, () => ref.read(sessionProvider.notifier).signOut())]),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _TopBar extends ConsumerWidget {
  const _TopBar({required this.section, required this.showMenu});
  final String section;
  final bool showMenu;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final t = context.tokens;
    final health = ref.watch(connectionProvider);
    final now = ref.watch(clockProvider).value ?? DateTime.now();
    final compact = context.sizeClass == SizeClass.compact;
    return Container(
      height: Shape.header,
      padding: EdgeInsets.symmetric(horizontal: showMenu ? Space.s4 : Space.s6),
      decoration: BoxDecoration(
        color: t.bgCanvas,
        border: Border(bottom: BorderSide(color: t.borderSubtle)),
      ),
      child: Row(
        children: [
          if (showMenu) ...[
            GoButton(icon: Ico.menu, variant: ButtonVariant.ghost, tooltip: 'Open menu', onPressed: () => Scaffold.of(context).openDrawer()),
            const SizedBox(width: Space.s2),
          ],
          Text('GoOps', style: Typo.small.copyWith(color: t.textSecondary)),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 6),
            child: Text('/', style: Typo.small.copyWith(color: t.textSecondary)),
          ),
          Text(section, style: Typo.label.copyWith(color: t.textPrimary)),
          const Spacer(),
          if (health.lastOk != null && !compact)
            Tooltip(
              message: 'Data refreshes every 10 s. Alt+R refreshes now.',
              child: Text(
                'Updated ${ago(health.lastOk!, now).toLowerCase()}',
                style: Typo.meta.copyWith(color: t.textSecondary, fontFeatures: const [FontFeature.tabularFigures()]),
              ),
            ),
          const SizedBox(width: Space.s3),
          GoButton(icon: Ico.refreshCw, variant: ButtonVariant.ghost, tooltip: 'Refresh now (Alt+R)', onPressed: () => ref.invalidate(pollTickProvider)),
        ],
      ),
    );
  }
}

class _StaleBanner extends ConsumerWidget {
  const _StaleBanner();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final health = ref.watch(connectionProvider);
    if (!health.stale) return const SizedBox.shrink();
    final t = context.tokens;
    final since = health.lastOk == null ? '' : ' Showing data from ${hhmm(health.lastOk!)}.';
    return Semantics(
      liveRegion: true,
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: Space.s6, vertical: Space.s2),
        decoration: BoxDecoration(
          color: t.warningBg,
          border: Border(bottom: BorderSide(color: t.warningBorder)),
        ),
        child: Row(
          children: [
            Icon(Ico.triangleAlert, size: 14, color: t.warning),
            const SizedBox(width: Space.s2),
            Expanded(
              child: Text('Cannot reach the GoOps server; retrying every 10 s.$since', style: Typo.label.copyWith(color: t.warning)),
            ),
          ],
        ),
      ),
    );
  }
}

/// Scrollable, centered page body with the content width and paddings.
class PageBody extends StatelessWidget {
  /// Creates the body.
  const PageBody({super.key, required this.children});

  /// Page sections.
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final compact = context.sizeClass == SizeClass.compact;
    return SingleChildScrollView(
      padding: EdgeInsets.fromLTRB(compact ? Space.s4 : Space.s6, compact ? Space.s5 : Space.s6, compact ? Space.s4 : Space.s6, Space.s7),
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: Shape.content),
          child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: children),
        ),
      ),
    );
  }
}

/// Error panel for a failed load, with retry.
class LoadError extends ConsumerWidget {
  /// Creates the panel for [error].
  const LoadError(this.error, {super.key});

  /// The failure.
  final Object error;

  @override
  Widget build(BuildContext context, WidgetRef ref) => Box(
    child: EmptyState(
      icon: Ico.cloudOff,
      title: 'Could not load this page',
      body: Failure.from(error).message,
      actions: [GoButton(label: 'Retry', icon: Ico.refreshCw, onPressed: () => ref.invalidate(pollTickProvider))],
    ),
  );
}
