import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/forecast/forecast_models.dart';

/// The horizons the server accepts, in days.
const List<int> forecastHorizons = <int>[7, 14, 30, 90];
const int defaultForecastHorizon = 30;

/// The horizon the user picked. Held in memory only.
class ForecastHorizon extends Notifier<int> {
  @override
  int build() => defaultForecastHorizon;

  void select(int days) {
    if (forecastHorizons.contains(days)) state = days;
  }
}

final forecastHorizonProvider = NotifierProvider<ForecastHorizon, int>(
  ForecastHorizon.new,
);

/// The stored forecast for a business and horizon (the server does not
/// compute one on this read).
final forecastChartProvider =
    FutureProvider.family<ForecastChart, ({String businessId, int horizon})>((
      ref,
      key,
    ) async {
      final json = await ref
          .watch(apiClientProvider)
          .getObject(
            '/businesses/${key.businessId}/charts/forecast',
            query: <String, String>{'horizon_days': '${key.horizon}'},
          );
      return ForecastChart.fromJson(json);
    }, retry: (retryCount, error) => null);

/// Which view of the forecast is open.
enum ForecastView { trajectory, calendar }

/// The open view. Held in memory only.
class ForecastViewChoice extends Notifier<ForecastView> {
  @override
  ForecastView build() => ForecastView.trajectory;

  void select(ForecastView view) => state = view;
}

final forecastViewProvider = NotifierProvider<ForecastViewChoice, ForecastView>(
  ForecastViewChoice.new,
);
