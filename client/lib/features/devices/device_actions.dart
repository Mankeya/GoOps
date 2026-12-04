import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/network.dart';
import '../../core/polling.dart';
import '../../design_system/components.dart';
import '../../design_system/tokens.dart';
import '../fleet/fleet.dart';

/// Row and page menu of a device: open, copy address, remove (admins).
class DeviceActionsMenu extends ConsumerWidget {
  /// Creates the menu.
  const DeviceActionsMenu({super.key, required this.device, required this.admin, this.openDetails = true, this.size = 28});

  /// The device.
  final DeviceView device;

  /// Admins may remove.
  final bool admin;

  /// Offer "Open details" (false on the device page).
  final bool openDetails;

  /// Button size.
  final double size;

  @override
  Widget build(BuildContext context, WidgetRef ref) => ActionsMenu(
    tooltip: 'Actions for ${device.name}',
    size: size,
    actions: [
      if (openDetails) MenuAction('Open details', Ico.panelRightOpen, () => context.go('/devices/${device.id}')),
      MenuAction('Copy address', Ico.copy, () async {
        await Clipboard.setData(ClipboardData(text: device.host));
        if (context.mounted) showToast(context, 'Copied ${device.host}');
      }),
      if (admin) MenuAction('Remove device…', Ico.trash2, () => confirmRemove(context, ref, device), danger: true, dividerBefore: true),
    ],
  );
}

/// Asks before removing [device]; names the object and the consequence.
Future<void> confirmRemove(BuildContext context, WidgetRef ref, DeviceView device) async {
  final t = context.tokens;
  final ok = await showDialog<bool>(
    context: context,
    barrierColor: t.scrim,
    builder: (c) => AlertDialog(
      title: Text('Remove ${device.name}?', style: Typo.heading.copyWith(color: t.textPrimary)),
      content: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 420),
        child: Text('Its checks stop and its results and state history are deleted. This cannot be undone.', style: Typo.body.copyWith(color: t.textSecondary)),
      ),
      actions: [
        GoButton(label: 'Cancel', onPressed: () => Navigator.pop(c, false)),
        GoButton(label: 'Remove device', icon: Ico.trash2, variant: ButtonVariant.danger, onPressed: () => Navigator.pop(c, true)),
      ],
    ),
  );
  if (ok != true || !context.mounted) return;
  try {
    await ref.read(apiProvider).devices.deleteDevice(deviceId: device.id);
    if (!context.mounted) return;
    showToast(context, 'Removed ${device.name}');
    ref.invalidate(pollTickProvider);
    if (GoRouterState.of(context).matchedLocation != '/devices') context.go('/devices');
  } on Object catch (e) {
    if (context.mounted) showToast(context, Failure.from(e).message);
  }
}
