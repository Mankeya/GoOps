import 'dart:async';

import 'package:flutter/services.dart';
import 'package:lucide_icons_flutter/lucide_icons_300.dart';
import 'package:material_ui/material_ui.dart';

import 'tokens.dart';

/// The one icon set (Lucide, stroke weight 300 ~ 1.5 px).
typedef Ico = LucideIcons300;

/// Button variants (docs/design/goops-ui-reference.html, "Buttons").
enum ButtonVariant {
  /// Dark fill, the one primary action of a screen.
  primary,

  /// Outlined.
  secondary,

  /// Text only.
  ghost,

  /// Destructive, outlined in danger.
  danger,
}

/// A 32 px button with hover, focus ring and disabled states.
class GoButton extends StatefulWidget {
  /// Creates a button; [label] null makes an icon button (give [tooltip]).
  const GoButton({
    super.key,
    this.label,
    this.icon,
    this.onPressed,
    this.variant = ButtonVariant.secondary,
    this.tooltip,
    this.busy = false,
    this.height = Shape.control,
  });

  /// Text; null for an icon-only button.
  final String? label;

  /// Leading icon.
  final IconData? icon;

  /// Tap handler; null disables the button.
  final VoidCallback? onPressed;

  /// Visual variant.
  final ButtonVariant variant;

  /// Tooltip and semantic label (required for icon-only buttons).
  final String? tooltip;

  /// Shows a progress indicator and ignores taps.
  final bool busy;

  /// Height (32 by default, 28 inside panel heads).
  final double height;

  @override
  State<GoButton> createState() => _GoButtonState();
}

class _GoButtonState extends State<GoButton> {
  bool _hover = false;
  bool _focus = false;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final enabled = widget.onPressed != null && !widget.busy;
    final (bg, border, fg) = switch (widget.variant) {
      ButtonVariant.primary => (_hover ? t.textPrimary.withValues(alpha: 0.88) : t.textPrimary, t.textPrimary, t.bgSurface),
      ButtonVariant.secondary => (_hover ? t.bgHover : Colors.transparent, t.borderSubtle, t.textPrimary),
      ButtonVariant.ghost => (_hover ? t.bgHover : Colors.transparent, Colors.transparent, _hover ? t.textPrimary : t.textSecondary),
      ButtonVariant.danger => (_hover ? t.dangerBg : t.bgSurface, t.dangerBorder, t.danger),
    };
    final iconOnly = widget.label == null;
    Widget content = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (widget.busy)
          SizedBox.square(dimension: 14, child: CircularProgressIndicator(strokeWidth: 1.5, color: fg))
        else if (widget.icon != null)
          Icon(widget.icon, size: 15, color: fg),
        if (!iconOnly) ...[if (widget.icon != null || widget.busy) const SizedBox(width: 6), Text(widget.label!, style: Typo.label.copyWith(color: fg))],
      ],
    );
    content = AnimatedContainer(
      duration: context.motion(Motion.fast),
      curve: Motion.ease,
      height: widget.height,
      width: iconOnly ? widget.height : null,
      padding: iconOnly ? null : const EdgeInsets.symmetric(horizontal: Space.s3),
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: bg,
        border: Border.all(color: border),
        borderRadius: BorderRadius.circular(Shape.radiusSm),
      ),
      child: content,
    );
    content = FocusableActionDetector(
      enabled: enabled,
      mouseCursor: enabled ? SystemMouseCursors.click : SystemMouseCursors.forbidden,
      onShowHoverHighlight: (v) => setState(() => _hover = v),
      onShowFocusHighlight: (v) => setState(() => _focus = v),
      actions: {ActivateIntent: CallbackAction<ActivateIntent>(onInvoke: (_) => widget.onPressed?.call())},
      child: GestureDetector(
        onTap: enabled ? widget.onPressed : null,
        child: FocusRing(visible: _focus, child: content),
      ),
    );
    content = Opacity(opacity: enabled || widget.busy ? 1 : 0.5, child: content);
    content = Semantics(button: true, enabled: enabled, label: widget.tooltip ?? widget.label, child: content);
    return widget.tooltip != null ? Tooltip(message: widget.tooltip, child: content) : content;
  }
}

