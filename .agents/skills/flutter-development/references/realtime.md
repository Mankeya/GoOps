# Realtime sketch (reconnect + resync)

```dart
class RealtimeClient {
  RealtimeClient(this._connect, {Duration? maxBackoff})
      : _maxBackoff = maxBackoff ?? const Duration(seconds: 30);

  final WebSocketChannel Function() _connect;
  final Duration _maxBackoff;
  final _events = StreamController<Map<String, dynamic>>.broadcast();
  final _status = ValueNotifier<ConnectionStatus>(ConnectionStatus.connecting);
  final _rng = Random();
  StreamSubscription<dynamic>? _sub;
  int _attempt = 0;
  bool _closed = false;

  Stream<Map<String, dynamic>> get events => _events.stream;
  ValueListenable<ConnectionStatus> get status => _status;

  void start() {
    if (_closed) return;
    _status.value = ConnectionStatus.connecting;
    final channel = _connect();
    _sub = channel.stream.listen(
      (data) {
        if (_attempt != 0) _attempt = 0;
        _status.value = ConnectionStatus.live;
        _events.add(jsonDecode(data as String) as Map<String, dynamic>);
      },
      onError: (_) => _retry(),
      onDone: _retry,
    );
  }

  void _retry() {
    if (_closed) return;
    _status.value = ConnectionStatus.reconnecting; // UI shows stale banner
    final cap = min(_maxBackoff.inMilliseconds, 1000 * (1 << min(_attempt, 5)));
    _attempt++;
    Timer(Duration(milliseconds: _rng.nextInt(cap + 1)), start); // full jitter
  }

  Future<void> close() async {
    _closed = true;
    await _sub?.cancel();
    await _events.close();
  }
}
enum ConnectionStatus { connecting, live, reconnecting }
```
Needs imports: `dart:async`, `dart:convert`, `dart:math`, `package:flutter/foundation.dart`, `package:web_socket_channel/web_socket_channel.dart`. Treat as a sketch: adapt to the chosen state approach and handle the "live" transition on the first message or on handshake completion as the server defines.

## Rules
- After status returns to `live`: refetch snapshots via REST, then apply events newer than the snapshot.
- Batch events into the UI state on a timer (>= 250 ms) to avoid rebuild storms.
- Expose `status` to the UI (stale banner, "as of" timestamps).
- Unknown event `type`: ignore and log, never throw.
- Test: fake channel that drops and reconnects; assert stale banner appears and state resyncs.
