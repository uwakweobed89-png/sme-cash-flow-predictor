import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/shared/async_view.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens _tokens = AppTokens.light;
const int _visibleIdDigits = 4;

/// One member as the API returns it. The API gives an id and a role only: no
/// name or email.
class TeamMember {
  const TeamMember({required this.userId, required this.role});

  factory TeamMember.fromJson(Json json) {
    final userId = json['user_id'];
    final role = json['role'];
    if (userId is! String || role is! String) {
      throw const ApiException(
        status: 200,
        code: 'bad_response',
        message: 'The server sent an answer the app could not read.',
      );
    }
    return TeamMember(userId: userId, role: role);
  }

  final String userId;
  final String role;

  String get maskedId {
    final length = userId.length;
    final shown = length <= _visibleIdDigits
        ? userId
        : userId.substring(length - _visibleIdDigits);
    return 'Member ending $shown';
  }

  String get roleLabel => switch (role) {
    'owner' => 'Owner',
    'admin' => 'Admin',
    'accountant' => 'Accountant',
    'viewer' => 'Viewer',
    _ => role,
  };

  ChipTone get roleTone => switch (role) {
    'owner' => ChipTone.purple,
    'admin' => ChipTone.blue,
    'accountant' => ChipTone.green,
    _ => ChipTone.grey,
  };
}

/// Who can see this business and in which role. Read only.
class TeamScreen extends ConsumerStatefulWidget {
  const TeamScreen({required this.business, super.key});

  final Business business;

  @override
  ConsumerState<TeamScreen> createState() => _TeamScreenState();
}

class _TeamScreenState extends ConsumerState<TeamScreen> {
  AsyncValue<List<TeamMember>> _members = const AsyncValue.loading();

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final api = ref.read(apiClientProvider);
    setState(() => _members = const AsyncValue.loading());
    try {
      final rows = await api.getList(
        '/businesses/${widget.business.id}/members',
      );
      if (!mounted) return;
      setState(
        () =>
            _members = AsyncValue.data(rows.map(TeamMember.fromJson).toList()),
      );
    } on Object catch (error, stack) {
      if (!mounted) return;
      setState(() => _members = AsyncValue.error(error, stack));
    }
  }

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    final selfId = ref.read(authRepositoryProvider).currentUserId;
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: EdgeInsets.all(spacing.s2),
        children: [
          SoftCard(
            padding: EdgeInsets.all(spacing.s2),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'Members & Roles',
                  style: TextStyle(
                    fontWeight: FontWeight.w900,
                    fontSize: _tokens.type.title,
                  ),
                ),
                SizedBox(height: spacing.hairline),
                Text(
                  'Role-based authorization enforced by API matrix (Owner, '
                  'Admin, Accountant, Viewer)',
                  style: TextStyle(
                    color: _tokens.slate,
                    fontSize: _tokens.type.bodySmall,
                  ),
                ),
                SizedBox(height: spacing.s2),
                AsyncView<List<TeamMember>>(
                  value: _members,
                  onRetry: _load,
                  ready: (rows) => Column(
                    children: [
                      for (final row in rows) ...[
                        _MemberRow(member: row, isSelf: row.userId == selfId),
                        SizedBox(height: spacing.s1),
                      ],
                    ],
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// The blue Invite Member button next to the Back pill. Inviting people is
/// not in the app yet, so it opens a short sheet that says so.
class InviteMemberButton extends StatelessWidget {
  const InviteMemberButton({super.key});

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return FilledButton.icon(
      key: const Key('invite-member'),
      onPressed: () => showModalBottomSheet<void>(
        context: context,
        useSafeArea: true,
        backgroundColor: _tokens.paper,
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(28)),
        ),
        builder: (sheetContext) => Padding(
          padding: EdgeInsets.all(spacing.s3),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Invite Member',
                style: TextStyle(
                  fontWeight: FontWeight.w900,
                  fontSize: _tokens.type.title,
                ),
              ),
              SizedBox(height: spacing.s1),
              Text(
                'Inviting people and changing roles is not in the app yet.',
                style: TextStyle(
                  color: _tokens.slate,
                  fontSize: _tokens.type.body,
                ),
              ),
              SizedBox(height: spacing.s2),
              Align(
                alignment: Alignment.centerRight,
                child: TextButton(
                  onPressed: () => Navigator.of(sheetContext).pop(),
                  child: const Text('Close'),
                ),
              ),
            ],
          ),
        ),
      ),
      style: FilledButton.styleFrom(
        minimumSize: const Size(0, 48),
        backgroundColor: _tokens.sapphire,
        foregroundColor: _tokens.card,
      ),
      icon: const Icon(Icons.add, size: 18),
      label: const Text('Invite Member'),
    );
  }
}

class _MemberRow extends StatelessWidget {
  const _MemberRow({required this.member, required this.isSelf});

  final TeamMember member;
  final bool isSelf;

  @override
  Widget build(BuildContext context) {
    final spacing = _tokens.spacing;
    return SoftCard(
      child: Row(
        children: [
          ExcludeSemantics(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: _tokens.ink,
                borderRadius: BorderRadius.circular(spacing.s1),
              ),
              child: SizedBox(
                width: 40,
                height: 40,
                child: Center(
                  child: Text(
                    member.roleLabel.substring(0, 1).toUpperCase(),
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
                  member.maskedId,
                  style: const TextStyle(fontWeight: FontWeight.w800),
                ),
                if (isSelf)
                  const Padding(
                    padding: EdgeInsets.only(top: 2),
                    child: ToneChip(label: 'You', tone: ChipTone.yellow),
                  ),
              ],
            ),
          ),
          ToneChip(label: member.roleLabel, tone: member.roleTone),
        ],
      ),
    );
  }
}