/// Draws the 2 px focus ring with a 2 px offset around [child].
class FocusRing extends StatelessWidget {
  /// Creates a focus ring.
  const FocusRing({super.key, required this.visible, required this.child});

  /// Whether the ring shows.
  final bool visible;

  /// The focused widget.
  final Widget child;

  @override
  Widget build(BuildContext context) => CustomPaint(foregroundPainter: visible ? _RingPainter(context.tokens.focusRing) : null, child: child);
}

class _RingPainter extends CustomPainter {
  _RingPainter(this.color);
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final r = RRect.fromRectAndRadius((Offset.zero & size).inflate(3), const Radius.circular(Shape.radiusSm + 2));
    canvas.drawRRect(
      r,
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2
        ..color = color,
    );
  }

  @override
  bool shouldRepaint(_RingPainter old) => old.color != color;
}

/// Hover-highlighted tappable area for rows and nav items.
class Hoverable extends StatefulWidget {
  /// Creates a hoverable area.
  const Hoverable({super.key, required this.builder, this.onTap, this.semanticLabel});

  /// Builds the content with the current hover/focus state.
  final Widget Function(BuildContext context, bool hover) builder;

  /// Tap or Enter handler.
  final VoidCallback? onTap;

  /// Label for screen readers.
  final String? semanticLabel;

  @override
  State<Hoverable> createState() => _HoverableState();
}

class _HoverableState extends State<Hoverable> {
  bool _hover = false;
  bool _focus = false;

  @override
  Widget build(BuildContext context) {
    final tappable = widget.onTap != null;
    return Semantics(
      button: tappable,
      label: widget.semanticLabel,
      child: FocusableActionDetector(
        enabled: tappable,
        mouseCursor: tappable ? SystemMouseCursors.click : MouseCursor.defer,
        onShowHoverHighlight: (v) => setState(() => _hover = v),
        onShowFocusHighlight: (v) => setState(() => _focus = v),
        actions: {ActivateIntent: CallbackAction<ActivateIntent>(onInvoke: (_) => widget.onTap?.call())},
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: widget.onTap,
          child: FocusRing(visible: _focus, child: widget.builder(context, _hover || _focus)),
        ),
      ),
    );
  }
}

/// Status kinds shown as icon + text (never color alone).
enum StatusKind {
  /// Up / passing.
  online,

  /// Degraded / warning.
  degraded,

  /// Down / failing.
  offline,

  /// Unknown / pending.
  unknown,
}

/// Status chip: icon plus label in the status color.
class StatusChip extends StatelessWidget {
  /// Creates a chip; [label] overrides the default word.
  const StatusChip(this.kind, {super.key, this.label});

  /// The status.
  final StatusKind kind;

  /// Custom label.
  final String? label;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final (icon, word, iconColor, textColor) = switch (kind) {
      StatusKind.online => (Ico.circleCheck, 'Online', t.success, t.textPrimary),
      StatusKind.degraded => (Ico.triangleAlert, 'Degraded', t.warning, t.warning),
      StatusKind.offline => (Ico.circleX, 'Offline', t.danger, t.danger),
      StatusKind.unknown => (Ico.circleHelp, 'Unknown', t.textSecondary, t.textSecondary),
    };
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(icon, size: 14, color: iconColor),
        const SizedBox(width: 6),
        Flexible(
          child: Text(
            label ?? word,
            style: Typo.label.copyWith(color: textColor),
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ],
    );
  }
}

/// Badge tones.
enum BadgeTone {
  /// Danger.
  critical,

  /// Warning.
  warning,

  /// Info.
  info,

  /// Neutral.
  neutral,
}

/// 20 px badge with a tinted background.
class GoBadge extends StatelessWidget {
  /// Creates a badge.
  const GoBadge(this.label, {super.key, this.tone = BadgeTone.neutral});

  /// Text.
  final String label;

