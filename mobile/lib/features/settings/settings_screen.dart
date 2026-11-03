import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/money.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/business/business_providers.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;
const String _amountHelp =
    'Enter an amount in naira, like 150000 or 150000.50.';
const String _viewerMessage = 'Only owners and admins can change the reserve.';
const Color _errorColor = Color(0xFF881337);

/// Switch business, set the operating reserve, and sign out.
class SettingsScreen extends ConsumerWidget {
  const SettingsScreen({required this.business, super.key});

  /// The business in use.
  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final businesses = ref.watch(businessesProvider).value ?? [business];
    return ListView(
      padding: EdgeInsets.all(spacing.s2),
      children: [
        Text(
          'Settings',
          style: Theme.of(context).textTheme.headlineSmall
              ?.copyWith(fontWeight: FontWeight.w900),
        ),
        SizedBox(height: spacing.s2),
        _SectionTitle('Business'),
        HardCard(
          padding: EdgeInsets.zero,
          child: Column(
            children: [
              for (final item in businesses)
                _BusinessTile(
                  key: Key('business-${item.id}'),
                  item: item,
                  selected: item.id == business.id,
                  onTap: () => ref
                      .read(selectedBusinessIdProvider.notifier)
                      .select(item.id),
                ),
            ],
          ),
        ),
        SizedBox(height: spacing.s3),
        _SectionTitle('Operating reserve'),
        _ReserveCard(key: ValueKey(business.id), business: business),
        SizedBox(height: spacing.s3),
        _SectionTitle('Account'),
        HardButton(
          label: 'Sign out',
          variant: HardButtonVariant.neutral,
          onPressed: () => ref.read(sessionProvider.notifier).signOut(),
        ),
      ],
    );
  }
}

class _SectionTitle extends StatelessWidget {
  const _SectionTitle(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: EdgeInsets.only(bottom: _tokens.spacing.s1),
      child: Text(
        text,
        style: Theme.of(context).textTheme.titleMedium
            ?.copyWith(fontWeight: FontWeight.w900),
      ),
    );
  }
}

class _BusinessTile extends StatelessWidget {
  const _BusinessTile({
    required this.item,
    required this.selected,
    required this.onTap,
    super.key,
  });

  final Business item;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return Semantics(
      button: true,
      selected: selected,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: EdgeInsets.all(spacing.s2),
          child: Row(
            children: [
              Expanded(
                child: Text(
                  item.isDemo ? '${item.name} (demo)' : item.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
              if (selected)
                Text(
                  'Selected',
                  style: TextStyle(
                    color: _tokens.emerald,
                    fontWeight: FontWeight.w800,
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ReserveCard extends ConsumerStatefulWidget {
  const _ReserveCard({required this.business, super.key});

  final Business business;

  @override
  ConsumerState<_ReserveCard> createState() => _ReserveCardState();
}

class _ReserveCardState extends ConsumerState<_ReserveCard> {
  late final TextEditingController _controller = TextEditingController(
    text: formatNairaPlain(widget.business.operatingReserveKobo),
  );
  bool _busy = false;
  bool _forbidden = false;
  String? _error;
  bool _saved = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    if (_busy) return;
    final kobo = parseNairaToKobo(_controller.text);
    if (kobo == null) {
      setState(() {
        _saved = false;
        _error = _amountHelp;
      });
      return;
    }
    setState(() {
      _busy = true;
      _saved = false;
      _error = null;
    });
    // The container outlives this widget, so the answer can still be applied
    // after the user has left the screen.
    final container = ProviderScope.containerOf(context);
    try {
      await container
          .read(apiClientProvider)
          .patch(
            '/businesses/${widget.business.id}',
            body: <String, Object?>{'operating_reserve_kobo': kobo},
          );
      container.invalidate(businessesProvider);
      if (mounted) {
        setState(() {
          _controller.text = formatNairaPlain(kobo);
          _saved = true;
        });
      }
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _forbidden = error.isForbidden;
        _error = _messageFor(error);
      });
    } on NetworkException {
      if (mounted) setState(() => _error = NetworkException.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _messageFor(ApiException error) {
    if (error.isForbidden) return _viewerMessage;
    if (error.status == 422) return 'That amount is not allowed.';
    if (error.isRateLimited) {
      final wait = error.retryAfter;
      if (wait == null) return 'Try again in a moment.';
      final seconds = (wait.inMilliseconds / 1000).ceil().clamp(1, 3600);
      return seconds == 1
          ? 'Try again in 1 second.'
          : 'Try again in $seconds seconds.';
    }
    return 'Could not save the reserve. Try again.';
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return HardCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            'Solvix flags a possible dip when your balance could fall below '
            'this amount.',
            style: TextStyle(color: _tokens.slate, fontSize: 14, height: 1.5),
          ),
          SizedBox(height: spacing.s2),
          Semantics(
            label: 'Operating reserve in naira',
            child: TextFormField(
              key: const Key('reserve-field'),
              controller: _controller,
              enabled: !_busy,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: const InputDecoration(
                prefixText: '₦ ',
                border: OutlineInputBorder(),
              ),
            ),
          ),
          if (_error != null) ...[
            SizedBox(height: spacing.s1),
            Semantics(
              liveRegion: true,
              child: Text(
                _error!,
                style: const TextStyle(
                  fontWeight: FontWeight.w700,
                  color: _errorColor,
                ),
              ),
            ),
          ],
          if (_saved) ...[
            SizedBox(height: spacing.s1),
            Semantics(
              liveRegion: true,
              child: Text(
                'Reserve saved.',
                style: TextStyle(
                  fontWeight: FontWeight.w700,
                  color: _tokens.emerald,
                ),
              ),
            ),
          ],
          SizedBox(height: spacing.s2),
          HardButton(
            label: _busy ? 'Saving' : 'Save reserve',
            variant: HardButtonVariant.highlight,
            onPressed: (_busy || _forbidden) ? null : _save,
          ),
        ],
      ),
    );
  }
}
