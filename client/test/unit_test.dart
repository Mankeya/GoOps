import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:goops_client/api/exports.dart' as api;
import 'package:goops_client/core/format.dart';
import 'package:goops_client/core/network.dart';
import 'package:goops_client/design_system/tokens.dart';
import 'package:goops_client/features/auth/session.dart';
import 'package:goops_client/features/shell/app_shell.dart';

void main() {
  group('format', () {
    final now = DateTime(2026, 12, 3, 20, 9);
    test('ago', () {
      expect(ago(now, now), 'Now');
      expect(ago(now.subtract(const Duration(seconds: 42)), now), '42 s ago');
      expect(ago(now.subtract(const Duration(minutes: 12)), now), '12 min ago');
      expect(ago(now.subtract(const Duration(hours: 3)), now), '3 h ago');
      expect(ago(DateTime(2026, 12, 2, 14, 2), now), 'Yesterday 14:02');
      expect(ago(DateTime(2026, 11, 20, 8), now), 'Nov 20, 2026');
    });
    test('ms', () {
      expect(ms(null), '—');
      expect(ms(0.084), '0.1 ms');
      expect(ms(4.27), '4.3 ms');
      expect(ms(148.3), '148 ms');
    });
    test('every and span', () {
      expect(every(30), 'every 30 s');
      expect(every(300), 'every 5 min');
      expect(every(90), 'every 90 s');
      expect(span(const Duration(minutes: 185)), '3 h 5 min');
    });
  });

  group('Failure.from', () {
    DioException err(int? status, [Object? data]) => DioException(
      requestOptions: RequestOptions(path: '/api/v1/devices'),
      response: status == null ? null : Response<Object?>(requestOptions: RequestOptions(), statusCode: status, data: data),
      type: status == null ? DioExceptionType.connectionError : DioExceptionType.badResponse,
    );

    test('maps problem+json and transport errors', () {
      expect(Failure.from(err(null)), isA<NetworkFailure>());
      expect(Failure.from(err(401)), isA<AuthFailure>());
      expect(Failure.from(err(404, {'detail': 'The device does not exist.'})).message, 'The device does not exist.');
      final v = Failure.from(
        err(400, {
          'detail': 'One or more fields are invalid.',
          'errors': [
            {'field': 'host', 'code': 'host.invalid', 'message': 'Enter an IPv4 or IPv6 address or a hostname.'},
          ],
        }),
      );
      expect(v, isA<ValidationFailure>());
      expect((v as ValidationFailure).fields['host'], 'Enter an IPv4 or IPv6 address or a hostname.');
      expect(Failure.from(err(503)), isA<RequestFailure>());
    });
  });

  test('ApiHealth is stale after 3 failures', () {
    expect(const ApiHealth(failures: 2).stale, isFalse);
    expect(const ApiHealth(failures: 3).stale, isTrue);
  });

  test('browser tab title names the current page', () {
    expect(tabTitleOf('/'), 'GoOps · Overview');
    expect(tabTitleOf('/devices/0193f2'), 'GoOps · Devices');
    expect(tabTitleOf('/monitoring'), 'GoOps · Monitoring');
    expect(tabTitleOf('/design'), 'GoOps · Page not found');
  });

  test('size classes follow the breakpoints', () {
    expect(SizeClass.of(360), SizeClass.compact);
    expect(SizeClass.of(768), SizeClass.medium);
    expect(SizeClass.of(1280), SizeClass.expanded);
  });

  test('check state tolerates a null or new reason (regression)', () {
    Map<String, Object?> state(Object? reason) => {
      'status': 'up',
      'reason': reason,
      'since': '2026-12-03T23:50:37Z',
      'lastResultAt': null,
      'lastOutcome': null,
      'latencyMs': null,
      'flapping': false,
    };
    expect(api.CheckState.fromJson(state(null)).reason, isNull);
    expect(api.CheckState.fromJson(state('quantum_noise')).reason?.value, 'quantum_noise');
  });

  test('initials', () {
    expect(const SessionUser(email: 'admin@example.com', isAdmin: true).initials, 'AD');
    expect(const SessionUser(email: 'gabriel.manke@x.io', isAdmin: false).initials, 'GM');
  });
}
