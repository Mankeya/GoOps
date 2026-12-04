import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../api/go_ops_api.dart' as api;
import '../../core/network.dart';
import '../../core/polling.dart';
import '../../design_system/components.dart';
import '../fleet/fleet.dart';

/// A check as the device screen shows it.
class CheckView {
  /// Creates the view.
  const CheckView({
    required this.id,
    required this.label,
    required this.isIcmp,
    required this.intervalSeconds,
    required this.status,
    required this.reason,
    required this.latencyMs,
    required this.since,
    required this.flapping,
    required this.enabled,
  });

  /// Id.
  final String id;

  /// "ICMP ping", "TCP 5432", "HTTPS :443 /health".
  final String label;

  /// ICMP check (latency is a round-trip time).
  final bool isIcmp;

  /// Interval.
  final int intervalSeconds;

  /// Confirmed state.
  final StatusKind status;

  /// Reason of the state, e.g. `refused` (empty when up).
  final String reason;

  /// Latency of the last result.
  final double? latencyMs;

  /// Since when the state holds.
  final DateTime since;

  /// Flapping (ADR 0017).
  final bool flapping;

  /// Disabled checks are not run.
  final bool enabled;

  /// "Passing" / "Failing" / "Unknown" / "Paused".
  String get statusLabel => !enabled
      ? 'Paused'
      : switch (status) {
          StatusKind.online => 'Passing',
          StatusKind.offline => 'Failing',
          StatusKind.degraded => 'Warning',
          StatusKind.unknown => 'Unknown',
        };
}

/// A device with its checks.
class DeviceDetail {
  /// Creates the detail.
  const DeviceDetail(this.device, this.checks);

  /// The device.
  final DeviceView device;

  /// Its checks, ICMP first.
  final List<CheckView> checks;

  /// The check whose latency the chart shows (ICMP first).
  CheckView? get chartCheck => checks.isEmpty ? null : checks.first;
}

String _checkLabel(api.Check c) => switch (c.type) {
  api.CheckType.icmp => 'ICMP ping',
  api.CheckType.tcp => 'TCP ${c.port ?? ''}',
  api.CheckType.http => '${(c.scheme?.value ?? 'http').toUpperCase()} :${c.port ?? ''} ${c.path ?? '/'}',
};

/// Maps a check DTO.
CheckView mapCheck(api.Check c) => CheckView(
  id: c.id,
  label: _checkLabel(c),
  isIcmp: c.type == api.CheckType.icmp,
  intervalSeconds: c.intervalSeconds,
  status: switch (c.state.status) {
    api.CheckStatus.up => StatusKind.online,
    api.CheckStatus.down => StatusKind.offline,
    api.CheckStatus.unknown => StatusKind.unknown,
  },
  reason: c.state.reason?.value ?? '',
  latencyMs: c.state.latencyMs?.toDouble(),
  since: c.state.since,
  flapping: c.state.flapping,
  enabled: c.enabled,
);

/// One device with checks; refreshed on every poll tick.
final deviceDetailProvider = FutureProvider.family<DeviceDetail, String>((ref, id) async {
  ref.watch(pollTickProvider);
  final a = ref.watch(apiProvider);
  try {
    final d = await a.devices.getDevice(deviceId: id);
    final net = await a.networks.getNetwork(networkId: d.networkId);
    final checks = (await a.checks.listDeviceChecks(deviceId: id, limit: 100)).items.map(mapCheck).toList()
      ..sort((x, y) => (x.isIcmp ? 0 : 1).compareTo(y.isIcmp ? 0 : 1));
    return DeviceDetail(mapDevice(d, {net.id: net.name}), checks);
  } on Object catch (e) {
    throw Failure.from(e);
  }
});

/// Chart ranges: raw results up to 48 h, hourly rollups beyond (ADR 0009).
enum HistoryRange {
  /// Last hour, raw results.
  h1('1h', Duration(hours: 1)),

  /// Last 24 hours, raw results.
  h24('24h', Duration(hours: 24)),

