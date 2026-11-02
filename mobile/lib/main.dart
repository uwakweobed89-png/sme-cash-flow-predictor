import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/app.dart';
import 'package:solvix/core/api/http_api_client.dart';
import 'package:solvix/core/config.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/auth/secure_session_storage.dart';
import 'package:solvix/features/auth/supabase_auth_repository.dart';
import 'package:solvix/features/intro/onboarding_store.dart';
import 'package:supabase_flutter/supabase_flutter.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final config = AppConfig.fromEnvironment();
  await Supabase.initialize(
    url: config.supabaseUrl,
    publishableKey: config.supabaseAnonKey,
    authOptions: FlutterAuthClientOptions(localStorage: SecureSessionStorage()),
  );
  final auth = SupabaseAuthRepository(Supabase.instance.client.auth);
  runApp(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(auth),
        onboardingStoreProvider.overrideWithValue(SecureOnboardingStore()),
        baseApiClientProvider.overrideWithValue(
          HttpApiClient(config: config, accessToken: auth.accessToken),
        ),
      ],
      child: const SolvixApp(),
    ),
  );
}
