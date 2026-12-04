import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/format.dart';
import '../../design_system/components.dart';
import '../../design_system/tokens.dart';
import '../auth/session.dart';
import '../devices/add_device_dialog.dart';
import '../fleet/fleet.dart';
import '../monitoring/probe_data.dart';
import '../shell/app_shell.dart';

/// Overview. Question: "is anything broken right now?" Problems first,
/// healthy state quiet. Primary action: Add device (admins).
class OverviewScreen extends ConsumerWidget {
  /// Creates the screen.
  const OverviewScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final fleet = ref.watch(fleetProvider);
    final user = ref.watch(sessionProvider).value;
    final f = fleet.value;
    return PageBody(
      children: [
        PageHeader(
          title: 'Overview',
          subtitle: Text(f == null ? 'Loading…' : '${f.networks.length} ${f.networks.length == 1 ? 'network' : 'networks'} · ${f.devices.length} devices'),
          actions: [
            if (user?.isAdmin ?? false) GoButton(label: 'Add device', icon: Ico.plus, variant: ButtonVariant.primary, onPressed: () => showAddDevice(context)),
          ],
        ),
        if (f == null && fleet.hasError)
          LoadError(fleet.error!)
        else ...[
          _Kpis(f),
          const SizedBox(height: Space.s6),
          _NeedsAttention(f),
          const SizedBox(height: Space.s6),
          _TwoPanels(left: _Networks(f), right: const _ProbePanel()),
        ],
      ],
    );
  }
}

class _Kpis extends StatelessWidget {
  const _Kpis(this.f);
  final Fleet? f;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final total = f?.devices.length ?? 0;
    final up = f?.count(StatusKind.online) ?? 0;
    final down = f?.count(StatusKind.offline) ?? 0;
    final unknown = f?.count(StatusKind.unknown) ?? 0;
    final blocked = f?.devices.where((d) => d.icmpBlocked).length ?? 0;
    final pct = total == 0 ? '—' : (100 * up / total).toStringAsFixed(1);
    final tiles = [
      ('Devices', '$total', null, '${f?.networks.length ?? 0} networks', false),
      ('Online', '$up', '/ $total', '$pct % of devices${blocked > 0 ? ' · $blocked ICMP blocked' : ''}', false),
      ('Offline', '$down', null, down == 0 ? 'Nothing down' : 'Confirmed down', down > 0),
      ('Unknown', '$unknown', null, unknown == 0 ? 'All devices reporting' : 'No checks or no recent result', false),
    ];
    final compact = context.sizeClass != SizeClass.expanded;
    Widget tile(int i) {
      final (label, value, suffix, foot, bad) = tiles[i];
      final right = compact ? i.isEven : i < 3;
      final bottom = compact && i < 2;
      return Container(
        padding: const EdgeInsets.all(Space.s4),
        decoration: BoxDecoration(
          border: Border(
            right: right ? BorderSide(color: t.borderSubtle) : BorderSide.none,
            bottom: bottom ? BorderSide(color: t.borderSubtle) : BorderSide.none,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label, style: Typo.caption.copyWith(color: t.textSecondary)),
            const SizedBox(height: Space.s2),
            f == null
                ? const Skeleton(width: 56, height: 32)
                : Text.rich(
                    TextSpan(
                      children: [
                        TextSpan(
                          text: value,
                          style: Typo.kpi.copyWith(color: bad ? t.danger : t.textPrimary),
                        ),
                        if (suffix != null)
                          TextSpan(
                            text: ' $suffix',
                            style: Typo.bodyStrong.copyWith(color: t.textSecondary),
                          ),
                      ],
                    ),
                  ),
            const SizedBox(height: Space.s1),
            Text(
              foot,
              style: Typo.meta.copyWith(color: t.textSecondary),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ],
        ),
      );
    }

    return Box(
      child: compact
          ? Column(
              children: [
                Row(
                  children: [
                    Expanded(child: tile(0)),
                    Expanded(child: tile(1)),
                  ],
                ),
                Row(
                  children: [
                    Expanded(child: tile(2)),
                    Expanded(child: tile(3)),
                  ],
                ),
              ],
            )
          : IntrinsicHeight(
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [for (var i = 0; i < 4; i++) Expanded(child: tile(i))],
              ),
            ),
    );
  }
}