  /// Tone.
  final BadgeTone tone;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final (fg, bg, border) = switch (tone) {
      BadgeTone.critical => (t.danger, t.dangerBg, t.dangerBorder),
      BadgeTone.warning => (t.warning, t.warningBg, t.warningBorder),
      BadgeTone.info => (t.info, t.infoBg, t.infoBorder),
      BadgeTone.neutral => (t.textSecondary, t.bgHover, t.borderSubtle),
    };
    return Container(
      height: 20,
      padding: const EdgeInsets.symmetric(horizontal: Space.s2),
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: bg,
        border: Border.all(color: border),
        borderRadius: BorderRadius.circular(Shape.radiusSm),
      ),
      child: Text(label, style: Typo.caption.copyWith(color: fg)),
    );
  }
}

/// Monospace tag (groups, labels).
class GoTag extends StatelessWidget {
  /// Creates a tag.
  const GoTag(this.label, {super.key});

  /// Text.
  final String label;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Container(
      height: 20,
      padding: const EdgeInsets.symmetric(horizontal: 6),
      decoration: BoxDecoration(
        color: t.bgCanvas,
        border: Border.all(color: t.borderSubtle),
        borderRadius: BorderRadius.circular(Shape.radiusSm),
      ),
      // widthFactor keeps the tag as wide as its text; a Container alignment would fill the row.
      child: Align(
        widthFactor: 1,
        child: Text(label, style: Typo.monoSmall.copyWith(color: t.textSecondary)),
      ),
    );
  }
}

/// Small tabular count (nav items, section titles).
class GoCount extends StatelessWidget {
  /// Creates a count; [alert] colors it danger.
  const GoCount(this.value, {super.key, this.alert = false});

  /// The number.
  final int value;

  /// Whether it counts problems.
  final bool alert;

  @override
  Widget build(BuildContext context) => Text(
    '$value',
    style: Typo.caption.copyWith(fontFeatures: const [FontFeature.tabularFigures()], color: alert ? context.tokens.danger : context.tokens.textSecondary),
  );
}

/// Bordered panel (radius md, surface background).
class Box extends StatelessWidget {
  /// Creates a panel.
  const Box({super.key, required this.child, this.padding});

  /// Content.
  final Widget child;

  /// Inner padding.
  final EdgeInsetsGeometry? padding;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Container(
      padding: padding,
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        color: t.bgSurface,
        border: Border.all(color: t.borderSubtle),
        borderRadius: BorderRadius.circular(Shape.radiusMd),
      ),
      child: child,
    );
  }
}

/// Panel header row: title on the left, [trailing] on the right.
class PanelHead extends StatelessWidget {
  /// Creates a panel head.
  const PanelHead(this.title, {super.key, this.trailing});

  /// Title.
  final String title;

  /// Right side (caption, link, segmented control).
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Container(
      constraints: const BoxConstraints(minHeight: 45),
      padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: 6),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: t.borderSubtle)),
      ),
      child: Row(
        children: [
          Expanded(
            child: Text(title, style: Typo.panel.copyWith(color: t.textPrimary)),
          ),
          ?trailing,
        ],
      ),
    );
  }
}

/// Muted caption text.
class Caption extends StatelessWidget {
  /// Creates a caption.
  const Caption(this.text, {super.key});

  /// Text.
  final String text;

  @override
  Widget build(BuildContext context) => Text(text, style: Typo.meta.copyWith(color: context.tokens.textSecondary));
}

/// Page title, subtitle and actions.
class PageHeader extends StatelessWidget {
  /// Creates a page header.
  const PageHeader({super.key, required this.title, this.subtitle, this.actions = const [], this.titleStyle});

  /// Title.
  final String title;

  /// Line under the title.
  final Widget? subtitle;

  /// Right-side actions (primary action last).
  final List<Widget> actions;

  /// Title style override (monospace device names).
  final TextStyle? titleStyle;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final head = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(title, style: (titleStyle ?? Typo.title).copyWith(color: t.textPrimary)),
        if (subtitle != null) ...[
          const SizedBox(height: Space.s1),
          DefaultTextStyle(
            style: Typo.body.copyWith(color: t.textSecondary),
            child: subtitle!,
          ),
        ],
      ],
    );
    final acts = Wrap(spacing: Space.s2, runSpacing: Space.s2, children: actions);
    return Padding(
      padding: const EdgeInsets.only(bottom: Space.s5),
      child: context.sizeClass == SizeClass.compact
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                head,
                if (actions.isNotEmpty) ...[const SizedBox(height: Space.s3), acts],
              ],
            )
          : Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(child: head),
                acts,
              ],
            ),
    );
  }
}

