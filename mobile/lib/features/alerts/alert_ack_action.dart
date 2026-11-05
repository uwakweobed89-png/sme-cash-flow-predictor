import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/home_models.dart';
import 'package:solvix/features/home/home_providers.dart';
import 'package:solvix/shared/hard_widgets.dart';

const String _viewerMessage =
    'Your role can view alerts but not acknowledge them.';
const Color _errorColor = Color(0xFF881337);

/// The Acknowledge button for an open alert, with its message line. It sends
/// the severity the user was looking at, so a change in the meantime is
/// refused (409) and shown again instead of being acknowledged blind.
/// Wording is fixed; server text is never shown.
class AlertAckAction extends ConsumerStatefulWidget {
  const AlertAckAction({
    required this.business,
    required this.alert,
    this.onAcknowledged,
    super.key,
  });

  final Business business;
  final AlertSummary alert;

  /// Called after a successful acknowledgement (the sheet closes itself).
  final VoidCallback? onAcknowledged;

  @override
  ConsumerState<AlertAckAction> createState() => _AlertAckActionState();
}

class _AlertAckActionState extends ConsumerState<AlertAckAction> {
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
    final onAcknowledged = widget.onAcknowledged;
    try {
      await container
          .read(apiClientProvider)
          .post(
            '/businesses/${business.id}/alerts/${alert.id}/ack',
            body: <String, Object?>{'expected_severity': alert.severity},
          );
      container.invalidate(alertsProvider(business.id));
      if (mounted) onAcknowledged?.call();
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
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        if (_error != null) ...[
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
          const SizedBox(height: 8),
        ],
        HardButton(
          label: _busy ? 'Acknowledging' : 'Acknowledge',
          variant: HardButtonVariant.highlight,
          onPressed: (_busy || _forbidden) ? null : _acknowledge,
        ),
      ],
    );
  }
}
