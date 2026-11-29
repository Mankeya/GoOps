# Flutter testing patterns

## Widget test with fake repository and theme
```dart
testWidgets('shows empty state when there are no devices', (tester) async {
  final repo = FakeDevicesRepository(devices: const []);
  await tester.pumpWidget(testApp(devicesRepository: repo, child: const DevicesScreen()));
  await tester.pump(); // bounded; avoid pumpAndSettle with endless animations
  expect(find.text('No devices yet'), findsOneWidget);
  expect(find.widgetWithText(FilledButton, 'Add device'), findsOneWidget);
});
```
`testApp` wraps the widget in the app's real theme, localization and fake providers, so tests exercise the design system.

## Responsive test
Set `tester.view.physicalSize` and `devicePixelRatio` for 360x800, 768x1024, 1280x800; reset with `addTearDown(tester.view.reset)`. Assert the expected navigation widget per class.

## Text scale
Wrap with `MediaQuery(data: ..., textScaler: TextScaler.linear(2.0))` and assert no overflow exceptions (Flutter reports them as test failures).

## Golden tests
For design-system components only. Load bundled fonts in `setUpAll`. Update with `flutter test --update-goldens` deliberately and review diffs.

## Realtime
Provide a fake channel/stream: emit events, drop the connection, assert the stale banner, reconnect, assert resync call to the repository.

## Commands
`flutter analyze`, `flutter test`, `flutter test --coverage`, `flutter test integration_test -d <device>`.
