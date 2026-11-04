import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/features/home/home_providers.dart';

const int tabHome = 0;
const int tabForecast = 1;
const int tabSimulate = 2;
const int tabAlerts = 3;
const int tabMore = 4;

/// The tab on screen. Pages and the header switch tabs through this.
class ShellTab extends Notifier<int> {
  @override
  int build() => tabHome;

  void select(int index) => state = index;
}

final shellTabProvider = NotifierProvider<ShellTab, int>(ShellTab.new);

/// True when the alerts list could not be loaded, so the shell cannot say
/// whether anything is open.
final alertsCheckFailedProvider = Provider.family<bool, String>(
  (ref, businessId) => ref.watch(alertsProvider(businessId)).hasError,
);

/// How many alerts are open for a business. Zero while the list loads or if
/// it fails, so a badge never shows a guess.
final openAlertCountProvider = Provider.family<int, String>((ref, businessId) {
  final alerts = ref.watch(alertsProvider(businessId)).value;
  if (alerts == null) return 0;
  return alerts.where((alert) => alert.isOpen).length;
});
