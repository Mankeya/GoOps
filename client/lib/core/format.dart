/// Formatting helpers: relative times with absolute fallbacks, latency.
library;

const _months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

String _two(int v) => v.toString().padLeft(2, '0');

/// Local time `HH:mm`.
String hhmm(DateTime t) {
  final l = t.toLocal();
  return '${_two(l.hour)}:${_two(l.minute)}';
}

/// Local absolute time, e.g. `Dec 3, 2026 20:09` (shown in tooltips).
String absolute(DateTime t) {
  final l = t.toLocal();
  return '${_months[l.month - 1]} ${l.day}, ${l.year} ${hhmm(l)}';
}

/// Local date, e.g. `Dec 3, 2026`.
String date(DateTime t) {
  final l = t.toLocal();
  return '${_months[l.month - 1]} ${l.day}, ${l.year}';
}

/// Relative time: `Now`, `42 s ago`, `12 min ago`, `3 h ago`, `Yesterday 14:02`, then a date.
String ago(DateTime t, [DateTime? now]) {
  final n = now ?? DateTime.now();
  final d = n.difference(t);
  if (d.inSeconds < 5) return 'Now';
  if (d.inSeconds < 60) return '${d.inSeconds} s ago';
  if (d.inMinutes < 60) return '${d.inMinutes} min ago';
  if (d.inHours < 24) return '${d.inHours} h ago';
  if (d.inHours < 48) return 'Yesterday ${hhmm(t)}';
  return date(t);
}

/// Duration as `12 min`, `3 h 5 min`, `2 d 4 h`.
String span(Duration d) {
  if (d.inMinutes < 1) return '${d.inSeconds} s';
  if (d.inHours < 1) return '${d.inMinutes} min';
  if (d.inDays < 1) return '${d.inHours} h ${d.inMinutes % 60} min';
  return '${d.inDays} d ${d.inHours % 24} h';
}

/// Latency: one decimal below 10 ms, whole numbers above; `—` when null.
String ms(double? v) => v == null ? '—' : '${v < 10 ? v.toStringAsFixed(1) : v.round()} ms';

/// Interval as `every 30 s` / `every 5 min`.
String every(int seconds) => seconds % 60 == 0 && seconds >= 60 ? 'every ${seconds ~/ 60} min' : 'every $seconds s';
