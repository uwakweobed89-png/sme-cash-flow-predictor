import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/hard_widgets.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const int _visibleReferenceDigits = 4;
const String _startedMessage = 'Sync started. New transactions appear shortly.';
const String _forbiddenMessage = 'You do not have permission to start a sync.';
const String _busyMessage = 'Too many requests. Wait a moment and try again.';
const String _failedMessage = 'Could not start the sync. Try again.';

/// One provider link as the API returns it. The reference is masked before
/// it is shown.
class ProviderConnection {
  const ProviderConnection({
    required this.id,
    required this.provider,
    required this.externalRef,
    required this.status,
  });

  factory ProviderConnection.fromJson(Json json) {
    final id = json['id'];
    final provider = json['provider'];
    final reference = json['external_ref'];
    final status = json['status'];
    if (id is! String ||
        provider is! String ||
        reference is! String ||
        status is! String) {
      throw const ApiException(
        status: 200,
        code: 'bad_response',
        message: 'The server sent an answer the app could not read.',
      );
    }
    return ProviderConnection(
      id: id,
      provider: provider,
      externalRef: reference,
      status: status,
    );
  }

  final String id;
  final String provider;
  final String externalRef;
  final String status;

  String get providerLabel => switch (provider) {
    'mono' => 'Mono',
    'fake' => 'Test provider (mock)',
    _ => provider,
  };

  String get maskedReference {
    final length = externalRef.length;
    final shown = length <= _visibleReferenceDigits
        ? externalRef
        : externalRef.substring(length - _visibleReferenceDigits);
    return 'Reference ending $shown';
  }

  bool get isActive => status == 'active';
}

/// The providers linked to this business, each with a Sync now button.
class ConnectionsScreen extends ConsumerStatefulWidget {
  const ConnectionsScreen({required this.business, super.key});

  final Business business;

  @override
  ConsumerState<ConnectionsScreen> createState() => _ConnectionsScreenState();
}

class _ConnectionsScreenState extends ConsumerState<ConnectionsScreen> {
  AsyncValue<List<ProviderConnection>> _connections =
      const AsyncValue.loading();
  final Set<String> _syncing = <String>{};
  final Map<String, String> _messages = <String, String>{};
  bool _forbidden = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final api = ref.read(apiClientProvider);
    setState(() => _connections = const AsyncValue.loading());
    try {
      final rows = await api.getList(
        '/businesses/${widget.business.id}/connections',
      );
      if (!mounted) return;
      setState(
        () => _connections = AsyncValue.data(
          rows.map(ProviderConnection.fromJson).toList(),
        ),
      );
    } on Object catch (error, stack) {
      if (!mounted) return;
      setState(() => _connections = AsyncValue.error(error, stack));
    }
  }

  Future<void> _sync(ProviderConnection connection) async {
    final api = ref.read(apiClientProvider);
    setState(() {
      _syncing.add(connection.id);
      _messages.remove(connection.id);
    });
    String message;
    try {
      await api.post(
        '/businesses/${widget.business.id}/connections/${connection.id}/sync',
      );
      message = _startedMessage;
    } on ApiException catch (error) {
      if (error.isForbidden) _forbidden = true;
      message = error.isForbidden
          ? _forbiddenMessage
          : error.isRateLimited
          ? _busyMessage
          : _failedMessage;
    } on Object {
      message = _failedMessage;
    }
    if (!mounted) return;
    setState(() {
      _syncing.remove(connection.id);
      _messages[connection.id] = message;
    });
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: EdgeInsets.all(spacing.s2),
        children: [
          Text(
            'Provider connections',
            style: Theme.of(context).textTheme.headlineSmall
                ?.copyWith(fontWeight: FontWeight.w900),
          ),
          SizedBox(height: spacing.hairline),
          Text(
            'Bank and accounting feeds linked to this business',
            style: TextStyle(color: _tokens.slate),
          ),
          SizedBox(height: spacing.s2),
          AsyncView<List<ProviderConnection>>(
            value: _connections,
            onRetry: _load,
            isEmpty: (rows) => rows.isEmpty,
            empty: const _NoConnections(),
            ready: (rows) => Column(
              children: [
                for (final row in rows) ...[
                  _ConnectionCard(
                    connection: row,
                    syncing: _syncing.contains(row.id),
                    disabled: _forbidden,
                    message: _messages[row.id],
                    onSync: () => _sync(row),
                  ),
                  SizedBox(height: spacing.s1),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _NoConnections extends StatelessWidget {
  const _NoConnections();

  @override
  Widget build(BuildContext context) {
    return SoftCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'No connections yet',
            style: Theme.of(context).textTheme.titleLarge
                ?.copyWith(fontWeight: FontWeight.w900),
          ),
          SizedBox(height: _tokens.spacing.hairline),
          Text(
            'Linked providers appear here. Linking is not in the app yet.',
            style: TextStyle(color: _tokens.slate, fontSize: 16),
          ),
        ],
      ),
    );
  }
}

class _ConnectionCard extends StatelessWidget {
  const _ConnectionCard({
    required this.connection,
    required this.syncing,
    required this.disabled,
    required this.message,
    required this.onSync,
  });

  final ProviderConnection connection;
  final bool syncing;
  final bool disabled;
  final String? message;
  final VoidCallback onSync;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final note = message;
    return SoftCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              ExcludeSemantics(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: _tokens.sapphire,
                    borderRadius: BorderRadius.circular(spacing.s1),
                  ),
                  child: SizedBox(
                    width: 40,
                    height: 40,
                    child: Center(
                      child: Text(
                        connection.providerLabel.substring(0, 1).toUpperCase(),
                        style: TextStyle(
                          color: _tokens.card,
                          fontWeight: FontWeight.w900,
                        ),
                      ),
                    ),
                  ),
                ),
              ),
              SizedBox(width: spacing.s1),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      connection.providerLabel,
                      style: const TextStyle(fontWeight: FontWeight.w800),
                    ),
                    Text(
                      connection.maskedReference,
                      style: TextStyle(color: _tokens.slate, fontSize: 14),
                    ),
                  ],
                ),
              ),
              ToneChip(
                label: connection.isActive ? 'Connected' : connection.status,
                tone: connection.isActive ? ChipTone.green : ChipTone.grey,
                icon: connection.isActive ? Icons.check_circle_outline : null,
              ),
            ],
          ),
          SizedBox(height: spacing.s1),
          Align(
            alignment: Alignment.centerRight,
            child: HardButton(
              label: 'Sync now',
              variant: HardButtonVariant.neutral,
              leadingIcon: Icons.sync,
              onPressed: (syncing || disabled) ? null : onSync,
            ),
          ),
          if (note != null) ...[
            SizedBox(height: spacing.hairline),
            Semantics(
              liveRegion: true,
              child: Text(
                note,
                style: TextStyle(
                  color: note == _startedMessage
                      ? _tokens.emerald
                      : _tokens.alertText,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}
