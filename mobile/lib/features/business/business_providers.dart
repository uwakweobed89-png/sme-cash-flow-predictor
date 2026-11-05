import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/business/business_repository.dart';

final businessRepositoryProvider = Provider<BusinessRepository>(
  (ref) => BusinessRepository(ref.watch(apiClientProvider)),
);

/// The user's businesses. A failure is shown with a Retry button, so the
/// provider does not retry by itself.
final businessesProvider = FutureProvider<List<Business>>(
  (ref) => ref.watch(businessRepositoryProvider).listBusinesses(),
  retry: (retryCount, error) => null,
);

/// The id of the business the user picked. Held in memory only: it is not
/// saved, so every launch starts on the first business.
class SelectedBusinessId extends Notifier<String?> {
  @override
  String? build() => null;

  void select(String id) => state = id;
}

final selectedBusinessIdProvider =
    NotifierProvider<SelectedBusinessId, String?>(SelectedBusinessId.new);

/// The business in use: the picked one, or the first if nothing is picked or
/// the pick is no longer in the list. Null when there are no businesses.
final selectedBusinessProvider = Provider<Business?>((ref) {
  final list = ref.watch(businessesProvider).value;
  if (list == null || list.isEmpty) return null;
  final pickedId = ref.watch(selectedBusinessIdProvider);
  return list.firstWhere(
    (business) => business.id == pickedId,
    orElse: () => list.first,
  );
});
