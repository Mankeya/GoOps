import 'package:material_ui/material_ui.dart';

/// Color tokens by role (docs/design/tokens.md). Screens read them through
/// `context.tokens`; they never use literal colors.
@immutable
class GoOpsColors extends ThemeExtension<GoOpsColors> {
  /// Creates a color set; use [light] or [dark].
  const GoOpsColors({
    required this.bgCanvas,
    required this.bgSurface,
    required this.bgRaised,
    required this.bgHover,
    required this.bgSelected,
    required this.borderSubtle,
    required this.borderStrong,
    required this.textPrimary,
    required this.textSecondary,
    required this.textDisabled,
    required this.accent,
    required this.accentHover,
    required this.accentSubtle,
    required this.accentOn,
    required this.success,
    required this.successBg,
    required this.successBorder,
    required this.warning,
    required this.warningBg,
    required this.warningBorder,
    required this.danger,
    required this.dangerBg,
    required this.dangerBorder,
    required this.info,
    required this.infoBg,
    required this.infoBorder,
    required this.focusRing,
    required this.overlayShadow,
    required this.scrim,
  });

  /// bg.canvas: page background.
  final Color bgCanvas;

  /// bg.surface: panels, sidebar, inputs.
  final Color bgSurface;

  /// bg.raised: menus and dialogs.
  final Color bgRaised;

  /// bg.hover: hovered rows and nav items.
  final Color bgHover;

  /// bg.selected: selected segment, avatar.
  final Color bgSelected;

  /// border.subtle: dividers and panel borders.
  final Color borderSubtle;

  /// border.strong: inputs and toasts.
  final Color borderStrong;

  /// text.primary.
  final Color textPrimary;

  /// text.secondary.
  final Color textSecondary;

  /// text.disabled: placeholders, inactive icons.
  final Color textDisabled;

  /// accent.base: chart lines, links of emphasis.
  final Color accent;

  /// accent.hover.
  final Color accentHover;

  /// accent.subtle.
  final Color accentSubtle;

  /// accent.on: text on accent.
  final Color accentOn;

  /// status.success.fg.
  final Color success;

  /// status.success.bg.
  final Color successBg;

  /// status.success.border.
  final Color successBorder;

  /// status.warning.fg.
  final Color warning;

  /// status.warning.bg.
  final Color warningBg;

  /// status.warning.border.
  final Color warningBorder;

  /// status.danger.fg.
  final Color danger;

  /// status.danger.bg.
  final Color dangerBg;

  /// status.danger.border.
  final Color dangerBorder;

  /// status.info.fg.
  final Color info;

  /// status.info.bg.
  final Color infoBg;

  /// status.info.border.
  final Color infoBorder;

  /// focus.ring.
  final Color focusRing;

  /// The one overlay shadow (menus, toasts, dialogs).
  final List<BoxShadow> overlayShadow;

  /// Scrim behind the compact navigation drawer and dialogs.
  final Color scrim;

  /// Light theme (warm gray neutrals, blue accent, muted status shades).
  static const light = GoOpsColors(
    bgCanvas: Color(0xFFFAFAF9),
    bgSurface: Color(0xFFFFFFFF),
    bgRaised: Color(0xFFFFFFFF),
    bgHover: Color(0xFFF5F5F4),
    bgSelected: Color(0xFFEFEEEC),
    borderSubtle: Color(0xFFE5E3E0),
    borderStrong: Color(0xFFD5D2CE),
    textPrimary: Color(0xFF1C1917),
    textSecondary: Color(0xFF5E5953),
    textDisabled: Color(0xFFA9A5A0),
    accent: Color(0xFF3A5FC7),
    accentHover: Color(0xFF2F50AD),
    accentSubtle: Color(0xFFEDF1FB),
    accentOn: Color(0xFFFFFFFF),
    success: Color(0xFF2F6B4F),
    successBg: Color(0xFFEEF3EF),
    successBorder: Color(0xFFCADBD0),
    warning: Color(0xFF85571A),
    warningBg: Color(0xFFF7F1E6),
    warningBorder: Color(0xFFE3D3B5),
    danger: Color(0xFFA3443B),
    dangerBg: Color(0xFFF8ECEA),
    dangerBorder: Color(0xFFE6C7C2),
    info: Color(0xFF3F5A9E),
    infoBg: Color(0xFFEEF1F7),
    infoBorder: Color(0xFFCCD5E8),
    focusRing: Color(0xFF3A5FC7),
    overlayShadow: [
      BoxShadow(color: Color(0x1F1C1917), blurRadius: 24, offset: Offset(0, 8)),
      BoxShadow(color: Color(0x141C1917), blurRadius: 2, offset: Offset(0, 1)),
    ],
    scrim: Color(0x59000000),
  );

