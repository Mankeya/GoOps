import 'package:material_ui/material_ui.dart';

import 'tokens.dart';

/// Builds the app theme from the tokens. Material is the base, restyled so
/// the app is not stock: no splash, flat surfaces, token colors only.
ThemeData buildTheme(Brightness brightness) {
  final t = brightness == Brightness.dark ? GoOpsColors.dark : GoOpsColors.light;
  final scheme = ColorScheme(
    brightness: brightness,
    primary: t.textPrimary,
    onPrimary: t.bgSurface,
    secondary: t.accent,
    onSecondary: t.accentOn,
    error: t.danger,
    onError: t.bgSurface,
    surface: t.bgSurface,
    onSurface: t.textPrimary,
    outline: t.borderStrong,
    outlineVariant: t.borderSubtle,
  );
  const radiusSm = BorderRadius.all(Radius.circular(Shape.radiusSm));
  const radiusMd = BorderRadius.all(Radius.circular(Shape.radiusMd));
  return ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: scheme,
    fontFamily: 'Inter',
    scaffoldBackgroundColor: t.bgCanvas,
    canvasColor: t.bgCanvas,
    dividerColor: t.borderSubtle,
    splashFactory: NoSplash.splashFactory,
    highlightColor: Colors.transparent,
    hoverColor: t.bgHover,
    focusColor: t.bgHover,
    textTheme: TextTheme(
      bodyMedium: Typo.body.copyWith(color: t.textPrimary),
      bodyLarge: Typo.body.copyWith(color: t.textPrimary),
      bodySmall: Typo.meta.copyWith(color: t.textSecondary),
      titleMedium: Typo.heading.copyWith(color: t.textPrimary),
      labelLarge: Typo.label.copyWith(color: t.textPrimary),
    ),
    textSelectionTheme: TextSelectionThemeData(cursorColor: t.textPrimary, selectionColor: t.accentSubtle),
    tooltipTheme: TooltipThemeData(
      decoration: BoxDecoration(color: t.textPrimary, borderRadius: radiusSm),
      textStyle: Typo.meta.copyWith(color: t.bgSurface),
      waitDuration: const Duration(milliseconds: 400),
    ),
    dialogTheme: DialogThemeData(
      backgroundColor: t.bgRaised,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: radiusMd,
        side: BorderSide(color: t.borderSubtle),
      ),
      elevation: 0,
    ),
    popupMenuTheme: PopupMenuThemeData(
      color: t.bgRaised,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: radiusMd,
        side: BorderSide(color: t.borderSubtle),
      ),
      textStyle: Typo.body.copyWith(color: t.textPrimary),
    ),
    drawerTheme: DrawerThemeData(backgroundColor: t.bgSurface, scrimColor: t.scrim, width: Shape.sidebar, shape: const RoundedRectangleBorder(), elevation: 0),
    inputDecorationTheme: InputDecorationTheme(
      isDense: true,
      filled: true,
      fillColor: t.bgSurface,
      hintStyle: Typo.body.copyWith(color: t.textDisabled),
      contentPadding: const EdgeInsets.symmetric(horizontal: Space.s3, vertical: 10),
      border: OutlineInputBorder(
        borderRadius: radiusSm,
        borderSide: BorderSide(color: t.borderStrong),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: radiusSm,
        borderSide: BorderSide(color: t.borderStrong),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: radiusSm,
        borderSide: BorderSide(color: t.textSecondary),
      ),
      errorBorder: OutlineInputBorder(
        borderRadius: radiusSm,
        borderSide: BorderSide(color: t.danger),
      ),
      focusedErrorBorder: OutlineInputBorder(
        borderRadius: radiusSm,
        borderSide: BorderSide(color: t.danger),
      ),
      errorStyle: Typo.meta.copyWith(color: t.danger),
    ),
    scrollbarTheme: ScrollbarThemeData(thumbColor: WidgetStatePropertyAll(t.borderStrong), thickness: const WidgetStatePropertyAll(6)),
    extensions: [t],
  );
}
