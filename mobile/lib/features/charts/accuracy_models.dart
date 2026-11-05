import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/auth/auth_providers.dart';

ApiException _badResponse() => const ApiException(
  status: 200,
  code: 'bad_response',
  message: 'The server sent an answer the app could not read.',
);

/// One model's error at one horizon.
class HorizonScore {
  const HorizonScore({
    required this.horizon,
    required this.errorKobo,
    required this.coverageBps,
  });

  final int horizon;
  final int errorKobo;
  final int coverageBps;
}

/// One model's backtest on the business's own history.
class ModelScore {
  const ModelScore({
    required this.model,
    required this.hasBand,
    required this.overallErrorKobo,
    required this.horizons,
  });

  final String model;
  final bool hasBand;
  final int overallErrorKobo;
  final List<HorizonScore> horizons;
}

/// `GET /charts/forecast-accuracy`. [state] is `ok`, `empty` or
/// `insufficient_history`.
class AccuracyReport {
  const AccuracyReport({
    required this.state,
    required this.origins,
    required this.models,
    required this.baselineBeatsZero,
    required this.note,
  });

  factory AccuracyReport.fromJson(Json json) {
    final state = json['state'];
    final origins = json['origins'];
    final models = json['models'];
    final beats = json['baseline_beats_zero'];
    final note = json['note'];
    if ((state != 'ok' && state != 'empty' && state != 'insufficient_history') ||
        origins is! int ||
        models is! List<Object?> ||
        beats is! bool ||
        note is! String) {
      throw _badResponse();
    }
    return AccuracyReport(
      state: state as String,
      origins: origins,
      models: models.map(_model).toList(growable: false),
      baselineBeatsZero: beats,
      note: note,
    );
  }

  static ModelScore _model(Object? item) {
    if (item is! Map<String, Object?>) throw _badResponse();
    final name = item['model'];
    final band = item['has_band'];
    final overall = item['overall_cum_mae_kobo'];
    final horizons = item['horizons'];
    if (name is! String ||
        band is! bool ||
        overall is! int ||
        horizons is! List<Object?>) {
      throw _badResponse();
    }
    return ModelScore(
      model: name,
      hasBand: band,
      overallErrorKobo: overall,
      horizons: horizons
          .map((entry) {
            if (entry is! Map<String, Object?>) throw _badResponse();
            final horizon = entry['horizon'];
            final error = entry['cum_mae_kobo'];
            final coverage = entry['coverage_bps'];
            if (horizon is! int || error is! int || coverage is! int) {
              throw _badResponse();
            }
            return HorizonScore(
              horizon: horizon,
              errorKobo: error,
              coverageBps: coverage,
            );
          })
          .toList(growable: false),
    );
  }

  final String state;
  final int origins;
  final List<ModelScore> models;
  final bool baselineBeatsZero;
  final String note;
}

/// The accuracy scores for one business. A failure is shown with a Retry
/// button, so the provider does not retry by itself.
final accuracyProvider = FutureProvider.family<AccuracyReport, String>((
  ref,
  businessId,
) async {
  final json = await ref
      .watch(apiClientProvider)
      .getObject('/businesses/$businessId/charts/forecast-accuracy');
  return AccuracyReport.fromJson(json);
}, retry: (retryCount, error) => null);