  /// Last 7 days, hourly rollups.
  d7('7d', Duration(days: 7));

  const HistoryRange(this.label, this.span);

  /// Button label.
  final String label;

  /// Window length.
  final Duration span;
}

/// A latency series; null values are gaps (failed runs or no data).
class LatencySeries {
  /// Creates a series.
  const LatencySeries({required this.from, required this.to, required this.points, required this.lastMs, required this.lossPct});

  /// Window start.
  final DateTime from;

  /// Window end.
  final DateTime to;

  /// Time and latency (null = gap).
  final List<(DateTime, double?)> points;

  /// Last latency.
  final double? lastMs;

  /// Mean loss in the window (ICMP), if known.
  final double? lossPct;
}

/// History of one check for a range; loaded on range change, not polled.
final latencyProvider = FutureProvider.family<LatencySeries, (String, HistoryRange)>((ref, arg) async {
  final (checkId, range) = arg;
  final a = ref.watch(apiProvider);
  final to = DateTime.now().toUtc();
  final from = to.subtract(range.span);
  try {
    if (range == HistoryRange.d7) {
      final items = (await a.checks.listCheckRollups(checkId: checkId, from: from.toIso8601String(), to: to.toIso8601String())).items;
      final losses = items.map((r) => r.lossAvgPct).whereType<num>().toList();
      final points = [for (final r in items) (r.bucket, r.latencyAvgMs?.toDouble())];
      return LatencySeries(
        from: from,
        to: to,
        points: points,
        lastMs: points.isEmpty ? null : points.last.$2,
        lossPct: losses.isEmpty ? null : losses.reduce((x, y) => x + y) / losses.length,
      );
    }
    final points = <(DateTime, double?)>[];
    final losses = <num>[];
    String? cursor;
    do {
      final page = await a.checks.listCheckResults(checkId: checkId, from: from.toIso8601String(), to: to.toIso8601String(), limit: 1000, cursor: cursor);
      for (final r in page.items) {
        points.add((r.at, r.outcome == api.CheckOutcome.ok ? r.latencyMs?.toDouble() : null));
        if (r.lossPct != null) losses.add(r.lossPct!);
      }
      cursor = page.nextCursor;
    } while (cursor != null && points.length < 20000);
    points.sort((x, y) => x.$1.compareTo(y.$1)); // results come newest first
    return LatencySeries(
      from: from,
      to: to,
      points: points,
      lastMs: points.isEmpty ? null : points.last.$2,
      lossPct: losses.isEmpty ? null : losses.reduce((x, y) => x + y) / losses.length,
    );
  } on Object catch (e) {
    throw Failure.from(e);
  }
});

/// A state change of one of the device's checks.
class TransitionView {
  /// Creates the view.
  const TransitionView(this.at, this.check, this.to, this.reason);

  /// When.
  final DateTime at;

  /// Check label.
  final String check;

  /// New state.
  final StatusKind to;

  /// Reason word.
  final String reason;
}

/// Latest state changes across the device's checks (10 per check, newest first).
final transitionsProvider = FutureProvider.family<List<TransitionView>, String>((ref, deviceId) async {
  final detail = await ref.watch(deviceDetailProvider(deviceId).future);
  final a = ref.watch(apiProvider);
  try {
    final all = <TransitionView>[];
    for (final c in detail.checks) {
      final items = (await a.checks.listCheckTransitions(checkId: c.id, limit: 10)).items;
      all.addAll(
        items.map(
          (t) => TransitionView(t.at, c.label, switch (t.to) {
            api.CheckStatus.up => StatusKind.online,
            api.CheckStatus.down => StatusKind.offline,
            api.CheckStatus.unknown => StatusKind.unknown,
          }, t.reason?.value ?? ''),
        ),
      );
    }
    all.sort((x, y) => y.at.compareTo(x.at));
    return all.take(10).toList();
  } on Object catch (e) {
    throw Failure.from(e);
  }
});
