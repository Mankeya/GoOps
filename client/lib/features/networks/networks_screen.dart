import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/format.dart';
import '../../design_system/components.dart';
import '../../design_system/data_table.dart';
import '../../design_system/tokens.dart';
import '../fleet/fleet.dart';
import '../shell/app_shell.dart';

/// Networks (sites). Question: "which site has a problem?" Row opens the
/// site's devices.
class NetworksScreen extends ConsumerWidget {
  /// Creates the screen.
  const NetworksScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final t = context.tokens;
    final fleet = ref.watch(fleetProvider);
    final f = fleet.value;
    return PageBody(
      children: [
        const PageHeader(title: 'Networks', subtitle: Text('Sites that scope device identity; a host is unique per network.')),
        if (f == null && fleet.hasError)
          LoadError(fleet.error!)
        else
          Box(
            child: f == null
                ? const SkeletonRows(rows: 3)
                : GoTable(
                    columns: const [
                      GoColumn('Network', flex: 3),
                      GoColumn('Description', flex: 4, minClass: SizeClass.medium),
                      GoColumn('Devices', width: 96, alignEnd: true),
                      GoColumn('Health', width: 136),
                      GoColumn('Created', width: 132, minClass: SizeClass.expanded),
                    ],
                    rows: [
                      for (final n in f.networks)
                        () {
                          final devices = f.inNetwork(n.id);
                          final down = devices.where((d) => d.status == StatusKind.offline).length;
                          final unknown = devices.where((d) => d.status == StatusKind.unknown).length;
                          final health = devices.isEmpty
                              ? const StatusChip(StatusKind.unknown, label: 'No devices')
                              : down > 0
                              ? StatusChip(StatusKind.offline, label: '$down offline')
                              : unknown > 0
                              ? StatusChip(StatusKind.unknown, label: '$unknown unknown')
                              : const StatusChip(StatusKind.online, label: 'Healthy');
                          return GoRow(
                            semanticLabel: n.name,
                            onTap: () => context.go('/devices?network=${n.id}'),
                            cells: [
                              Text(
                                n.name,
                                style: Typo.body.copyWith(fontWeight: FontWeight.w600, color: t.textPrimary),
                              ),
                              Text(
                                n.description.isEmpty ? '—' : n.description,
                                style: Typo.body.copyWith(color: t.textSecondary),
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                              ),
                              Text('${devices.length}', style: Typo.numeric.copyWith(color: t.textPrimary)),
                              health,
                              Text(date(n.createdAt), style: Typo.body.copyWith(color: t.textSecondary)),
                            ],
                          );
                        }(),
                    ],
                  ),
          ),
      ],
    );
  }
}
