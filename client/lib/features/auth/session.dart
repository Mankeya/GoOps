import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../api/go_ops_api.dart' as api;
import '../../core/network.dart';

/// The signed-in user.
class SessionUser {
  /// Creates a user.
  const SessionUser({required this.email, required this.isAdmin});

  /// E-mail (login).
  final String email;

  /// Admins can write; users read only (ADR 0007).
  final bool isAdmin;

  /// Two-letter initials for the avatar.
  String get initials {
    final name = email.split('@').first;
    final parts = name.split(RegExp(r'[._-]')).where((p) => p.isNotEmpty).toList();
    final letters = parts.length > 1 ? '${parts[0][0]}${parts[1][0]}' : name.substring(0, name.length.clamp(0, 2));
    return letters.toUpperCase();
  }
}

/// Session state: null when signed out. Tokens live only in httpOnly
/// cookies; nothing is stored in the browser (ADR 0007, 0009).
class Session extends AsyncNotifier<SessionUser?> {
  @override
  Future<SessionUser?> build() async {
    ref.listen(signedOutSignal, (_, _) => state = const AsyncData(null));
    try {
      return _map(await ref.read(apiProvider).auth.getMe());
    } on Object catch (e) {
      final f = Failure.from(e);
      if (f is AuthFailure) return null;
      throw f;
    }
  }

  /// Signs in; throws [Failure] on bad credentials.
  Future<void> signIn(String email, String password) async {
    final a = ref.read(apiProvider);
    try {
      await a.auth.login(
        body: api.UserLogin(email: email, password: password),
      );
      state = AsyncData(_map(await a.auth.getMe()));
    } on Object catch (e) {
      throw Failure.from(e);
    }
  }

  /// Signs out (revokes the refresh token family server-side).
  Future<void> signOut() async {
    try {
      await ref.read(apiProvider).auth.logout();
    } on Object catch (_) {
      // The cookies expire anyway; the user is signed out locally.
    }
    state = const AsyncData(null);
  }

  SessionUser _map(api.User u) => SessionUser(email: u.email, isAdmin: u.role == api.Role.admin);
}

/// Current session.
final sessionProvider = AsyncNotifierProvider<Session, SessionUser?>(Session.new);
