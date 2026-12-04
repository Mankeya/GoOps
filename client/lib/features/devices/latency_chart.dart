import 'dart:math' as math;

import 'package:fl_chart/fl_chart.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/format.dart';
import '../../design_system/tokens.dart';
import 'device_data.dart';

/// Latency line chart. Failed runs and missing intervals are drawn as gaps,
/// never interpolated (ux-design §6); at most ~1,500 points are drawn.
class LatencyChart extends StatelessWidget {
  /// Creates the chart for [series]; [expectedGap] is the longest normal
  /// distance between points (check interval or rollup bucket).
  const LatencyChart({super.key, required this.series, required this.expectedGap, required this.icmp});

  /// The data.
  final LatencySeries series;

  /// Points farther apart than 2.5x this break the line.
  final Duration expectedGap;

  /// ICMP round-trip (else connect / response time).
  final bool icmp;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final t0 = series.from.millisecondsSinceEpoch.toDouble();
    final t1 = series.to.millisecondsSinceEpoch.toDouble();
    final step = math.max(1, (series.points.length / 1500).ceil());
    final spots = <FlSpot>[];
    final gaps = <(double, double)>[];
    DateTime? prev;
    for (var i = 0; i < series.points.length; i += step) {
      final (at, v) = series.points[i];
      final x = at.millisecondsSinceEpoch.toDouble();
      if (prev != null && at.difference(prev) > expectedGap * 2.5) {
        spots.add(FlSpot.nullSpot);
        gaps.add((prev.millisecondsSinceEpoch.toDouble(), x));
      }
      spots.add(v == null ? FlSpot.nullSpot : FlSpot(x, v));
      prev = at;
    }
    if (prev != null && series.to.difference(prev) > expectedGap * 2.5) gaps.add((prev.millisecondsSinceEpoch.toDouble(), t1));
    final values = spots.where((s) => s != FlSpot.nullSpot).map((s) => s.y);
    final maxY = values.isEmpty ? 10.0 : values.reduce(math.max) * 1.15;
    final axis = Typo.axis.copyWith(color: t.textSecondary);
    final noData = values.isEmpty;

    final chart = LineChart(
      LineChartData(
        minX: t0,
        maxX: t1,
        minY: 0,
        maxY: maxY <= 0 ? 1 : maxY,
        clipData: const FlClipData.all(),
        borderData: FlBorderData(show: false),
        gridData: FlGridData(
          drawVerticalLine: false,
          horizontalInterval: (maxY <= 0 ? 1 : maxY) / 2,
          getDrawingHorizontalLine: (_) => FlLine(color: t.borderSubtle, strokeWidth: 1),
        ),
        rangeAnnotations: RangeAnnotations(
          verticalRangeAnnotations: [for (final (a, b) in gaps) VerticalRangeAnnotation(x1: a, x2: b, color: t.danger.withValues(alpha: 0.08))],
        ),
        titlesData: FlTitlesData(
          topTitles: const AxisTitles(),
          rightTitles: const AxisTitles(),
          leftTitles: AxisTitles(
            sideTitles: SideTitles(
              showTitles: true,
              reservedSize: 36,
              interval: (maxY <= 0 ? 1 : maxY) / 2,
              getTitlesWidget: (v, meta) => SideTitleWidget(
                meta: meta,
                child: Text(v < 10 ? v.toStringAsFixed(1) : '${v.round()}', style: axis),
              ),
            ),
          ),
          bottomTitles: AxisTitles(
            sideTitles: SideTitles(
              showTitles: true,
              reservedSize: 22,
              interval: (t1 - t0) / 2,
              getTitlesWidget: (v, meta) {
                // fl_chart adds the edges to the interval ticks; drop ticks
                // that would collide with an edge label.
                final span = meta.max - meta.min;
                final edge = v == meta.min || v == meta.max;
                if (!edge && (v - meta.min < span * 0.15 || meta.max - v < span * 0.15)) return const SizedBox.shrink();
                final d = DateTime.fromMillisecondsSinceEpoch(v.round());
                final text = series.to.difference(series.from) > const Duration(days: 2) ? date(d).split(',').first : hhmm(d);
                return SideTitleWidget(
                  meta: meta,
                  child: Text(text, style: axis),
                );
              },
            ),
          ),
        ),
        lineTouchData: LineTouchData(
          touchTooltipData: LineTouchTooltipData(
            getTooltipColor: (_) => t.bgRaised,
            tooltipBorder: BorderSide(color: t.borderStrong),
            getTooltipItems: (spots) => [
              for (final s in spots)
                LineTooltipItem('${ms(s.y)}\n${absolute(DateTime.fromMillisecondsSinceEpoch(s.x.round()))}', Typo.meta.copyWith(color: t.textPrimary)),
            ],
          ),
        ),
        lineBarsData: [
          LineChartBarData(
            spots: spots,
            color: t.accent,
            barWidth: 1.75,
            isCurved: false,
            dotData: FlDotData(show: spots.where((s) => s != FlSpot.nullSpot).length < 3),
            belowBarData: BarAreaData(),
          ),
        ],
      ),
      duration: Duration.zero,
    );

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          height: 168,
          child: Semantics(
            label: 'Latency from ${absolute(series.from)} to ${absolute(series.to)}, in milliseconds',
            child: RepaintBoundary(
              child: Stack(
                children: [
                  chart,
                  if (noData)
                    Center(
                      child: Text('No successful results in this range', style: Typo.small.copyWith(color: t.textSecondary)),
                    ),
                ],
              ),
            ),
          ),
        ),
        const SizedBox(height: Space.s2),
        Wrap(
          spacing: Space.s4,
          children: [
            Text(icmp ? 'ms · ICMP round-trip' : 'ms · response time', style: Typo.meta.copyWith(color: t.textSecondary)),
            Text.rich(
              TextSpan(
                children: [
                  TextSpan(
                    text: 'last ',
                    style: Typo.meta.copyWith(color: t.textSecondary),
                  ),
                  TextSpan(
                    text: ms(series.lastMs),
                    style: Typo.meta.copyWith(color: t.textPrimary, fontWeight: FontWeight.w500, fontFeatures: const [FontFeature.tabularFigures()]),
                  ),
                ],
              ),
            ),
            if (icmp && series.lossPct != null)
              Text.rich(
                TextSpan(
                  children: [
                    TextSpan(
                      text: 'loss ',
                      style: Typo.meta.copyWith(color: t.textSecondary),
                    ),
                    TextSpan(
                      text: '${series.lossPct!.toStringAsFixed(series.lossPct! < 10 ? 1 : 0)} %',
                      style: Typo.meta.copyWith(color: t.textPrimary, fontWeight: FontWeight.w500),
                    ),
                  ],
                ),
              ),
            if (gaps.isNotEmpty) Text('shaded: no data', style: Typo.meta.copyWith(color: t.textSecondary)),
          ],
        ),
      ],
    );
  }
}
