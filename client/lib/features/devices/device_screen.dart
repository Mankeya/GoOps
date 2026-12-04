import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/format.dart';
import '../../core/network.dart';
import '../../core/polling.dart';
import '../../design_system/components.dart';
import '../../design_system/data_table.dart';
import '../../design_system/tokens.dart';
import '../auth/session.dart';
import '../shell/app_shell.dart';
import 'device_actions.dart';
import 'device_data.dart';
import 'devices_screen.dart';
import 'latency_chart.dart';

/// Device. Question: "is this device healthy, and since when?"
class DeviceScreen extends ConsumerStatefulWidget {
  /// Creates the screen for device [id].
  const DeviceScreen({super.key, required this.id});

  /// Device id.
  final String id;

  @override
  ConsumerState<DeviceScreen> createState() => _DeviceScreenState();
}

class _DeviceScreenState extends ConsumerState<DeviceScreen> {
  HistoryRange _range = HistoryRange.h1;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final detail = ref.watch(deviceDetailProvider(widget.id));
    final admin = ref.watch(sessionProvider).value?.isAdmin ?? false;
    final dd = detail.value;
    final crumbs = Padding(
      padding: const EdgeInsets.only(bottom: Space.s3),
      child: Row(
        children: [
          GoLink('Devices', icon: Ico.chevronRight, onTap: () => context.go('/devices')),
          const SizedBox(width: 6),
          Text(dd?.device.name ?? '', style: Typo.mono.copyWith(color: t.textPrimary)),
        ],
      ),
    );
    if (dd == null) {
      final err = detail.error;
      return PageBody(
        children: [
          crumbs,
          if (err != null && Failure.from(err) is NotFoundFailure)
            Box(
              child: EmptyState(
                icon: Ico.circleHelp,
                title: 'Device not found',
                body: 'It may have been removed, or the link is wrong.',
                actions: [GoButton(label: 'Back to devices', onPressed: () => context.go('/devices'))],
              ),
            )
          else if (err != null)
            LoadError(err)
          else ...[
            const Skeleton(width: 240, height: 28),
            const SizedBox(height: Space.s5),
            const Box(child: SkeletonRows(rows: 6)),
          ],
        ],
      );
    }
    final d = dd.device;
    final compact = context.sizeClass == SizeClass.compact;
    final wide = context.sizeClass == SizeClass.expanded;