class _NeedsAttention extends StatelessWidget {
  const _NeedsAttention(this.f);
  final Fleet? f;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final problems = (f?.devices ?? const <DeviceView>[]).where((d) => d.status != StatusKind.online).toList()
      ..sort((a, b) => a.status == b.status ? b.updatedAt.compareTo(a.updatedAt) : (a.status == StatusKind.offline ? -1 : 1));
    final wide = context.sizeClass == SizeClass.expanded;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SectionHead(
          'Needs attention',
          count: f == null ? null : problems.length,
          trailing: GoLink('All devices', onTap: () => context.go('/devices')),
        ),
        Box(
          child: f == null
              ? const SkeletonRows(rows: 3)
              : problems.isEmpty
              ? Padding(
                  padding: const EdgeInsets.all(Space.s4),
                  child: Row(
                    children: [
                      Icon(Ico.circleCheck, size: 14, color: t.success),
                      const SizedBox(width: Space.s2),
                      Text('Every device with checks is up.', style: Typo.body.copyWith(color: t.textSecondary)),
                    ],
                  ),
                )
              : Column(
                  children: [
                    for (var i = 0; i < problems.length && i < 8; i++)
                      Hoverable(
                        onTap: () => context.go('/devices/${problems[i].id}'),
                        semanticLabel: '${problems[i].name}, ${problems[i].status.name}',
                        builder: (context, hover) {
                          final d = problems[i];
                          return Container(
                            padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: Space.s3),
                            decoration: BoxDecoration(
                              color: hover ? t.bgHover : null,
                              border: i == problems.length - 1 || i == 7 ? null : Border(bottom: BorderSide(color: t.borderSubtle)),
                            ),
                            child: Row(
                              children: [
                                SizedBox(
                                  width: 96,
                                  child: Align(
                                    alignment: Alignment.centerLeft,
                                    child: d.status == StatusKind.offline ? const GoBadge('Offline', tone: BadgeTone.critical) : const GoBadge('Unknown'),
                                  ),
                                ),
                                const SizedBox(width: Space.s4),
                                Expanded(
                                  child: Column(
                                    crossAxisAlignment: CrossAxisAlignment.start,
                                    children: [
                                      Text.rich(
                                        TextSpan(
                                          children: [
                                            TextSpan(
                                              text: d.status == StatusKind.offline ? 'Device unreachable' : 'No recent result',
                                              style: Typo.bodyStrong.copyWith(color: t.textPrimary),
                                            ),
                                            TextSpan(
                                              text: ' · ${d.name}',
                                              style: Typo.mono.copyWith(color: t.textSecondary),
                                            ),
                                          ],
                                        ),
                                      ),
                                      const SizedBox(height: 2),
                                      Text('${d.host} · ${d.type}', style: Typo.meta.copyWith(color: t.textSecondary)),
                                    ],
                                  ),
                                ),
                                if (wide) ...[
                                  SizedBox(
                                    width: 140,
                                    child: Text(d.networkName, style: Typo.body.copyWith(color: t.textSecondary)),
                                  ),
                                  SizedBox(
                                    width: 112,
                                    child: Tooltip(
                                      message: absolute(d.updatedAt),
                                      child: Text(ago(d.updatedAt), style: Typo.numeric.copyWith(color: t.textSecondary)),
                                    ),
                                  ),
                                ],
                                Icon(Ico.chevronRight, size: 14, color: t.textSecondary),
                              ],
                            ),
                          );
                        },
                      ),
                  ],
                ),
        ),
      ],
    );
  }
}

class _TwoPanels extends StatelessWidget {
  const _TwoPanels({required this.left, required this.right});
  final Widget left;
  final Widget right;

  @override
  Widget build(BuildContext context) => context.sizeClass == SizeClass.expanded
      ? Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(flex: 7, child: left),
            const SizedBox(width: Space.s5),
            Expanded(flex: 5, child: right),
          ],
        )
      : Column(
          children: [
            left,
            const SizedBox(height: Space.s5),
            right,
          ],
        );
}

