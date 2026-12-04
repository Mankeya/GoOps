import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network.dart';
import '../../core/polling.dart';

/// State of a probe circuit breaker (ADR 0019).
class BreakerView {
  /// Creates the view.
  const BreakerView(this.dependency, this.state, this.since);

  /// `dns` or `icmp`.
  final String dependency;

  /// `closed`, `open` or `expired`.
  final String state;

  /// Since when.
  final DateTime since;

  /// Whether results are trusted.
  bool get healthy => state == 'closed';
}

/// Probe status of the answering server (GET /api/v1/probe).
class ProbeView {
  /// Creates the view.
  const ProbeView({
    required this.leader,
    required this.leaderSince,
    required this.checks,
    required this.icmpAvailable,
    required this.icmpTestedAt,
    required this.breakers,
  });

  /// This process runs the Monitor Engine.
  final bool leader;

  /// Since when it leads.
  final DateTime? leaderSince;

  /// Checks scheduled.
  final int checks;

  /// ICMP self-test result (null before the first test).
  final bool? icmpAvailable;

  /// Last self-test.
  final DateTime? icmpTestedAt;

  /// Breakers.
  final List<BreakerView> breakers;
}

/// Probe status; refreshed on every poll tick.
final probeProvider = FutureProvider<ProbeView>((ref) async {
  ref.watch(pollTickProvider);
  try {
    final p = await ref.watch(apiProvider).probe.getProbeStatus();
    return ProbeView(
      leader: p.leader,
      leaderSince: p.leaderSince,
      checks: p.checks,
      icmpAvailable: p.icmpAvailable,
      icmpTestedAt: p.icmpTestedAt,
      breakers: [for (final b in p.breakers) BreakerView(b.dependency.value, b.state.value, b.since)],
    );
  } on Object catch (e) {
    throw Failure.from(e);
  }
});
