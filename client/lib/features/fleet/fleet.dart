import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../api/go_ops_api.dart' as api;
import '../../core/network.dart';
import '../../core/polling.dart';
import '../../design_system/components.dart';

/// Device status as the UI shows it.
StatusKind statusKind(api.DeviceStatus s) => switch (s) {
  api.DeviceStatus.up => StatusKind.online,
  api.DeviceStatus.down => StatusKind.offline,
  api.DeviceStatus.unknown => StatusKind.unknown,
};

/// A device with its network name resolved.
class DeviceView {
  /// Creates the view.
  const DeviceView({
    required this.id,
    required this.name,
    required this.host,
    required this.type,
    required this.group,
    required this.agent,
    required this.status,
    required this.icmpBlocked,
    required this.networkId,
    required this.networkName,
    required this.intervalSeconds,
    required this.timeoutSeconds,
    required this.createdAt,
    required this.updatedAt,
  });

  /// Device id.
  final String id;

  /// Name (e.g. `core-sw-01`).
  final String name;

  /// IP or hostname.
  final String host;

  /// Type word (Server, Switch, ...).
  final String type;

  /// Group label, may be empty.
  final String group;

  /// Monitored by an agent (v0.5) instead of agentless checks.
  final bool agent;

  /// Current status.
  final StatusKind status;

  /// ICMP down while TCP/HTTP is up (ADR 0017).
  final bool icmpBlocked;

  /// Network id.
  final String networkId;

  /// Network name.
  final String networkName;

  /// Default check interval.
  final int intervalSeconds;

  /// Default check timeout.
  final int timeoutSeconds;

  /// Created at.
  final DateTime createdAt;

  /// Last change of the device record or its status.
  final DateTime updatedAt;

  /// Icon key by type.
  String get typeKey => type.toLowerCase();

  /// Text matched by the search box.
  String get searchText => '$name $host $type $group $networkName'.toLowerCase();
}

/// A network (site).
class NetworkView {
  /// Creates the view.
  const NetworkView({required this.id, required this.name, required this.description, required this.createdAt});

  /// Id.
  final String id;

  /// Name.
  final String name;

  /// Description, may be empty.
  final String description;

  /// Created at.
  final DateTime createdAt;
}

/// Everything the overview, devices and networks screens need.
class Fleet {
  /// Creates the fleet.
  const Fleet(this.networks, this.devices);

  /// Networks by name.
  final List<NetworkView> networks;

  /// Devices by name.
  final List<DeviceView> devices;

  /// Devices with [s].
  int count(StatusKind s) => devices.where((d) => d.status == s).length;

  /// Devices of [networkId].
  List<DeviceView> inNetwork(String networkId) => devices.where((d) => d.networkId == networkId).toList();
}

String _typeWord(api.DeviceType t) => switch (t) {
  api.DeviceType.server => 'Server',
  api.DeviceType.switch2 => 'Switch',
  api.DeviceType.router => 'Router',
  api.DeviceType.firewall => 'Firewall',
  api.DeviceType.other => 'Other',
};

/// Maps a device DTO.
DeviceView mapDevice(api.Device d, Map<String, String> networkNames) => DeviceView(
  id: d.id,
  name: d.name,
  host: d.host,
  type: _typeWord(d.type),
  group: d.group,
  agent: d.method == api.DeviceMethod.agent,
  status: statusKind(d.status),
  icmpBlocked: d.icmpBlocked,
  networkId: d.networkId,
  networkName: networkNames[d.networkId] ?? '—',
  intervalSeconds: d.intervalSeconds,
  timeoutSeconds: d.timeoutSeconds,
  createdAt: d.createdAt,
  updatedAt: d.updatedAt,
);

/// Loads all networks and devices (pages of 200, up to the v1.0 target of
/// 1,000 devices); refreshed on every poll tick.
final fleetProvider = FutureProvider<Fleet>((ref) async {
  ref.watch(pollTickProvider);
  final a = ref.watch(apiProvider);
  try {
    final nets = <NetworkView>[];
    String? cursor;
    do {
      final page = await a.networks.listNetworks(limit: 200, cursor: cursor);
      nets.addAll(page.items.map((n) => NetworkView(id: n.id, name: n.name, description: n.description, createdAt: n.createdAt)));
      cursor = page.nextCursor;
    } while (cursor != null);
    final names = {for (final n in nets) n.id: n.name};
    final devices = <DeviceView>[];
    cursor = null;
    do {
      final page = await a.devices.listDevices(limit: 200, cursor: cursor);
      devices.addAll(page.items.map((d) => mapDevice(d, names)));
      cursor = page.nextCursor;
    } while (cursor != null && devices.length < 5000);
    nets.sort((x, y) => x.name.compareTo(y.name));
    devices.sort((x, y) => x.name.compareTo(y.name));
    return Fleet(nets, devices);
  } on Object catch (e) {
    throw Failure.from(e);
  }
});
