import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

const String _seenKey = 'solvix.onboarding.seen';

/// Remembers whether the onboarding slides have been shown on this device.
abstract interface class OnboardingStore {
  Future<bool> isSeen();

  Future<void> markSeen();
}

/// Overridden in main() and in tests.
final onboardingStoreProvider = Provider<OnboardingStore>(
  (ref) => throw UnimplementedError('onboardingStoreProvider not overridden'),
);

class SecureOnboardingStore implements OnboardingStore {
  SecureOnboardingStore({FlutterSecureStorage? storage})
    : _storage = storage ?? const FlutterSecureStorage();

  final FlutterSecureStorage _storage;

  /// A storage failure counts as "not seen", so the slides show again
  /// rather than the app failing to open.
  @override
  Future<bool> isSeen() async {
    try {
      return (await _storage.read(key: _seenKey)) == 'true';
    } on Exception {
      return false;
    }
  }

  @override
  Future<void> markSeen() async {
    try {
      await _storage.write(key: _seenKey, value: 'true');
    } on Exception {
      return;
    }
  }
}
