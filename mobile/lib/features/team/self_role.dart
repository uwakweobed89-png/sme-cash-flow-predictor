import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/team/team_screen.dart';

/// The signed-in user's role in one business, read from the members route
/// (null when the user is not in the list). A failure is an error value, so
/// a page can leave the role out instead of guessing.
final selfRoleProvider = FutureProvider.family<TeamMember?, String>((
  ref,
  businessId,
) async {
  final selfId = ref.watch(authRepositoryProvider).currentUserId;
  final rows = await ref
      .watch(apiClientProvider)
      .getList('/businesses/$businessId/members');
  for (final row in rows) {
    final member = TeamMember.fromJson(row);
    if (member.userId == selfId) return member;
  }
  return null;
}, retry: (retryCount, error) => null);
