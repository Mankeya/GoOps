import 'package:material_ui/material_ui.dart';

import 'components.dart';
import 'tokens.dart';

/// A column of [GoTable]. Columns below [minClass] are hidden (reference
/// `.col-*` rules: compact hides addresses, medium hides network/method).
class GoColumn {
  /// Creates a column; give [width] for fixed or [flex] for flexible.
  const GoColumn(this.label, {this.flex = 1, this.width, this.alignEnd = false, this.minClass = SizeClass.compact});

  /// Header text ('' for none).
  final String label;

  /// Flex factor when [width] is null.
  final int flex;

  /// Fixed width.
  final double? width;

  /// Right-aligned (numbers).
  final bool alignEnd;

  /// Smallest size class that shows the column.
  final SizeClass minClass;
}

/// A row of [GoTable].
class GoRow {
  /// Creates a row; [cells] match the columns.
  const GoRow({required this.cells, this.onTap, this.semanticLabel});

  /// One widget per column.
  final List<Widget> cells;

  /// Opens the row's detail.
  final VoidCallback? onTap;

  /// Label for screen readers.
  final String? semanticLabel;
}

/// Table with an upper-case header, 44 px rows, hover and row click.
class GoTable extends StatelessWidget {
  /// Creates a table; [empty] shows when there are no rows.
  const GoTable({super.key, required this.columns, required this.rows, this.empty});

  /// Columns.
  final List<GoColumn> columns;

  /// Rows.
  final List<GoRow> rows;

  /// Empty state.
  final Widget? empty;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final size = context.sizeClass;
    final visible = [
      for (var i = 0; i < columns.length; i++)
        if (size.index >= columns[i].minClass.index) i,
    ];

    Widget cell(int i, Widget child, {bool header = false}) {
      final c = columns[i];
      final aligned = Align(alignment: c.alignEnd ? Alignment.centerRight : Alignment.centerLeft, child: child);
      final padded = Padding(
        padding: const EdgeInsets.symmetric(horizontal: Space.s4),
        child: aligned,
      );
      return c.width != null ? SizedBox(width: c.width, child: padded) : Expanded(flex: c.flex, child: padded);
    }

    final header = Container(
      height: 36,
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: t.borderSubtle)),
      ),
      child: Row(
        children: [
          for (final i in visible)
            cell(
              i,
              Text(
                columns[i].label.toUpperCase(),
                style: Typo.th.copyWith(color: t.textSecondary),
                overflow: TextOverflow.ellipsis,
              ),
              header: true,
            ),
        ],
      ),
    );

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        header,
        if (rows.isEmpty && empty != null) empty!,
        for (var r = 0; r < rows.length; r++)
          Hoverable(
            onTap: rows[r].onTap,
            semanticLabel: rows[r].semanticLabel,
            builder: (context, hover) => AnimatedContainer(
              duration: context.motion(Motion.fast),
              constraints: const BoxConstraints(minHeight: Shape.row),
              padding: const EdgeInsets.symmetric(vertical: Space.s3),
              decoration: BoxDecoration(
                color: hover && rows[r].onTap != null ? t.bgHover : null,
                border: r == rows.length - 1 ? null : Border(bottom: BorderSide(color: t.borderSubtle)),
              ),
              child: Row(children: [for (final i in visible) cell(i, rows[r].cells[i])]),
            ),
          ),
      ],
    );
  }
}
