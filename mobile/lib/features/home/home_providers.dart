import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/home/home_models.dart';

const String _cashPositionDays = '90';

/// The cash position chart for one business. A failure is shown with a Retry
/// button, so the provider does not retry by itself.
final cashPositionProvider = FutureProvider.family<CashPosition, String>((
  ref,
  businessId,
) async {
  final json = await ref
      .watch(apiClientProvider)
      .getObject(
        '/businesses/$businessId/charts/cash-position',
        query: const <String, String>{'days': _cashPositionDays},
      );
  return CashPosition.fromJson(json);
}, retry: (retryCount, error) => null);

/// The alerts that are open or acknowledged for one business.
final alertsProvider = FutureProvider.family<List<AlertSummary>, String>((
  ref,
  businessId,
) async {
  final json = await ref
      .watch(apiClientProvider)
      .getObject('/businesses/$businessId/alerts');
  final alerts = json['alerts'];
  if (alerts is! List<Object?>) {
    throw const ApiException(
      status: 200,
      code: 'bad_response',
      message: 'The server sent an answer the app could not read.',
    );
  }
  return alerts
      .map((item) {
        if (item is! Map<String, Object?>) {
          throw const ApiException(
            status: 200,
            code: 'bad_response',
            message: 'The server sent an answer the app could not read.',
          );
        }
        return AlertSummary.fromJson(item);
      })
      .toList(growable: false);
}, retry: (retryCount, error) => null);

const String _flowPeriod = 'week';
const String _flowPeriods = '12';
const String _categoryDays = '30';
const String _categoryDirection = 'out';

/// Weekly cash flow for the last 12 weeks.
final cashFlowProvider = FutureProvider.family<CashFlow, String>((
  ref,
  businessId,
) async {
  final json = await ref
      .watch(apiClientProvider)
      .getObject(
        '/businesses/$businessId/charts/cash-flow',
        query: const <String, String>{
          'period': _flowPeriod,
          'periods': _flowPeriods,
        },
      );
  return CashFlow.fromJson(json);
}, retry: (retryCount, error) => null);

/// Where money went in the last 30 days.
final categoriesProvider = FutureProvider.family<Categories, String>((
  ref,
  businessId,
) async {
  final json = await ref
      .watch(apiClientProvider)
      .getObject(
        '/businesses/$businessId/charts/categories',
        query: const <String, String>{
          'days': _categoryDays,
          'direction': _categoryDirection,
        },
      );
  return Categories.fromJson(json);
}, retry: (retryCount, error) => null);