/// Section title with optional count and trailing link.
class SectionHead extends StatelessWidget {
  /// Creates a section head.
  const SectionHead(this.title, {super.key, this.count, this.trailing});

  /// Title.
  final String title;

  /// Count shown after the title (alert style).
  final int? count;

  /// Right side.
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(bottom: Space.s3),
    // spaceBetween, not Expanded: loose children leave the rest of the row
    // free, so the trailing link reaches the right edge.
    child: Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Flexible(
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Flexible(
                child: Text(
                  title,
                  style: Typo.heading.copyWith(color: context.tokens.textPrimary),
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              if (count != null) ...[const SizedBox(width: Space.s2), GoCount(count!, alert: count! > 0)],
            ],
          ),
        ),
        if (trailing != null) ...[const SizedBox(width: Space.s3), Flexible(child: trailing!)],
      ],
    ),
  );
}

/// Text link with a trailing arrow.
class GoLink extends StatelessWidget {
  /// Creates a link.
  const GoLink(this.label, {super.key, required this.onTap, this.icon = Ico.arrowRight});

  /// Text.
  final String label;

  /// Handler.
  final VoidCallback onTap;

  /// Trailing icon.
  final IconData icon;

  @override
  Widget build(BuildContext context) => Hoverable(
    onTap: onTap,
    builder: (context, hover) {
      final c = hover ? context.tokens.textPrimary : context.tokens.textSecondary;
      return Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(
            child: Text(
              label,
              style: Typo.bodyStrong.copyWith(color: c),
              overflow: TextOverflow.ellipsis,
            ),
          ),
          const SizedBox(width: Space.s1),
          Icon(icon, size: 14, color: c),
        ],
      );
    },
  );
}

/// Segmented control (time ranges, status filters).
class Segmented<T> extends StatelessWidget {
  /// Creates a segmented control.
  const Segmented({super.key, required this.options, required this.value, required this.onChanged});

  /// Options in order: value and label widget.
  final List<(T, String)> options;

  /// Selected value.
  final T value;

