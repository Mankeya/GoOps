# Responsive and adaptive helpers

```dart
enum WindowClass { compact, medium, expanded }

WindowClass windowClassOf(double width) {
  if (width < 600) return WindowClass.compact;
  if (width < 840) return WindowClass.medium;
  return WindowClass.expanded;
}

class Adaptive extends StatelessWidget {
  const Adaptive({
    super.key,
    required this.compact,
    this.medium,
    required this.expanded,
  });
  final WidgetBuilder compact;
  final WidgetBuilder? medium;
  final WidgetBuilder expanded;

  @override
  Widget build(BuildContext context) {
    final width = MediaQuery.sizeOf(context).width;
    switch (windowClassOf(width)) {
      case WindowClass.compact:
        return compact(context);
      case WindowClass.medium:
        return (medium ?? expanded)(context);
      case WindowClass.expanded:
        return expanded(context);
    }
  }
}
```
Navigation: compact -> `NavigationBar`, medium -> `NavigationRail`, expanded -> persistent sidebar. Same destinations list drives all three.

Content width: wrap page bodies in `Center` + `ConstrainedBox(maxWidth: token)` for expanded screens.

Checks before done: run the app at 360x800, 768x1024 and 1280x800; text scale 2.0; verify no overflow warnings in debug console.
