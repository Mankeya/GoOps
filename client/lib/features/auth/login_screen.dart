import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/network.dart';
import '../../design_system/components.dart';
import '../../design_system/tokens.dart';
import 'session.dart';

/// Sign-in screen. Question: "how do I get in?"; one action: Sign in.
class LoginScreen extends ConsumerStatefulWidget {
  /// Creates the screen.
  const LoginScreen({super.key});

  @override
  ConsumerState<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends ConsumerState<LoginScreen> {
  final _email = TextEditingController();
  final _password = TextEditingController();
  final _form = GlobalKey<FormState>();
  String? _error;
  bool _busy = false;

  @override
  void dispose() {
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!(_form.currentState?.validate() ?? false)) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(sessionProvider.notifier).signIn(_email.text.trim(), _password.text);
    } on Failure catch (f) {
      setState(() => _error = f is AuthFailure || f is ValidationFailure ? 'E-mail or password is incorrect.' : f.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    InputDecoration deco(String hint) => InputDecoration(hintText: hint);
    Widget label(String text) => Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Text(text, style: Typo.label.copyWith(color: t.textPrimary)),
    );
    return Scaffold(
      backgroundColor: t.bgCanvas,
      body: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(Space.s4),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 360),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    Container(
                      width: 22,
                      height: 22,
                      decoration: BoxDecoration(
                        border: Border.all(color: t.borderStrong),
                        borderRadius: BorderRadius.circular(Shape.radiusSm),
                      ),
                      child: Icon(Ico.radar, size: 13, color: t.textSecondary),
                    ),
                    const SizedBox(width: Space.s2),
                    Text('GoOps', style: Typo.brand.copyWith(color: t.textPrimary)),
                  ],
                ),
                const SizedBox(height: Space.s6),
                Text('Sign in', style: Typo.title.copyWith(color: t.textPrimary)),
                const SizedBox(height: Space.s1),
                Text('Use the account your administrator created.', style: Typo.body.copyWith(color: t.textSecondary)),
                const SizedBox(height: Space.s5),
                Box(
                  padding: const EdgeInsets.all(Space.s5),
                  child: Form(
                    key: _form,
                    child: AutofillGroup(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          label('E-mail'),
                          TextFormField(
                            controller: _email,
                            autofocus: true,
                            keyboardType: TextInputType.emailAddress,
                            autofillHints: const [AutofillHints.username, AutofillHints.email],
                            textInputAction: TextInputAction.next,
                            style: Typo.body.copyWith(color: t.textPrimary),
                            decoration: deco('admin@example.com'),
                            validator: (v) => v == null || !v.contains('@') ? 'Enter your e-mail address.' : null,
                          ),
                          const SizedBox(height: Space.s4),
                          label('Password'),
                          TextFormField(
                            controller: _password,
                            obscureText: true,
                            autofillHints: const [AutofillHints.password],
                            style: Typo.body.copyWith(color: t.textPrimary),
                            decoration: deco(''),
                            onFieldSubmitted: (_) => _submit(),
                            validator: (v) => v == null || v.isEmpty ? 'Enter your password.' : null,
                          ),
                          if (_error != null) ...[
                            const SizedBox(height: Space.s4),
                            Semantics(
                              liveRegion: true,
                              child: Row(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Padding(
                                    padding: const EdgeInsets.only(top: 3),
                                    child: Icon(Ico.circleX, size: 14, color: t.danger),
                                  ),
                                  const SizedBox(width: Space.s2),
                                  Expanded(
                                    child: Text(_error!, style: Typo.label.copyWith(color: t.danger)),
                                  ),
                                ],
                              ),
                            ),
                          ],
                          const SizedBox(height: Space.s5),
                          GoButton(label: 'Sign in', variant: ButtonVariant.primary, busy: _busy, onPressed: _submit),
                        ],
                      ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