  /// Selection handler.
  final ValueChanged<T> onChanged;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Container(
      padding: const EdgeInsets.all(2),
      decoration: BoxDecoration(
        border: Border.all(color: t.borderSubtle),
        borderRadius: BorderRadius.circular(Shape.radiusSm),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          for (final (v, label) in options)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 1),
              child: Hoverable(
                onTap: () => onChanged(v),
                semanticLabel: label,
                builder: (context, hover) => Container(
                  height: 26,
                  padding: const EdgeInsets.symmetric(horizontal: Space.s3),
                  alignment: Alignment.center,
                  decoration: BoxDecoration(color: v == value ? t.bgSelected : null, borderRadius: BorderRadius.circular(Shape.radiusSm)),
                  child: Text(
                    label,
                    style: Typo.label.copyWith(
                      color: v == value || hover ? t.textPrimary : t.textSecondary,
                      fontFeatures: const [FontFeature.tabularFigures()],
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// Search field with a leading icon.
class SearchInput extends StatelessWidget {
  /// Creates a search field.
  const SearchInput({super.key, required this.hint, required this.onChanged, this.controller, this.width});

  /// Placeholder.
  final String hint;

  /// Called on every edit.
  final ValueChanged<String> onChanged;

  /// Optional controller.
  final TextEditingController? controller;

  /// Fixed width; null fills.
  final double? width;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return SizedBox(
      width: width,
      height: Shape.control,
      child: TextField(
        controller: controller,
        onChanged: onChanged,
        style: Typo.body.copyWith(color: t.textPrimary),
        decoration: InputDecoration(
          hintText: hint,
          prefixIcon: Icon(Ico.search, size: 14, color: t.textSecondary),
          prefixIconConstraints: const BoxConstraints(minWidth: 34),
          contentPadding: const EdgeInsets.symmetric(horizontal: Space.s3, vertical: 6),
        ),
      ),
    );
  }
}

/// Dropdown styled as the reference `.select`.
class SelectBox<T> extends StatelessWidget {
  /// Creates a select.
  const SelectBox({super.key, required this.items, required this.value, required this.onChanged, required this.label});

  /// Values and labels.
  final List<(T, String)> items;

  /// Selected value.
  final T value;

  /// Change handler.
  final ValueChanged<T> onChanged;

  /// Accessible label.
  final String label;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Semantics(
      label: label,
      child: Container(
        height: Shape.control,
        padding: const EdgeInsets.only(left: Space.s3, right: Space.s2),
        decoration: BoxDecoration(
          color: t.bgSurface,
          border: Border.all(color: t.borderStrong),
          borderRadius: BorderRadius.circular(Shape.radiusSm),
        ),
        child: DropdownButtonHideUnderline(
          child: DropdownButton<T>(
            value: value,
            isDense: true,
            focusColor: Colors.transparent,
            dropdownColor: t.bgRaised,
            borderRadius: BorderRadius.circular(Shape.radiusMd),
            icon: Icon(Ico.chevronDown, size: 14, color: t.textSecondary),
            style: Typo.body.copyWith(color: t.textPrimary),
            items: [for (final (v, l) in items) DropdownMenuItem(value: v, child: Text(l))],
            onChanged: (v) {
              if (v != null) onChanged(v);
            },
          ),
        ),
      ),
    );
  }
}

/// Empty or error state: why, and what to do next.
class EmptyState extends StatelessWidget {
  /// Creates an empty state.
  const EmptyState({super.key, required this.icon, required this.title, required this.body, this.actions = const []});

  /// Icon.
  final IconData icon;

  /// Title.
  final String title;

  /// Explanation (at most ~60 characters per line).
  final String body;

  /// Next actions.
  final List<Widget> actions;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: Space.s6, vertical: Space.s7),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 20, color: t.textSecondary),
          const SizedBox(height: Space.s3),
          Text(title, style: Typo.heading.copyWith(color: t.textPrimary)),
          const SizedBox(height: Space.s2),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 520),
            child: Text(body, style: Typo.body.copyWith(color: t.textSecondary)),
          ),
          if (actions.isNotEmpty) ...[const SizedBox(height: Space.s4), Wrap(spacing: Space.s2, children: actions)],
        ],
      ),
    );
  }
}

/// Loading placeholder block matching the final layout.
class Skeleton extends StatelessWidget {
  /// Creates a block.
  const Skeleton({super.key, this.width, this.height = 14});

  /// Width; null fills.
  final double? width;

  /// Height.
  final double height;

  @override
  Widget build(BuildContext context) => Container(
    width: width,
    height: height,
    decoration: BoxDecoration(color: context.tokens.bgSelected, borderRadius: BorderRadius.circular(Shape.radiusSm)),
  );
}

/// Skeleton for a list of [rows] table rows.
class SkeletonRows extends StatelessWidget {
  /// Creates the skeleton.
  const SkeletonRows({super.key, this.rows = 5});

  /// Row count.
  final int rows;

  @override
  Widget build(BuildContext context) => Column(
    children: [
      for (var i = 0; i < rows; i++)
        Container(
          height: Shape.row,
          padding: const EdgeInsets.symmetric(horizontal: Space.s4),
          decoration: BoxDecoration(
            border: Border(bottom: BorderSide(color: context.tokens.borderSubtle)),
          ),
          child: Row(
            children: [
              const Skeleton(width: 160),
              const Spacer(),
              Skeleton(width: 60 + (i % 3) * 20.0),
            ],
          ),
        ),
    ],
  );
}

/// Monospace address that copies itself on click.
class CopyAddress extends StatelessWidget {
  /// Creates the button.
  const CopyAddress(this.value, {super.key});

  /// Address to show and copy.
  final String value;