  /// Dark theme, designed from the same roles (not an inversion).
  static const dark = GoOpsColors(
    bgCanvas: Color(0xFF161514),
    bgSurface: Color(0xFF1C1B1A),
    bgRaised: Color(0xFF242221),
    bgHover: Color(0xFF242221),
    bgSelected: Color(0xFF2C2A28),
    borderSubtle: Color(0xFF35322F),
    borderStrong: Color(0xFF46423E),
    textPrimary: Color(0xFFF3F1EE),
    textSecondary: Color(0xFFAAA49E),
    textDisabled: Color(0xFF6B6661),
    accent: Color(0xFF8AA6F2),
    accentHover: Color(0xFFA3B9F5),
    accentSubtle: Color(0xFF1E2640),
    accentOn: Color(0xFF0F1630),
    success: Color(0xFF86B89C),
    successBg: Color(0xFF1F2722),
    successBorder: Color(0xFF33443A),
    warning: Color(0xFFCDA96C),
    warningBg: Color(0xFF2A251C),
    warningBorder: Color(0xFF4A3F2C),
    danger: Color(0xFFD8897F),
    dangerBg: Color(0xFF2D201E),
    dangerBorder: Color(0xFF4E3531),
    info: Color(0xFF9DB0DA),
    infoBg: Color(0xFF20242F),
    infoBorder: Color(0xFF363F57),
    focusRing: Color(0xFF8AA6F2),
    overlayShadow: [
      BoxShadow(color: Color(0x73000000), blurRadius: 24, offset: Offset(0, 8)),
      BoxShadow(color: Color(0x4D000000), blurRadius: 2, offset: Offset(0, 1)),
    ],
    scrim: Color(0x59000000),
  );

  /// Named swatches for the design-token sheet, in display order.
  Map<String, Map<String, Color>> get groups => {
    'Background': {'bg.canvas': bgCanvas, 'bg.surface': bgSurface, 'bg.raised': bgRaised, 'bg.hover': bgHover, 'bg.selected': bgSelected},
    'Border & text': {
      'border.subtle': borderSubtle,
      'border.strong': borderStrong,
      'text.primary': textPrimary,
      'text.secondary': textSecondary,
      'text.disabled': textDisabled,
    },
    'Accent': {'accent.base': accent, 'accent.hover': accentHover, 'accent.subtle': accentSubtle, 'accent.on': accentOn, 'focus.ring': focusRing},
    'Status': {
      'success': success,
      'success.bg': successBg,
      'success.border': successBorder,
      'warning': warning,
      'warning.bg': warningBg,
      'warning.border': warningBorder,
      'danger': danger,
      'danger.bg': dangerBg,
      'danger.border': dangerBorder,
      'info': info,
      'info.bg': infoBg,
      'info.border': infoBorder,
    },
  };

  @override
  GoOpsColors copyWith() => this;

  @override
  GoOpsColors lerp(GoOpsColors? other, double t) => t < 0.5 || other == null ? this : other;
}

/// Space scale (4 px base).
abstract final class Space {
  /// 4
  static const s1 = 4.0;

  /// 8
  static const s2 = 8.0;

  /// 12
  static const s3 = 12.0;

  /// 16
  static const s4 = 16.0;

  /// 24
  static const s5 = 24.0;

  /// 32
  static const s6 = 32.0;

  /// 48
  static const s7 = 48.0;
}

/// Shape and layout tokens.
abstract final class Shape {
  /// radius.sm: controls.
  static const radiusSm = 4.0;

  /// radius.md: panels, menus.
  static const radiusMd = 8.0;

  /// Control height (buttons, inputs, nav items).
  static const control = 32.0;

  /// Table row height (comfortable density).
  static const row = 44.0;

  /// Top bar height.
  static const header = 52.0;

  /// Sidebar width.
  static const sidebar = 232.0;

  /// Maximum content width.
  static const content = 1200.0;
}

/// Motion tokens; zero when the platform asks for reduced motion.
abstract final class Motion {
  /// Controls (hover, press).
  static const fast = Duration(milliseconds: 120);

  /// Panels, toasts, drawer.
  static const base = Duration(milliseconds: 200);

  /// Easing for both.
  static const ease = Cubic(0.2, 0, 0, 1);
}

/// Window size classes (flutter-development §4).
enum SizeClass {
  /// < 600
  compact,

  /// 600-839
  medium,

  /// >= 840
  expanded;

