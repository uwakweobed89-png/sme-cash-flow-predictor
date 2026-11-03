import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/features/shell/shell_header.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/hard_widgets.dart';

const AppTokens _tokens = AppTokens.light;
const String _viewerMessage =
    'Your role can view alerts but not acknowledge them.';

/// Open and acknowledged alerts for the selected business, open first.
class AlertsScreen extends ConsumerWidget {
  const AlertsScreen({required this.business, super.key});

  final Business business;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final spacing = _tokens.spacing;
    final alerts = ref.watch(alertsProvider(business.id));
    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(alertsProvider(business.id));
        await ref
            .read(alertsProvider(business.id).future)
            .catchError((Object _) => const <AlertSummary>[]);
      },
      child: ListView(
        padding: EdgeInsets.all(spacing.s2),
        children: [
          ShellHeader(business: business),
          Text(
            'Alerts',
            style: Theme.of(context).textTheme.headlineSmall
                ?.copyWith(fontWeight: FontWeight.w900),
          ),
          SizedBox(height: spacing.s2),
          AsyncView<List<AlertSummary>>(
            value: alerts,
            onRetry: () => ref.invalidate(alertsProvider(business.id)),
            isEmpty: (list) => list.isEmpty,
            empty: const _NoAlerts(),
            ready: (list) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                for (final alert in _openFirst(list)) ...[
                  _AlertCard(
                    key: ValueKey(alert.id),
                    business: business,
                    alert: alert,
                  ),
                  SizedBox(height: spacing.s2),
                ],
                Text(
                  'An alert is a prompt to look at the numbers, not a '
                  'promise about what will happen.',
                  style: TextStyle(color: _tokens.slate, fontSize: 14),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  List<AlertSummary> _openFirst(List<AlertSummary> list) => [
    ...list.where((alert) => alert.isOpen),
    ...list.where((alert) => !alert.isOpen),
  ];
}

class _NoAlerts extends StatelessWidget {
  const _NoAlerts();

  @override
  Widget build(BuildContext context) {
    return HardCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            'No alerts',
            style: Theme.of(context).textTheme.titleLarge
                ?.copyWith(fontWeight: FontWeight.w900),
          ),
          SizedBox(height: _tokens.spacing.hairline),
          Text(
            'Nothing needs your attention right now.',
            style: TextStyle(color: _tokens.slate, fontSize: 16),
          ),
        ],
      ),
    );
  }
}

class _AlertCard extends ConsumerStatefulWidget {
  const _AlertCard({required this.business, required this.alert, super.key});

  final Business business;
  final AlertSummary alert;

  @override
  ConsumerState<_AlertCard> createState() => _AlertCardState();
}

class _AlertCardState extends ConsumerState<_AlertCard> {
  bool _busy = false;
  bool _forbidden = false;
  String? _error;

  Future<void> _acknowledge() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    // The container outlives this widget, so the answer can still be applied
    // after the user has left the screen.
    final container = ProviderScope.containerOf(context);
    final business = widget.business;
    final alert = widget.alert;
    try {
      await container
          .read(apiClientProvider)
          .post(
            '/businesses/${business.id}/alerts/${alert.id}/ack',
            body: <String, Object?>{'expected_severity': alert.severity},
          );
      container.invalidate(alertsProvider(business.id));
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _forbidden = error.isForbidden;
        _error = _messageFor(error);
      });
      // The list may be out of date after these answers; load it again.
      if (error.status == 409 || error.isNotFound) {
        container.invalidate(alertsProvider(business.id));
      }
    } on NetworkException {
      if (mounted) setState(() => _error = NetworkException.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _messageFor(ApiException error) {
    if (error.isForbidden) return _viewerMessage;
    if (error.status == 409) {
      return error.code == 'severity_changed'
          ? 'This alert changed. Review it and acknowledge again.'
          : 'This alert has already resolved.';
    }
    if (error.isNotFound) return 'This alert is no longer available.';
    if (error.isRateLimited) {
      final wait = error.retryAfter;
      if (wait == null) return 'Try again in a moment.';
      final seconds = (wait.inMilliseconds / 1000).ceil().clamp(1, 3600);
      return seconds == 1
          ? 'Try again in 1 second.'
          : 'Try again in $seconds seconds.';
    }
    return 'Could not acknowledge the alert. Try again.';
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final alert = widget.alert;
    final critical = alert.severity == 'critical';
    return HardCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            children: [
              Icon(
                critical ? Icons.error_outline : Icons.warning_amber_rounded,
                color: critical ? _tokens.alertText : _tokens.ink,
              ),
              SizedBox(width: spacing.s1),
              Text(
                critical ? 'Critical' : 'Warning',
                style: TextStyle(
                  fontWeight: FontWeight.w900,
                  color: critical ? _tokens.alertText : _tokens.ink,
                ),
              ),
              const Spacer(),
              if (alert.isAcknowledged)
                Text(
                  'Acknowledged',
                  style: TextStyle(
                    color: _tokens.slate,
                    fontWeight: FontWeight.w700,
                  ),
                ),
            ],
          ),
          SizedBox(height: spacing.s1),
          Text(alert.text, style: const TextStyle(fontSize: 16, height: 1.5)),
          if (_error != null) ...[
            SizedBox(height: spacing.s1),
            Semantics(
              liveRegion: true,
              child: Text(
                _error!,
                style: const TextStyle(
                  fontWeight: FontWeight.w700,
                  color: Color(0xFF881337),
                ),
              ),
            ),
          ],
          if (alert.isOpen) ...[
            SizedBox(height: spacing.s2),
            HardButton(
              label: _busy ? 'Acknowledging' : 'Acknowledge',
              variant: HardButtonVariant.highlight,
              onPressed: (_busy || _forbidden) ? null : _acknowledge,
            ),
          ],
        ],
      ),
    );
  }
}