  @override
  Widget build(BuildContext context) => Hoverable(
    semanticLabel: 'Copy $value',
    onTap: () async {
      await Clipboard.setData(ClipboardData(text: value));
      if (context.mounted) showToast(context, 'Copied $value');
    },
    builder: (context, hover) {
      final t = context.tokens;
      return Tooltip(
        message: 'Copy address',
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
          decoration: BoxDecoration(color: hover ? t.bgSelected : null, borderRadius: BorderRadius.circular(Shape.radiusSm)),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Flexible(
                child: Text(
                  value,
                  style: Typo.mono.copyWith(color: t.textPrimary),
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              const SizedBox(width: 6),
              Opacity(
                opacity: hover ? 1 : 0,
                child: Icon(Ico.copy, size: 13, color: t.textDisabled),
              ),
            ],
          ),
        ),
      );
    },
  );
}

/// Shows a short toast at the bottom right (2.2 s).
void showToast(BuildContext context, String message) {
  final overlay = Overlay.maybeOf(context, rootOverlay: true);
  if (overlay == null) return;
  final t = context.tokens;
  late final OverlayEntry entry;
  entry = OverlayEntry(
    builder: (_) => Positioned(
      right: Space.s5,
      bottom: Space.s5,
      child: Semantics(
        liveRegion: true,
        child: Material(
          type: MaterialType.transparency,
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: 10),
            decoration: BoxDecoration(
              color: t.bgRaised,
              border: Border.all(color: t.borderStrong),
              borderRadius: BorderRadius.circular(Shape.radiusMd),
              boxShadow: t.overlayShadow,
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Ico.check, size: 14, color: t.textPrimary),
                const SizedBox(width: Space.s2),
                Text(message, style: Typo.bodyStrong.copyWith(color: t.textPrimary)),
              ],
            ),
          ),
        ),
      ),
    ),
  );
  overlay.insert(entry);
  Timer(const Duration(milliseconds: 2200), entry.remove);
}

/// One action of a row or page menu.
class MenuAction {
  /// Creates an action.
  const MenuAction(this.label, this.icon, this.onSelected, {this.danger = false, this.dividerBefore = false});

  /// Text.
  final String label;

  /// Icon.
  final IconData icon;

  /// Handler.
  final VoidCallback onSelected;

  /// Destructive styling.
  final bool danger;

  /// Separator above the item.
  final bool dividerBefore;
}

/// "More actions" button that opens a menu.
class ActionsMenu extends StatelessWidget {
  /// Creates the menu button.
  const ActionsMenu({super.key, required this.actions, required this.tooltip, this.size = 28});

  /// Items.
  final List<MenuAction> actions;

  /// Accessible label.
  final String tooltip;

  /// Button size.
  final double size;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return PopupMenuButton<int>(
      tooltip: tooltip,
      padding: EdgeInsets.zero,
      position: PopupMenuPosition.under,
      constraints: const BoxConstraints(minWidth: 208),
      menuPadding: const EdgeInsets.all(Space.s1),
      icon: Icon(Ico.ellipsis, size: 16, color: t.textSecondary),
      iconSize: 16,
      style: ButtonStyle(
        fixedSize: WidgetStatePropertyAll(Size.square(size)),
        minimumSize: WidgetStatePropertyAll(Size.square(size)),
        shape: const WidgetStatePropertyAll(RoundedRectangleBorder(borderRadius: BorderRadius.all(Radius.circular(Shape.radiusSm)))),
        overlayColor: WidgetStatePropertyAll(t.bgSelected),
      ),
      onSelected: (i) => actions[i].onSelected(),
      itemBuilder: (context) => [
        for (var i = 0; i < actions.length; i++) ...[
          if (actions[i].dividerBefore) const PopupMenuDivider(height: Space.s2),
          PopupMenuItem<int>(
            value: i,
            height: Shape.control,
            child: Row(
              children: [
                Icon(actions[i].icon, size: 15, color: actions[i].danger ? t.danger : t.textSecondary),
                const SizedBox(width: Space.s2),
                Text(actions[i].label, style: Typo.body.copyWith(color: actions[i].danger ? t.danger : t.textPrimary)),
              ],
            ),
          ),
        ],
      ],
    );
  }
}