  /// The class for a width in logical pixels.
  static SizeClass of(double width) => width < 600
      ? compact
      : width < 840
      ? medium
      : expanded;
}

/// Type tokens: Inter for UI, JetBrains Mono for hosts and ids; tabular
/// figures wherever numbers line up.
abstract final class Typo {
  static const _sans = 'Inter';
  static const _mono = 'JetBrains Mono';
  static const _tnum = [FontFeature.tabularFigures()];

  /// text.title 24/32 600.
  static const title = TextStyle(fontFamily: _sans, fontSize: 24, height: 32 / 24, fontWeight: FontWeight.w600, letterSpacing: -0.4);

  /// Device title 20/28 600 mono.
  static const titleMono = TextStyle(fontFamily: _mono, fontSize: 20, height: 28 / 20, fontWeight: FontWeight.w600);

  /// text.heading 16/24 600.
  static const heading = TextStyle(fontFamily: _sans, fontSize: 16, height: 24 / 16, fontWeight: FontWeight.w600);

  /// Panel title 14/20 600.
  static const panel = TextStyle(fontFamily: _sans, fontSize: 14, height: 20 / 14, fontWeight: FontWeight.w600);

  /// text.body 14/20 400.
  static const body = TextStyle(fontFamily: _sans, fontSize: 14, height: 20 / 14, fontWeight: FontWeight.w400);

  /// text.body-strong 14/20 500.
  static const bodyStrong = TextStyle(fontFamily: _sans, fontSize: 14, height: 20 / 14, fontWeight: FontWeight.w500);

  /// Control label 13/20 500.
  static const label = TextStyle(fontFamily: _sans, fontSize: 13, height: 20 / 13, fontWeight: FontWeight.w500);

  /// Small text 13/20 400.
  static const small = TextStyle(fontFamily: _sans, fontSize: 13, height: 20 / 13, fontWeight: FontWeight.w400);

  /// text.caption 12/16 500.
  static const caption = TextStyle(fontFamily: _sans, fontSize: 12, height: 16 / 12, fontWeight: FontWeight.w500);

  /// Meta line 12/16 400.
  static const meta = TextStyle(fontFamily: _sans, fontSize: 12, height: 16 / 12, fontWeight: FontWeight.w400);

  /// Table header 12/16 500, upper case.
  static const th = TextStyle(fontFamily: _sans, fontSize: 12, height: 16 / 12, fontWeight: FontWeight.w500, letterSpacing: 0.5);

  /// text.mono 13/20 400.
  static const mono = TextStyle(fontFamily: _mono, fontSize: 13, height: 20 / 13, fontWeight: FontWeight.w400);

  /// Small mono 12/16 (tags, inline addresses).
  static const monoSmall = TextStyle(fontFamily: _mono, fontSize: 12, height: 16 / 12, fontWeight: FontWeight.w400);

  /// Wordmark next to the logo 15/20 600.
  static const brand = TextStyle(fontFamily: _sans, fontSize: 15, height: 20 / 15, fontWeight: FontWeight.w600, letterSpacing: -0.2);

  /// Avatar initials 11/16 600.
  static const initials = TextStyle(fontFamily: _sans, fontSize: 11, height: 16 / 11, fontWeight: FontWeight.w600);

  /// text.numeric 14/20 tabular.
  static const numeric = TextStyle(fontFamily: _sans, fontSize: 14, height: 20 / 14, fontFeatures: _tnum);

  /// Small numeric 13/20 tabular (counts beside bars).
  static const numericSmall = TextStyle(fontFamily: _sans, fontSize: 13, height: 20 / 13, fontFeatures: _tnum);

  /// text.kpi 24/32 600 tabular.
  static const kpi = TextStyle(fontFamily: _sans, fontSize: 24, height: 32 / 24, fontWeight: FontWeight.w600, letterSpacing: -0.4, fontFeatures: _tnum);

  /// Chart axis 11.
  static const axis = TextStyle(fontFamily: _sans, fontSize: 11, height: 1.2, fontFeatures: _tnum);
}

/// Token access from widgets.
extension TokensX on BuildContext {
  /// The color tokens of the current theme.
  // buildTheme always registers the extension, so it is never null.
  GoOpsColors get tokens => Theme.of(this).extension<GoOpsColors>()!;

  /// The size class of the current window.
  SizeClass get sizeClass => SizeClass.of(MediaQuery.sizeOf(this).width);

  /// Motion duration, or zero when animations are disabled.
  Duration motion(Duration d) => MediaQuery.disableAnimationsOf(this) ? Duration.zero : d;
}
