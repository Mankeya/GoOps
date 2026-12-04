import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/go_ops_api.dart';

/// Origin of the API. The web build is served by goops-server on the API
/// origin (ADR 0009), so the default is the page's own origin; CORS stays
/// closed. `--dart-define=GOOPS_API_ORIGIN=...` overrides it for tests.
String apiOrigin() {
  const fromEnv = String.fromEnvironment('GOOPS_API_ORIGIN');
  return fromEnv.isNotEmpty ? fromEnv : Uri.base.origin;
}

/// A failed API call, mapped from problem+json (RFC 9457) or a transport error.
sealed class Failure implements Exception {
  const Failure(this.message);

  /// Text safe to show to the user.
  final String message;

  /// Maps any error of a repository call to a [Failure].
  static Failure from(Object error) {
    if (error is Failure) return error;
    if (error is DioException) {
      final res = error.response;
      if (res == null) {
        return const NetworkFailure('Cannot reach the GoOps server. Check your connection and try again.');
      }
      final data = res.data;
      final detail = data is Map && data['detail'] is String ? data['detail'] as String : null;
      final fields = <String, String>{};
      if (data is Map && data['errors'] is List) {
        for (final e in data['errors'] as List<Object?>) {
          if (e is Map && e['field'] is String && e['message'] is String) fields[e['field'] as String] = e['message'] as String;
        }
      }
      return switch (res.statusCode) {
        401 => const AuthFailure('Your session has ended. Sign in again.'),
        403 => ForbiddenFailure(detail ?? 'You do not have permission for this action.'),
        404 => NotFoundFailure(detail ?? 'Not found.'),
        400 || 409 || 422 => ValidationFailure(detail ?? 'Some fields are invalid.', fields),
        429 => RequestFailure(detail ?? 'Too many attempts. Wait a moment and try again.'),
        _ => RequestFailure(detail ?? 'The server could not complete the request (${res.statusCode}).'),
      };
    }
    return RequestFailure('Unexpected error: $error');
  }

  @override
  String toString() => message;
}

/// No response: offline, server down or timeout.
final class NetworkFailure extends Failure {
  /// Creates the failure.
  const NetworkFailure(super.message);
}

/// 401 after a failed refresh.
final class AuthFailure extends Failure {
  /// Creates the failure.
  const AuthFailure(super.message);
}

/// 403.
final class ForbiddenFailure extends Failure {
  /// Creates the failure.
  const ForbiddenFailure(super.message);
}

/// 404.
final class NotFoundFailure extends Failure {
  /// Creates the failure.
  const NotFoundFailure(super.message);
}

/// 400/409/422 with per-field messages.
final class ValidationFailure extends Failure {
  /// Creates the failure.
  const ValidationFailure(super.message, this.fields);

  /// Field name to message.
  final Map<String, String> fields;
}

/// Any other error response.
final class RequestFailure extends Failure {
  /// Creates the failure.
  const RequestFailure(super.message);
}

/// Health of the connection to the API, fed by every response: the UI shows
/// "updated N s ago" and a stale banner after 3 failures in a row (ADR 0009).
class ApiHealth {
  /// Creates a state.
  const ApiHealth({this.lastOk, this.failures = 0});

  /// Time of the last successful response.
  final DateTime? lastOk;

  /// Consecutive transport or 5xx failures.
  final int failures;

  /// Whether the data on screen should be marked stale.
  bool get stale => failures >= 3;
}

/// Tracks [ApiHealth].
class ConnectionMonitor extends Notifier<ApiHealth> {
  @override
  ApiHealth build() => const ApiHealth();

  /// Records a successful response.
  void ok() => state = ApiHealth(lastOk: DateTime.now());

  /// Records a failed request.
  void failed() => state = ApiHealth(lastOk: state.lastOk, failures: state.failures + 1);
}

/// Connection health.
final connectionProvider = NotifierProvider<ConnectionMonitor, ApiHealth>(ConnectionMonitor.new);

/// Set when a refresh fails; the router sends the user to sign in.
final signedOutSignal = NotifierProvider<_Signal, int>(_Signal.new);

class _Signal extends Notifier<int> {
  @override
  int build() => 0;
  void fire() => state++;
}

/// The Dio instance: timeouts, the single-flight refresh on 401 and the
/// connection monitor. Cookies are sent by the browser (same origin).
final dioProvider = Provider<Dio>((ref) {
  final dio = Dio(
    BaseOptions(
      baseUrl: apiOrigin(),
      connectTimeout: const Duration(seconds: 10),
      receiveTimeout: const Duration(seconds: 15),
      sendTimeout: const Duration(seconds: 10),
    ),
  );
  Future<bool>? refreshing;
  dio.interceptors.add(
    InterceptorsWrapper(
      onResponse: (res, handler) {
        ref.read(connectionProvider.notifier).ok();
        handler.next(res);
      },
      onError: (err, handler) async {
        final status = err.response?.statusCode;
        if (status == null || status >= 500) ref.read(connectionProvider.notifier).failed();
        if (status != null && status < 500) ref.read(connectionProvider.notifier).ok();
        final path = err.requestOptions.path;
        final retried = err.requestOptions.extra['goops.retried'] == true;
        if (status != 401 || path.startsWith('/api/v1/auth/') || retried) {
          handler.next(err);
          return;
        }
        // One refresh for all requests that failed with 401 at the same time.
        refreshing ??= dio.post<void>('/api/v1/auth/refresh').then((_) => true, onError: (Object _) => false).whenComplete(() => refreshing = null);
        if (!await refreshing!) {
          ref.read(signedOutSignal.notifier).fire();
          handler.next(err);
          return;
        }
        try {
          final opts = err.requestOptions..extra['goops.retried'] = true;
          handler.resolve(await dio.fetch<Object?>(opts));
        } on DioException catch (e) {
          handler.next(e);
        }
      },
    ),
  );
  return dio;
});

/// The generated API client (lib/api, from api/openapi.yaml).
final apiProvider = Provider<GoOpsApi>((ref) => GoOpsApi(ref.watch(dioProvider)));
