import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

/// Light or dark, starting from the platform setting. The choice is kept for
/// the session only: the web client stores nothing in the browser (ADR 0009).
class ThemeModeNotifier extends Notifier<ThemeMode> {
  @override
  ThemeMode build() => ThemeMode.system;

  /// Switches to the other theme, resolved against the platform [current].
  void toggle(Brightness current) => state = current == Brightness.dark ? ThemeMode.light : ThemeMode.dark;
}

/// Current theme mode.
final themeModeProvider = NotifierProvider<ThemeModeNotifier, ThemeMode>(ThemeModeNotifier.new);