class _Networks extends StatelessWidget {
  const _Networks(this.f);
  final Fleet? f;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          PanelHead('Status by network', trailing: GoLink('Networks', onTap: () => context.go('/networks'))),
          if (f == null)
            const SkeletonRows(rows: 2)
          else if (f!.networks.isEmpty)
            const Padding(padding: EdgeInsets.all(Space.s4), child: Caption('No networks yet.'))
          else
            Padding(
              padding: const EdgeInsets.all(Space.s4),
              child: Column(
                children: [
                  for (final n in f!.networks) ...[
                    _NetworkBar(name: n.name, devices: f!.inNetwork(n.id), onTap: () => context.go('/devices?network=${n.id}')),
                    if (n != f!.networks.last) const SizedBox(height: Space.s4),
                  ],
                  const SizedBox(height: Space.s4),
                  Wrap(
                    spacing: Space.s4,
                    runSpacing: Space.s1,
                    children: [
                      for (final (c, l) in [(t.success, 'Online'), (t.danger, 'Offline'), (t.borderStrong, 'Unknown')])
                        Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Container(
                              width: 8,
                              height: 8,
                              decoration: BoxDecoration(color: c, borderRadius: BorderRadius.circular(1)),
                            ),
                            const SizedBox(width: 6),
                            Text(l, style: Typo.meta.copyWith(color: t.textSecondary)),
                          ],
                        ),
                    ],
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

class _NetworkBar extends StatelessWidget {
  const _NetworkBar({required this.name, required this.devices, required this.onTap});
  final String name;
  final List<DeviceView> devices;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final up = devices.where((d) => d.status == StatusKind.online).length;
    final down = devices.where((d) => d.status == StatusKind.offline).length;
    final unknown = devices.length - up - down;
    return Hoverable(
      onTap: onTap,
      semanticLabel: '$name: $up online, $down offline, $unknown unknown',
      builder: (context, hover) => Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  name,
                  style: Typo.bodyStrong.copyWith(color: t.textPrimary, decoration: hover ? TextDecoration.underline : null),
                ),
              ),
              Expanded(
                child: Text(
                  textAlign: TextAlign.end,
                  '$up / ${devices.length} online',
                  style: Typo.numericSmall.copyWith(color: t.textSecondary),
                  overflow: TextOverflow.ellipsis,
                ),
              ),
            ],
          ),
          const SizedBox(height: Space.s2),
          ClipRRect(
            borderRadius: BorderRadius.circular(1),
            child: SizedBox(
              height: 12,
              child: devices.isEmpty
                  ? Container(color: t.bgSelected)
                  : Row(
                      children: [
                        if (up > 0)
                          Expanded(
                            flex: up,
                            child: Container(color: t.success),
                          ),
                        if (down > 0) ...[
                          if (up > 0) const SizedBox(width: 2),
                          Expanded(
                            flex: down,
                            child: Container(color: t.danger),
                          ),
                        ],
                        if (unknown > 0) ...[
                          if (up + down > 0) const SizedBox(width: 2),
                          Expanded(
                            flex: unknown,
                            child: Container(color: t.borderStrong),
                          ),
                        ],
                      ],
                    ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ProbePanel extends ConsumerWidget {
  const _ProbePanel();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final t = context.tokens;
    final p = ref.watch(probeProvider).value;
    Widget row(String title, String sub, Widget trailing) => Container(
      padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: Space.s3),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: t.borderSubtle)),
      ),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: Typo.mono.copyWith(fontWeight: FontWeight.w500, color: t.textPrimary),
                ),
                Text(sub, style: Typo.meta.copyWith(color: t.textSecondary)),
              ],
            ),
          ),
          trailing,
        ],
      ),
    );
    return Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          PanelHead('Probe', trailing: GoLink('Details', onTap: () => context.go('/monitoring'))),
          if (p == null)
            const SkeletonRows(rows: 3)
          else ...[
            row(
              'monitor-engine',
              p.leader ? '${p.checks} checks · leader since ${p.leaderSince == null ? '—' : hhmm(p.leaderSince!)}' : 'Another server runs the checks',
              p.leader ? const StatusChip(StatusKind.online, label: 'Running') : const StatusChip(StatusKind.unknown, label: 'Standby'),
            ),
            row('icmp', p.icmpTestedAt == null ? 'Self-test pending' : 'Self-test ${ago(p.icmpTestedAt!).toLowerCase()}', switch (p.icmpAvailable) {
              true => const StatusChip(StatusKind.online, label: 'Available'),
              false => const StatusChip(StatusKind.offline, label: 'Unavailable'),
              null => const StatusChip(StatusKind.unknown, label: 'Pending'),
            }),
            for (final b in p.breakers)
              row(
                '${b.dependency} breaker',
                'Since ${hhmm(b.since)}',
                b.healthy
                    ? const StatusChip(StatusKind.online, label: 'Closed')
                    : StatusChip(StatusKind.degraded, label: b.state == 'open' ? 'Open' : 'Expired'),
              ),
          ],
        ],
      ),
    );
  }
}
