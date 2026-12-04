import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/format.dart';
import '../../design_system/components.dart';
import '../../design_system/tokens.dart';
import '../fleet/fleet.dart';
import '../shell/app_shell.dart';
import 'probe_data.dart';

/// Monitoring. Question: "can I trust the results right now?" Shows the
/// Monitor Engine, the ICMP self-test and the probe breakers (ADR 0018, 0019).
class MonitoringScreen extends ConsumerWidget {
  /// Creates the screen.
  const MonitoringScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final t = context.tokens;
    final probe = ref.watch(probeProvider);
    final p = probe.value;
    final f = ref.watch(fleetProvider).value;
    Widget row(String k, Widget v, {String? help}) => Container(
      padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: Space.s3),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: t.borderSubtle)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(k, style: Typo.bodyStrong.copyWith(color: t.textPrimary)),
                if (help != null) ...[const SizedBox(height: 2), Text(help, style: Typo.meta.copyWith(color: t.textSecondary))],
              ],
            ),
          ),
          const SizedBox(width: Space.s4),
          v,
        ],
      ),
    );
    return PageBody(
      children: [
        PageHeader(
          title: 'Monitoring',
          subtitle: const Text('The probe that runs every check, and whether its results can be trusted.'),
          actions: [GoButton(label: 'Open devices', icon: Ico.server, onPressed: () => context.go('/devices'))],
        ),
        if (p == null && probe.hasError)
          LoadError(probe.error!)
        else
          Box(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const PanelHead('Probe status'),
                if (p == null)
                  const SkeletonRows(rows: 4)
                else ...[
                  row(
                    'Monitor Engine',
                    p.leader ? const StatusChip(StatusKind.online, label: 'Leader') : const StatusChip(StatusKind.unknown, label: 'Standby'),
                    help: p.leader
                        ? 'This server runs ${p.checks} checks${p.leaderSince == null ? '' : ' since ${absolute(p.leaderSince!)}'}.'
                        : 'Another server holds the engine lease; this one serves the API only.',
                  ),
                  row(
                    'ICMP self-test',
                    switch (p.icmpAvailable) {
                      true => const StatusChip(StatusKind.online, label: 'Available'),
                      false => const StatusChip(StatusKind.offline, label: 'Unavailable'),
                      null => const StatusChip(StatusKind.unknown, label: 'Pending'),
                    },
                    help: p.icmpAvailable == false
                        ? 'ICMP checks report error/icmp_unavailable and never mark devices down. See docs/runbooks/probe-network.md.'
                        : 'Echo to loopback every 10 min${p.icmpTestedAt == null ? '' : '; last ${ago(p.icmpTestedAt!).toLowerCase()}'}.',
                  ),
                  for (final b in p.breakers)
                    row(
                      '${b.dependency.toUpperCase()} breaker',
                      b.healthy
                          ? const StatusChip(StatusKind.online, label: 'Closed')
                          : StatusChip(StatusKind.degraded, label: b.state == 'open' ? 'Open' : 'Expired'),
                      help: b.healthy
                          ? 'Results trusted since ${absolute(b.since)}.'
                          : 'Since ${absolute(b.since)}: affected checks hold their state for 5 min, then become unknown (probe_degraded), never down.',
                    ),
                ],
              ],
            ),
          ),
        const SizedBox(height: Space.s5),
        Box(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const PanelHead('Coverage'),
              if (f == null)
                const SkeletonRows(rows: 2)
              else ...[
                row(
                  'Devices',
                  Text('${f.devices.length}', style: Typo.numeric.copyWith(color: t.textPrimary)),
                  help: 'Registered across ${f.networks.length} networks.',
                ),
                row(
                  'Without a recent result',
                  Text('${f.count(StatusKind.unknown)}', style: Typo.numeric.copyWith(color: t.textPrimary)),
                  help: 'Devices without checks, or whose checks have not reported for 3 intervals.',
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }
}
