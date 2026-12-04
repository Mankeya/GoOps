import 'package:material_ui/material_ui.dart';

import '../../design_system/components.dart';
import '../../design_system/tokens.dart';
import '../shell/app_shell.dart';

/// Token and component sheet (docs/design/tokens.md), for review in both
/// themes.
class DesignScreen extends StatelessWidget {
  /// Creates the screen.
  const DesignScreen({super.key});

  String _hex(Color c) => '#${(c.toARGB32() & 0xFFFFFF).toRadixString(16).padLeft(6, '0')}';

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final dark = Theme.of(context).brightness == Brightness.dark;
    Widget compRow(String label, List<Widget> children) => Container(
      padding: const EdgeInsets.all(Space.s4),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: t.borderSubtle)),
      ),
      child: Wrap(
        spacing: Space.s3,
        runSpacing: Space.s3,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          SizedBox(
            width: 120,
            child: Text(label, style: Typo.meta.copyWith(color: t.textSecondary)),
          ),
          ...children,
        ],
      ),
    );
    Widget typeRow(String k, Widget v) => Container(
      padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: Space.s3),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: t.borderSubtle)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          SizedBox(
            width: 200,
            child: Text(k, style: Typo.meta.copyWith(color: t.textSecondary)),
          ),
          Expanded(child: v),
        ],
      ),
    );
    return PageBody(
      children: [
        PageHeader(
          title: 'Design tokens',
          subtitle: Text('Current theme: ${dark ? 'dark' : 'light'}. Toggle the theme to see the other set. Names map to docs/design/tokens.md.'),
        ),
        for (final g in t.groups.entries) ...[
          SectionHead(g.key),
          Wrap(
            spacing: Space.s3,
            runSpacing: Space.s3,
            children: [
              for (final c in g.value.entries)
                Container(
                  width: 176,
                  padding: const EdgeInsets.all(Space.s2),
                  decoration: BoxDecoration(
                    color: t.bgSurface,
                    border: Border.all(color: t.borderSubtle),
                    borderRadius: BorderRadius.circular(Shape.radiusMd),
                  ),
                  child: Row(
                    children: [
                      Container(
                        width: 32,
                        height: 32,
                        decoration: BoxDecoration(
                          color: c.value,
                          border: Border.all(color: t.borderSubtle),
                          borderRadius: BorderRadius.circular(Shape.radiusSm),
                        ),
                      ),
                      const SizedBox(width: Space.s3),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(c.key, style: Typo.caption.copyWith(color: t.textPrimary)),
                            Text(_hex(c.value), style: Typo.monoSmall.copyWith(color: t.textSecondary)),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
            ],
          ),
          const SizedBox(height: Space.s5),
        ],
        const SectionHead('Typography', trailing: Caption('Inter + JetBrains Mono · 400 / 500 / 600')),
        Box(
          child: Column(
            children: [
              typeRow('text.title · 24/32 600', Text('Overview', style: Typo.title.copyWith(color: t.textPrimary))),
              typeRow('text.heading · 16/24 600', Text('Needs attention', style: Typo.heading.copyWith(color: t.textPrimary))),
              typeRow('text.body · 14/20 400', Text('Everything monitored across your networks.', style: Typo.body.copyWith(color: t.textPrimary))),
              typeRow('text.body-strong · 14/20 500', Text('Device unreachable', style: Typo.bodyStrong.copyWith(color: t.textPrimary))),
              typeRow('text.caption · 12/16 500', Text('Availability · 24h', style: Typo.caption.copyWith(color: t.textSecondary))),
              typeRow('text.mono · 13/20 400', Text('srv-db-01 · 10.20.8.15 · fd00:20:8::15', style: Typo.mono.copyWith(color: t.textPrimary))),
              typeRow('text.kpi · 24/32 600 tnum', Text('99.82 %', style: Typo.kpi.copyWith(color: t.textPrimary))),
            ],
          ),
        ),
        const SizedBox(height: Space.s6),
        const SectionHead('Components', trailing: Caption('radius sm 4 · md 8 · space 4 8 12 16 24 32 48')),
        Box(
          child: Column(
            children: [
              compRow('Buttons', [
                GoButton(label: 'Primary', icon: Ico.plus, variant: ButtonVariant.primary, onPressed: () {}),
                GoButton(label: 'Secondary', onPressed: () {}),
                GoButton(label: 'Ghost', variant: ButtonVariant.ghost, onPressed: () {}),
                GoButton(label: 'Destructive', icon: Ico.trash2, variant: ButtonVariant.danger, onPressed: () {}),
                const GoButton(label: 'Disabled'),
              ]),
              compRow('Inputs', [
                SearchInput(hint: 'Search devices', width: 240, onChanged: (_) {}),
                Segmented<int>(options: const [(0, '24h'), (1, '7d')], value: 0, onChanged: (_) {}),
              ]),
              compRow('Status', const [
                StatusChip(StatusKind.online),
                StatusChip(StatusKind.degraded),
                StatusChip(StatusKind.offline),
                StatusChip(StatusKind.unknown),
              ]),
              compRow('Badges & tags', const [
                GoBadge('Critical', tone: BadgeTone.critical),
                GoBadge('Warning', tone: BadgeTone.warning),
                GoBadge('Info', tone: BadgeTone.info),
                GoBadge('Resolved'),
                GoTag('server'),
                GoTag('postgres'),
                GoCount(24),
                GoCount(3, alert: true),
              ]),
            ],
          ),
        ),
      ],
    );
  }
}
