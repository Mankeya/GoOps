import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

/// Poll interval for live data (the minimum check interval, ADR 0009).
const pollInterval = Duration(seconds: 10);

/// Emits a tick every [pollInterval] while the app is visible. Polling stops
/// while the tab or window is hidden and resumes with an immediate tick.
/// Live providers watch it; history charts do not.
final pollTickProvider = StreamProvider<int>((ref) {
  final controller = StreamController<int>();
  var tick = 0;
  Timer? timer;
  void start() {
    timer?.cancel();
    timer = Timer.periodic(pollInterval, (_) => controller.add(++tick));
  }

  final listener = AppLifecycleListener(
    onHide: () => timer?.cancel(),
    onShow: () {
      controller.add(++tick);
      start();
    },
  );
  controller.add(tick);
  start();
  ref.onDispose(() {
    timer?.cancel();
    listener.dispose();
    unawaited(controller.close());
  });
  return controller.stream;
});

/// Wall clock that rebuilds every second, for "updated N s ago".
final clockProvider = StreamProvider<DateTime>((ref) => Stream.periodic(const Duration(seconds: 1), (_) => DateTime.now()));
