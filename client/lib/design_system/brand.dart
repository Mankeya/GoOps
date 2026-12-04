import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import 'tokens.dart';

/// The GoOps "Loop" symbol: an open G ring interlocked with a lighter O ring
/// (docs/design/logo/goops-symbol.svg, 48 x 48 grid, stroke 4). Painted, not
/// loaded from a file, so it follows the theme's text color.
class GoOpsSymbol extends StatelessWidget {
  /// Creates the symbol at [size] logical pixels.
  const GoOpsSymbol({super.key, this.size = 24});

  /// Width and height.
  final double size;

  @override
  Widget build(BuildContext context) => SizedBox.square(
    dimension: size,
    child: CustomPaint(painter: _LoopPainter(context.tokens.textPrimary)),
  );
}

/// Symbol plus the "GoOps" wordmark ("Go" 600 in text.primary, "Ops" 400 in
/// text.secondary, as in docs/design/logo/goops-logo.svg).
class GoOpsLogo extends StatelessWidget {
  /// Creates the logo; [symbolSize] sets the symbol, the text uses text.brand.
  const GoOpsLogo({super.key, this.symbolSize = 22});

  /// Symbol size.
  final double symbolSize;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Semantics(
      label: 'GoOps',
      excludeSemantics: true,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          GoOpsSymbol(size: symbolSize),
          const SizedBox(width: Space.s2),
          Text.rich(
            TextSpan(
              children: [
                TextSpan(
                  text: 'Go',
                  style: Typo.brand.copyWith(color: t.textPrimary),
                ),
                TextSpan(
                  text: 'Ops',
                  style: Typo.brand.copyWith(color: t.textSecondary, fontWeight: FontWeight.w400),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _LoopPainter extends CustomPainter {
  _LoopPainter(this.color);

  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    // Geometry in the 48-unit grid of the SVG, scaled to the box.
    final k = size.width / 48;
    final stroke = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 4 * k
      ..color = color;
    // O: full ring, center (31, 24), r 11, at half opacity.
    canvas.drawCircle(Offset(31 * k, 24 * k), 11 * k, stroke..color = color.withValues(alpha: 0.5));
    // G: ring center (19, 24), r 12, open between the top right (25.7, 14.8)
    // and the lower right (29.8, 26.1), drawn the long way round.
    final from = math.atan2(14.8 - 24, 25.7 - 19);
    final to = math.atan2(26.1 - 24, 29.8 - 19);
    var sweep = to - from;
    if (sweep > 0) sweep -= 2 * math.pi;
    canvas.drawArc(Rect.fromCircle(center: Offset(19 * k, 24 * k), radius: 12 * k), from, sweep, false, stroke..color = color);
  }

  @override
  bool shouldRepaint(_LoopPainter old) => old.color != color;
}
