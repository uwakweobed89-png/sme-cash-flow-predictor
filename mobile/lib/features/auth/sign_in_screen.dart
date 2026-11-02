import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/shared/dot_grid.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/solvix_monogram.dart';
import 'package:solvix/shared/stage_dots.dart';

const AppTokens _tokens = AppTokens.light;
const double _headerCorner = 36;
const double _fieldRadius = 16;
const String _tagline = 'Cash flow forecasting';

class SignInScreen extends ConsumerStatefulWidget {
  const SignInScreen({this.notice, super.key});

  final String? notice;

  @override
  ConsumerState<SignInScreen> createState() => _SignInScreenState();
}

class _SignInScreenState extends ConsumerState<SignInScreen> {
  final GlobalKey<FormState> _form = GlobalKey<FormState>();
  final TextEditingController _email = TextEditingController();
  final TextEditingController _password = TextEditingController();
  bool _busy = false;
  bool _showPassword = false;
  String? _error;

  @override
  void dispose() {
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!_form.currentState!.validate()) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    final message = await ref
        .read(sessionProvider.notifier)
        .signIn(email: _email.text.trim(), password: _password.text);
    if (!mounted) return;
    setState(() {
      _busy = false;
      _error = message;
    });
  }

  InputDecoration _decoration({
    required String hint,
    required IconData icon,
    Widget? suffix,
  }) {
    OutlineInputBorder border(Color color, double width) => OutlineInputBorder(
      borderRadius: BorderRadius.circular(_fieldRadius),
      borderSide: BorderSide(color: color, width: width),
    );
    return InputDecoration(
      hintText: hint,
      hintStyle: TextStyle(color: _tokens.slate),
      prefixIcon: Icon(icon, color: _tokens.slate),
      suffixIcon: suffix,
      filled: true,
      fillColor: _tokens.card,
      contentPadding: EdgeInsets.symmetric(
        horizontal: _tokens.spacing.s2,
        vertical: _tokens.spacing.s2,
      ),
      enabledBorder: border(_tokens.ink, _tokens.outline),
      disabledBorder: border(_tokens.ink.withValues(alpha: 0.5), 2),
      focusedBorder: border(_tokens.sapphire, _tokens.outline + 1),
      errorBorder: border(_tokens.alertText, _tokens.outline),
      focusedErrorBorder: border(_tokens.alertText, _tokens.outline + 1),
      errorStyle: TextStyle(
        color: _tokens.alertText,
        fontWeight: FontWeight.w700,
      ),
    );
  }

  Widget _labelled(String label, Widget field) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 14),
        ),
        SizedBox(height: _tokens.spacing.hairline * 2),
        field,
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final message = _error ?? widget.notice;
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle.dark.copyWith(
        statusBarColor: Colors.transparent,
      ),
      child: Scaffold(
        body: DotGrid(
          child: Align(
            alignment: Alignment.topCenter,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 480),
              child: SingleChildScrollView(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    const _Header(),
                    SafeArea(
                      top: false,
                      child: Padding(
                        padding: EdgeInsets.all(spacing.s3),
                        child: Form(
                          key: _form,
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              if (message != null) ...[
                                _MessageBox(message: message),
                                SizedBox(height: spacing.s2),
                              ],
                              _labelled(
                                'Work email',
                                Semantics(
                                  label: 'Work email',
                                  child: TextFormField(
                                    key: const Key('email-field'),
                                    controller: _email,
                                    enabled: !_busy,
                                    keyboardType: TextInputType.emailAddress,
                                    autofillHints: const [AutofillHints.email],
                                    textInputAction: TextInputAction.next,
                                    decoration: _decoration(
                                      hint: 'you@company.com',
                                      icon: Icons.mail_outline,
                                    ),
                                    validator: (value) =>
                                        (value == null || value.trim().isEmpty)
                                        ? 'Enter your email.'
                                        : null,
                                  ),
                                ),
                              ),
                              SizedBox(height: spacing.s2),
                              _labelled(
                                'Password',
                                Semantics(
                                  label: 'Password',
                                  child: TextFormField(
                                    key: const Key('password-field'),
                                    controller: _password,
                                    enabled: !_busy,
                                    obscureText: !_showPassword,
                                    autofillHints: const [
                                      AutofillHints.password,
                                    ],
                                    textInputAction: TextInputAction.done,
                                    onFieldSubmitted: (_) => _submit(),
                                    decoration: _decoration(
                                      hint: 'Enter your password',
                                      icon: Icons.lock_outline,
                                      suffix: IconButton(
                                        tooltip: _showPassword
                                            ? 'Hide password'
                                            : 'Show password',
                                        icon: Icon(
                                          _showPassword
                                              ? Icons.visibility_off_outlined
                                              : Icons.visibility_outlined,
                                          color: _tokens.slate,
                                        ),
                                        onPressed: () => setState(
                                          () => _showPassword = !_showPassword,
                                        ),
                                      ),
                                    ),
                                    validator: (value) =>
                                        (value == null || value.isEmpty)
                                        ? 'Enter your password.'
                                        : null,
                                  ),
                                ),
                              ),
                              SizedBox(height: spacing.s3),
                              HardButton(
                                key: const Key('sign-in-button'),
                                label: _busy ? 'Signing in' : 'Sign in',
                                variant: HardButtonVariant.highlight,
                                trailingIcon: Icons.arrow_forward,
                                radius: _fieldRadius,
                                shadowOffset: _tokens.shadows.card,
                                onPressed: _busy ? null : _submit,
                              ),
                              SizedBox(height: spacing.s1),
                              const HardButton(
                                key: Key('biometric-button'),
                                label: 'Biometric passkey (coming soon)',
                                variant: HardButtonVariant.neutral,
                                leadingIcon: Icons.fingerprint,
                                radius: _fieldRadius,
                                onPressed: null,
                              ),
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
        ),
      ),
    );
  }
}

/// A tinted header that runs edge to edge under the status bar, with soft
/// rounded bottom corners and no outline: the Solvix mark and name, then the
/// greeting with a marker on "back".
class _Header extends StatelessWidget {
  const _Header();

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final top = MediaQuery.paddingOf(context).top;
    const corner = Radius.circular(_headerCorner);
    final greeting = Theme.of(context).textTheme.headlineMedium
        ?.copyWith(fontSize: 32, fontWeight: FontWeight.w900, height: 1.2);
    return DecoratedBox(
      key: const Key('sign-in-header'),
      decoration: ShapeDecoration(
        color: _tokens.butter,
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(bottom: corner),
        ),
      ),
      child: ClipRRect(
        borderRadius: const BorderRadius.vertical(bottom: corner),
        child: Stack(
          children: [
            const Positioned.fill(child: StageDots()),
            Padding(
              padding: EdgeInsets.fromLTRB(
                spacing.s3,
                top + spacing.s3,
                spacing.s3,
                spacing.s4,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      const SolvixMonogram(size: 48),
                      SizedBox(width: spacing.s1 + spacing.hairline),
                      Flexible(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            const Text(
                              'Solvix',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                fontWeight: FontWeight.w900,
                                fontSize: 22,
                              ),
                            ),
                            Text(
                              _tagline,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: _tokens.slate,
                                fontSize: 13,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  SizedBox(height: spacing.s4),
                  Text.rich(
                    TextSpan(
                      style: greeting,
                      children: [
                        const TextSpan(text: 'Welcome '),
                        TextSpan(
                          text: 'back',
                          style: TextStyle(backgroundColor: _tokens.yellow),
                        ),
                      ],
                    ),
                  ),
                  SizedBox(height: spacing.s1),
                  Text(
                    'Sign in to see your cash position.',
                    style: TextStyle(
                      color: _tokens.slate,
                      fontSize: 16,
                      height: 1.5,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _MessageBox extends StatelessWidget {
  const _MessageBox({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      liveRegion: true,
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: _tokens.pinkTint,
          borderRadius: BorderRadius.circular(_tokens.radiusCard),
          border: Border.all(color: _tokens.ink, width: _tokens.outline),
          boxShadow: _tokens.shadows.hard(_tokens.ink, _tokens.shadows.small),
        ),
        child: Padding(
          padding: EdgeInsets.all(
            _tokens.spacing.s1 + _tokens.spacing.hairline,
          ),
          child: Text(
            message,
            style: const TextStyle(
              fontWeight: FontWeight.w700,
              color: Color(0xFF881337),
            ),
          ),
        ),
      ),
    );
  }
}
