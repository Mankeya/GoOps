import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/format.dart';
import '../../design_system/components.dart';
import '../../design_system/data_table.dart';
import '../../design_system/tokens.dart';
import '../auth/session.dart';
import '../fleet/fleet.dart';
import '../shell/app_shell.dart';
import 'add_device_dialog.dart';
import 'device_actions.dart';

/// Icon per device type.
IconData deviceIcon(String typeKey) => switch (typeKey) {
  'server' => Ico.server,
  'switch' => Ico.network,
  'router' => Ico.router,
  'firewall' => Ico.shield,
  _ => Ico.monitor,
};

/// Devices. Question: "which devices are not healthy, and where?" Primary
/// action: Add device. Filters live in the URL (`?network=`, `?status=`).
class DevicesScreen extends ConsumerStatefulWidget {
  /// Creates the screen with initial filters from the URL.
  const DevicesScreen({super.key, this.networkId, this.status});

  /// Network filter.
  final String? networkId;

  /// Status filter (`online`, `offline`, `unknown`).
  final String? status;

  @override
  ConsumerState<DevicesScreen> createState() => _DevicesScreenState();
}

class _DevicesScreenState extends ConsumerState<DevicesScreen> {
  String _q = '';
  final _search = FocusNode();

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  void _setFilter({String? network, String? status}) {
    final n = network ?? widget.networkId ?? 'all';
    final s = status ?? widget.status ?? 'all';
    context.go(Uri(path: '/devices', queryParameters: {if (n != 'all') 'network': n, if (s != 'all') 'status': s}).toString());
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final fleet = ref.watch(fleetProvider);
    final admin = ref.watch(sessionProvider).value?.isAdmin ?? false;
    final f = fleet.value;
    final status = widget.status ?? 'all';
    final net = widget.networkId ?? 'all';
    final q = _q.trim().toLowerCase();
    final scoped = (f?.devices ?? const <DeviceView>[]).where((d) => net == 'all' || d.networkId == net).toList();
    int count(StatusKind s) => scoped.where((d) => d.status == s).length;
    final list = scoped.where((d) => (status == 'all' || d.status.name == status) && (q.isEmpty || d.searchText.contains(q))).toList();

    final toolbar = Wrap(
      spacing: Space.s2,
      runSpacing: Space.s2,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        Focus(
          focusNode: _search,
          child: SearchInput(
            hint: 'Search by name, address, type or group',
            width: context.sizeClass == SizeClass.expanded ? 320 : null,
            onChanged: (v) => setState(() => _q = v),
          ),
        ),
        if (f != null)
          SelectBox<String>(
            label: 'Network',
            value: f.networks.any((n) => n.id == net) ? net : 'all',
            items: [('all', 'All networks'), for (final n in f.networks) (n.id, n.name)],
            onChanged: (v) => _setFilter(network: v),
          ),
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Segmented<String>(
            value: status,
            onChanged: (v) => _setFilter(status: v),
            options: [
              ('all', 'All ${scoped.length}'),
              ('online', 'Online ${count(StatusKind.online)}'),
              ('offline', 'Offline ${count(StatusKind.offline)}'),
              ('unknown', 'Unknown ${count(StatusKind.unknown)}'),
            ],
          ),
        ),
      ],
    );

    return CallbackShortcuts(
      bindings: {const SingleActivator(LogicalKeyboardKey.slash): () => _search.children.firstOrNull?.requestFocus()},
      child: PageBody(
        children: [
          PageHeader(
            title: 'Devices',
            subtitle: const Text('Everything monitored across your networks, by ICMP, TCP or HTTP checks.'),
            actions: [if (admin) GoButton(label: 'Add device', icon: Ico.plus, variant: ButtonVariant.primary, onPressed: () => showAddDevice(context))],
          ),
          toolbar,
          const SizedBox(height: Space.s3),
          if (f == null && fleet.hasError)
            LoadError(fleet.error!)
          else
            Box(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (f == null)
                    const SkeletonRows(rows: 6)
                  else
                    GoTable(
                      columns: const [
                        GoColumn('Device', flex: 3),
                        GoColumn('Address', flex: 2, minClass: SizeClass.medium),
                        GoColumn('Network', flex: 2, minClass: SizeClass.expanded),
                        GoColumn('Method', width: 112, minClass: SizeClass.expanded),
                        GoColumn('Status', width: 120),
                        GoColumn('Updated', width: 128, minClass: SizeClass.medium),
                        GoColumn('', width: 52),
                      ],
                      empty: f.devices.isEmpty
                          ? EmptyState(
                              icon: Ico.server,
                              title: 'No devices yet',
                              body: 'Add a device by IP address or hostname; then add ICMP, TCP or HTTP checks to start monitoring it.',
                              actions: [if (admin) GoButton(label: 'Add device', icon: Ico.plus, onPressed: () => showAddDevice(context))],
                            )
                          : EmptyState(
                              icon: Ico.searchX,
                              title: 'No devices match',
                              body: 'Try a different name, address or group, or clear the filters.',
                              actions: [
                                GoButton(
                                  label: 'Clear filters',
                                  onPressed: () => setState(() {
                                    _q = '';
                                    context.go('/devices');
                                  }),
                                ),
                              ],
                            ),
                      rows: [
                        for (final d in list)
                          GoRow(
                            semanticLabel: '${d.name}, ${d.status.name}',
                            onTap: () => context.go('/devices/${d.id}'),
                            cells: [
                              Row(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  SizedBox(width: 28, height: 28, child: Icon(deviceIcon(d.typeKey), size: 16, color: t.textDisabled)),
                                  const SizedBox(width: Space.s3),
                                  Expanded(
                                    child: Column(
                                      crossAxisAlignment: CrossAxisAlignment.start,
                                      children: [
                                        Text(
                                          d.name,
                                          style: Typo.mono.copyWith(fontWeight: FontWeight.w600, color: t.textPrimary),
                                          overflow: TextOverflow.ellipsis,
                                        ),
                                        const SizedBox(height: 2),
                                        Text([d.type, if (d.icmpBlocked) 'ICMP blocked'].join(' · '), style: Typo.meta.copyWith(color: t.textSecondary)),
                                        if (context.sizeClass == SizeClass.compact) Text(d.host, style: Typo.monoSmall.copyWith(color: t.textSecondary)),
                                        if (d.group.isNotEmpty) ...[const SizedBox(height: 6), Align(alignment: Alignment.centerLeft, child: GoTag(d.group))],
                                      ],
                                    ),
                                  ),
                                ],
                              ),
                              CopyAddress(d.host),
                              Text(d.networkName, style: Typo.body.copyWith(color: t.textSecondary)),
                              Text(d.agent ? 'Agent' : 'Agentless', style: Typo.body.copyWith(color: t.textSecondary)),
                              StatusChip(d.status),
                              Tooltip(
                                message: absolute(d.updatedAt),
                                child: Text(ago(d.updatedAt), style: Typo.numeric.copyWith(color: t.textSecondary)),
                              ),
                              DeviceActionsMenu(device: d, admin: admin),
                            ],
                          ),
                      ],
                    ),
                  if (f != null)
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: Space.s4, vertical: Space.s3),
                      decoration: BoxDecoration(
                        border: Border(top: BorderSide(color: t.borderSubtle)),
                      ),
                      child: Text('Showing ${list.length} of ${scoped.length} devices', style: Typo.small.copyWith(color: t.textSecondary)),
                    ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}