    final head = Padding(
      padding: const EdgeInsets.only(bottom: Space.s5),
      child: Flex(
        direction: compact ? Axis.vertical : Axis.horizontal,
        crossAxisAlignment: compact ? CrossAxisAlignment.stretch : CrossAxisAlignment.start,
        children: [
          Expanded(
            flex: compact ? 0 : 1,
            child: Row(
              children: [
                SizedBox(width: 40, height: 40, child: Icon(deviceIcon(d.typeKey), size: 20, color: t.textDisabled)),
                const SizedBox(width: Space.s3),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Wrap(
                        spacing: Space.s3,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          Text(d.name, style: Typo.titleMono.copyWith(color: t.textPrimary)),
                          StatusChip(d.status),
                          if (d.icmpBlocked) const GoBadge('ICMP blocked', tone: BadgeTone.info),
                        ],
                      ),
                      const SizedBox(height: Space.s1),
                      Text('${d.type} · ${d.host} · ${d.networkName}', style: Typo.body.copyWith(color: t.textSecondary)),
                    ],
                  ),
                ),
              ],
            ),
          ),
          if (compact) const SizedBox(height: Space.s3),
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              GoButton(
                label: 'Refresh',
                icon: Ico.refreshCw,
                onPressed: () {
                  ref.invalidate(pollTickProvider);
                  ref.invalidate(latencyProvider);
                },
              ),
              const SizedBox(width: Space.s2),
              DecoratedBox(
                decoration: BoxDecoration(
                  border: Border.all(color: t.borderSubtle),
                  borderRadius: BorderRadius.circular(Shape.radiusSm),
                ),
                child: DeviceActionsMenu(device: d, admin: admin, openDetails: false, size: 30),
              ),
            ],
          ),
        ],
      ),
    );

    final details = Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const PanelHead('Device details'),
          for (final (k, v) in <(String, Widget)>[
            ('Name', Text(d.name, style: Typo.mono.copyWith(color: t.textPrimary))),
            ('Address', Align(alignment: Alignment.centerLeft, child: CopyAddress(d.host))),
            ('Type', Text(d.type)),
            ('Network', Text(d.networkName)),
            ('Group', d.group.isEmpty ? Text('None', style: TextStyle(color: t.textSecondary)) : Align(alignment: Alignment.centerLeft, child: GoTag(d.group))),
            ('Method', Text(d.agent ? 'Agent' : 'Agentless checks')),
            ('Check defaults', Text('${every(d.intervalSeconds)} · timeout ${d.timeoutSeconds} s')),
            ('Added', Tooltip(message: absolute(d.createdAt), child: Text(date(d.createdAt)))),
            ('Updated', Tooltip(message: absolute(d.updatedAt), child: Text(ago(d.updatedAt)))),
          ])
            Container(
              padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: 10),
              decoration: BoxDecoration(
                border: Border(bottom: BorderSide(color: t.borderSubtle)),
              ),
              child: DefaultTextStyle(
                style: Typo.body.copyWith(color: t.textPrimary),
                child: compact
                    ? Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(k, style: Typo.body.copyWith(color: t.textSecondary)),
                          const SizedBox(height: 2),
                          v,
                        ],
                      )
                    : Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          SizedBox(
                            width: 136,
                            child: Text(k, style: Typo.body.copyWith(color: t.textSecondary)),
                          ),
                          const SizedBox(width: Space.s3),
                          Expanded(child: v),
                        ],
                      ),
              ),
            ),
        ],
      ),
    );

    final chartCheck = dd.chartCheck;
    final latency = Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          PanelHead(
            chartCheck == null ? 'Latency' : 'Latency · ${chartCheck.label}',
            trailing: Segmented<HistoryRange>(
              options: [for (final r in HistoryRange.values) (r, r.label)],
              value: _range,
              onChanged: (r) => setState(() => _range = r),
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(Space.s4),
            child: chartCheck == null
                ? const Caption('Add a check to this device to see its latency.')
                : ref
                      .watch(latencyProvider((chartCheck.id, _range)))
                      .when(
                        skipLoadingOnRefresh: true,
                        data: (s) => LatencyChart(
                          series: s,
                          icmp: chartCheck.isIcmp,
                          expectedGap: _range == HistoryRange.d7 ? const Duration(hours: 1) : Duration(seconds: chartCheck.intervalSeconds),
                        ),
                        loading: () => const Skeleton(height: 168),
                        error: (e, _) => Caption(Failure.from(e).message),
                      ),
          ),
        ],
      ),
    );

    final checks = Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          PanelHead('Checks', trailing: Caption('${dd.checks.where((c) => c.enabled).length} active')),
          GoTable(
            columns: const [
              GoColumn('Check', flex: 3),
              GoColumn('Interval', flex: 2, minClass: SizeClass.medium),
              GoColumn('Last result', flex: 2, alignEnd: true),
              GoColumn('Status', width: 112),
            ],
            empty: const EmptyState(
              icon: Ico.activity,
              title: 'No checks yet',
              body: 'This device is not monitored. Checks can be added through the API (POST /api/v1/devices/{id}/checks).',
            ),
            rows: [
              for (final c in dd.checks)
                GoRow(
                  cells: [
                    Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(c.label, style: Typo.bodyStrong.copyWith(color: t.textPrimary)),
                        Tooltip(
                          message: absolute(c.since),
                          child: Text(
                            [
                              if (c.reason.isNotEmpty && c.status != StatusKind.online) c.reason.replaceAll('_', ' '),
                              'since ${ago(c.since).toLowerCase()}',
                              if (c.flapping) 'flapping',
                            ].join(' · '),
                            style: Typo.meta.copyWith(color: c.flapping ? t.warning : t.textSecondary),
                          ),
                        ),
                      ],
                    ),
                    Text(every(c.intervalSeconds), style: Typo.body.copyWith(color: t.textSecondary)),
                    Text(ms(c.latencyMs), style: Typo.numeric.copyWith(color: t.textPrimary)),
                    StatusChip(c.enabled ? c.status : StatusKind.unknown, label: c.statusLabel),
                  ],
                ),
            ],
          ),
        ],
      ),
    );

    final changes = Box(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const PanelHead('Recent changes', trailing: Caption('state transitions')),
          ref
              .watch(transitionsProvider(widget.id))
              .when(
                skipLoadingOnRefresh: true,
                data: (items) => items.isEmpty
                    ? const Padding(padding: EdgeInsets.all(Space.s4), child: Caption('No state changes recorded yet.'))
                    : Column(
                        children: [
                          for (var i = 0; i < items.length; i++)
                            Container(
                              padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: Space.s3),
                              decoration: BoxDecoration(
                                border: i == items.length - 1 ? null : Border(bottom: BorderSide(color: t.borderSubtle)),
                              ),
                              child: Row(
                                children: [
                                  SizedBox(
                                    width: 96,
                                    child: Align(
                                      alignment: Alignment.centerLeft,
                                      child: StatusChip(
                                        items[i].to,
                                        label: switch (items[i].to) {
                                          StatusKind.online => 'Up',
                                          StatusKind.offline => 'Down',
                                          _ => 'Unknown',
                                        },
                                      ),
                                    ),
                                  ),
                                  const SizedBox(width: Space.s4),
                                  Expanded(
                                    child: Column(
                                      crossAxisAlignment: CrossAxisAlignment.start,
                                      children: [
                                        Text(items[i].check, style: Typo.bodyStrong.copyWith(color: t.textPrimary)),
                                        if (items[i].reason.isNotEmpty)
                                          Text(items[i].reason.replaceAll('_', ' '), style: Typo.meta.copyWith(color: t.textSecondary)),
                                      ],
                                    ),
                                  ),
                                  Tooltip(
                                    message: absolute(items[i].at),
                                    child: Text(ago(items[i].at), style: Typo.numeric.copyWith(color: t.textSecondary)),
                                  ),
                                ],
                              ),
                            ),
                        ],
                      ),
                loading: () => const SkeletonRows(rows: 2),
                error: (e, _) => Padding(padding: const EdgeInsets.all(Space.s4), child: Caption(Failure.from(e).message)),
              ),
        ],
      ),
    );

    final right = Column(
      children: [
        latency,
        const SizedBox(height: Space.s5),
        checks,
        const SizedBox(height: Space.s5),
        changes,
      ],
    );
    return PageBody(
      children: [
        crumbs,
        head,
        if (wide)
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(flex: 5, child: details),
              const SizedBox(width: Space.s5),
              Expanded(flex: 7, child: right),
            ],
          )
        else ...[
          details,
          const SizedBox(height: Space.s5),
          right,
        ],
      ],
    );
  }
}
