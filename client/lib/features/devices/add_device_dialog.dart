import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/go_ops_api.dart' as api;
import '../../core/network.dart';
import '../../core/polling.dart';
import '../../design_system/components.dart';
import '../../design_system/tokens.dart';
import '../fleet/fleet.dart';

/// Opens the Add device dialog; on success goes to the new device.
Future<void> showAddDevice(BuildContext context) =>
    showDialog<void>(context: context, barrierColor: context.tokens.scrim, builder: (_) => const _AddDeviceDialog());

class _AddDeviceDialog extends ConsumerStatefulWidget {
  const _AddDeviceDialog();

  @override
  ConsumerState<_AddDeviceDialog> createState() => _AddDeviceDialogState();
}

class _AddDeviceDialogState extends ConsumerState<_AddDeviceDialog> {
  final _form = GlobalKey<FormState>();
  final _name = TextEditingController();
  final _host = TextEditingController();
  final _group = TextEditingController();
  String? _network;
  api.DeviceType _type = api.DeviceType.server;
  bool _busy = false;
  String? _error;
  Map<String, String> _fieldErrors = const {};

  @override
  void dispose() {
    _name.dispose();
    _host.dispose();
    _group.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!(_form.currentState?.validate() ?? false)) return;
    setState(() {
      _busy = true;
      _error = null;
      _fieldErrors = const {};
    });
    try {
      final d = await ref
          .read(apiProvider)
          .devices
          .createDevice(
            body: api.DeviceCreate(
              networkId: _network!,
              name: _name.text.trim(),
              host: _host.text.trim(),
              type: _type,
              group: _group.text.trim().isEmpty ? null : _group.text.trim(),
              method: api.DeviceMethod.agentless,
            ),
          );
      if (!mounted) return;
      ref.invalidate(pollTickProvider);
      Navigator.pop(context);
      showToast(context, 'Added ${d.name}');
      context.go('/devices/${d.id}');
    } on Object catch (e) {
      final f = Failure.from(e);
      setState(() {
        _error = f.message;
        if (f is ValidationFailure) _fieldErrors = f.fields;
      });
      _form.currentState?.validate();
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final nets = ref.watch(fleetProvider).value?.networks ?? const <NetworkView>[];
    _network ??= nets.isEmpty ? null : nets.first.id;
    Widget field(String label, String hint, TextEditingController c, String key, {String? help, bool required = true}) => Padding(
      padding: const EdgeInsets.only(bottom: Space.s4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(required ? label : '$label (optional)', style: Typo.label.copyWith(color: t.textPrimary)),
          const SizedBox(height: 6),
          TextFormField(
            controller: c,
            style: (key == 'name' || key == 'host' ? Typo.mono : Typo.body).copyWith(color: t.textPrimary),
            decoration: InputDecoration(
              hintText: hint,
              helperText: help,
              helperStyle: Typo.meta.copyWith(color: t.textSecondary),
            ),
            validator: (v) => _fieldErrors[key] ?? (required && (v == null || v.trim().isEmpty) ? 'Enter the ${label.toLowerCase()}.' : null),
            onChanged: (_) {
              if (_fieldErrors.containsKey(key)) setState(() => _fieldErrors = {..._fieldErrors}..remove(key));
            },
          ),
        ],
      ),
    );
    return AlertDialog(
      title: Text('Add device', style: Typo.heading.copyWith(color: t.textPrimary)),
      content: SizedBox(
        width: 420,
        child: Form(
          key: _form,
          child: SingleChildScrollView(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              mainAxisSize: MainAxisSize.min,
              children: [
                field('Name', 'core-sw-01', _name, 'name'),
                field('IP address or hostname', '10.20.4.17', _host, 'host', help: 'IPv4, IPv6 or DNS name; unique per network.'),
                Text('Network', style: Typo.label.copyWith(color: t.textPrimary)),
                const SizedBox(height: 6),
                if (_network != null)
                  SelectBox<String>(
                    label: 'Network',
                    value: _network!,
                    items: [for (final n in nets) (n.id, n.name)],
                    onChanged: (v) => setState(() => _network = v),
                  ),
                const SizedBox(height: Space.s4),
                Text('Type', style: Typo.label.copyWith(color: t.textPrimary)),
                const SizedBox(height: 6),
                SelectBox<api.DeviceType>(
                  label: 'Type',
                  value: _type,
                  items: [for (final v in api.DeviceType.values) (v, v.value[0].toUpperCase() + v.value.substring(1))],
                  onChanged: (v) => setState(() => _type = v),
                ),
                const SizedBox(height: Space.s4),
                field('Group', 'datacenter-a', _group, 'group', required: false),
                if (_error != null && _fieldErrors.isEmpty) Text(_error!, style: Typo.label.copyWith(color: t.danger)),
              ],
            ),
          ),
        ),
      ),
      actions: [
        GoButton(label: 'Cancel', onPressed: () => Navigator.pop(context)),
        GoButton(label: 'Add device', variant: ButtonVariant.primary, busy: _busy, onPressed: _network == null ? null : _submit),
      ],
    );
  }
}
