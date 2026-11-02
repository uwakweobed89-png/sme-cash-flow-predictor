import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/features/business/business.dart';

/// Reads and creates businesses through the API.
class BusinessRepository {
  const BusinessRepository(this._api);

  final ApiClient _api;

  /// `GET /businesses`: the businesses the user belongs to.
  Future<List<Business>> listBusinesses() async {
    final items = await _api.getList('/businesses');
    return items.map(Business.fromJson).toList(growable: false);
  }

  /// `POST /demo/business`: builds the user's demo business once, and returns
  /// it again on later calls (200 or 201). Errors such as the cap of 10
  /// businesses (422) and the rate limit (429) reach the caller unchanged.
  Future<Business> createDemoBusiness() async {
    final data = await _api.post('/demo/business');
    if (data is Map<String, Object?>) return Business.fromJson(data);
    throw const ApiException(
      status: 200,
      code: 'bad_response',
      message: 'The server sent an answer the app could not read.',
    );
  }
}
