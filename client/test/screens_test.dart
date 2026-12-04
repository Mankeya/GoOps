import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:goops_client/core/network.dart';
import 'package:goops_client/core/polling.dart';
import 'package:goops_client/design_system/components.dart';
import 'package:goops_client/design_system/theme.dart';
import 'package:goops_client/features/auth/session.dart';
import 'package:goops_client/features/devices/devices_screen.dart';
import 'package:goops_client/features/fleet/fleet.dart';
import 'package:goops_client/features/monitoring/probe_data.dart';
import 'package:goops_client/features/overview/overview_screen.dart';
import 'package:material_ui/material_ui.dart';

final _created = DateTime.utc(2026, 11, 29);

DeviceView _device(String id, String name, String host, StatusKind status, {String net = 'n1', String netName = 'Headquarters', String group = ''}) =>
    DeviceView(
      id: id,
      name: name,
      host: host,
      type: 'Server',
      group: group,
      agent: false,
      status: status,
      icmpBlocked: false,
      networkId: net,
      networkName: netName,
      intervalSeconds: 30,
      timeoutSeconds: 5,
      createdAt: _created,
      updatedAt: _created,
    );

final _fleet = Fleet(
  [
    NetworkView(id: 'n1', name: 'Headquarters', description: '', createdAt: _created),
    NetworkView(id: 'n2', name: 'filial-sp', description: '', createdAt: _created),
  ],
  [
    _device('d1', 'fw-edge-01', '10.20.4.1', StatusKind.online, group: 'edge'),
    _device('d2', 'srv-backup-02', '10.20.8.22', StatusKind.offline),
    _device('d3', 'nas-filial-sp', '172.16.10.20', StatusKind.unknown, net: 'n2', netName: 'filial-sp'),
  ],
);

class _FakeSession extends Session {
  _FakeSession(this.user);
  final SessionUser? user;
  @override
  Future<SessionUser?> build() async => user;
}

Future<void> _pump(WidgetTester tester, Widget screen, {double width = 1280, bool admin = true, Fleet? fleet}) async {
  tester.view.physicalSize = Size(width, 1600);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        fleetProvider.overrideWith((ref) async => fleet ?? _fleet),
        sessionProvider.overrideWith(() => _FakeSession(SessionUser(email: 'admin@example.com', isAdmin: admin))),
        probeProvider.overrideWith(
          (ref) async => ProbeView(leader: true, leaderSince: _created, checks: 4, icmpAvailable: true, icmpTestedAt: _created, breakers: const []),
        ),
        pollTickProvider.overrideWith((ref) => Stream.value(0)),
        clockProvider.overrideWith((ref) => Stream.value(DateTime.now())),
      ],
      child: MaterialApp(
        theme: buildTheme(Brightness.light),
        home: Scaffold(body: screen),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('devices: rows, status counts and search', (tester) async {
    await _pump(tester, const DevicesScreen());
    expect(find.text('fw-edge-01'), findsOneWidget);
    expect(find.text('Offline 1'), findsOneWidget);
    expect(find.text('Showing 3 of 3 devices'), findsOneWidget);
    expect(find.text('Add device'), findsOneWidget);

    await tester.enterText(find.byType(TextField), '172.16');
    await tester.pumpAndSettle();
    expect(find.text('nas-filial-sp'), findsOneWidget);
    expect(find.text('fw-edge-01'), findsNothing);
    expect(find.text('Showing 1 of 3 devices'), findsOneWidget);

    await tester.enterText(find.byType(TextField), 'no-such-device');
    await tester.pumpAndSettle();
    expect(find.text('No devices match'), findsOneWidget);
  });

  testWidgets('devices: status filter from the URL and read-only users', (tester) async {
    await _pump(tester, const DevicesScreen(status: 'offline'), admin: false);
    expect(find.text('srv-backup-02'), findsOneWidget);
    expect(find.text('fw-edge-01'), findsNothing);
    expect(find.text('Add device'), findsNothing);
  });

  testWidgets('devices: compact width hides columns and keeps the address inline', (tester) async {
    await _pump(tester, const DevicesScreen(), width: 360);
    expect(tester.takeException(), isNull);
    expect(find.text('ADDRESS'), findsNothing);
    expect(find.text('10.20.4.1'), findsOneWidget);
  });

  testWidgets('devices: empty fleet explains what to do', (tester) async {
    await _pump(tester, const DevicesScreen(), fleet: const Fleet([], []));
    expect(find.text('No devices yet'), findsOneWidget);
  });

  testWidgets('overview: problems first, probe panel', (tester) async {
    await _pump(tester, const OverviewScreen());
    expect(find.text('Needs attention'), findsOneWidget);
    expect(find.textContaining('Device unreachable', findRichText: true), findsOneWidget);
    expect(find.textContaining('No recent result', findRichText: true), findsOneWidget);
    expect(find.text('Running'), findsOneWidget);
    expect(find.text('1 / 2 online'), findsOneWidget);
  });

  testWidgets('overview: works at 360 px and with 200 % text', (tester) async {
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    await _pump(tester, const OverviewScreen(), width: 360);
    expect(find.text('Overview'), findsOneWidget);
  });

  test('ApiHealth defaults to fresh', () => expect(const ApiHealth().stale, isFalse));
}
