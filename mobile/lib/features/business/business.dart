import 'package:solvix/core/api/api_client.dart';

/// A business the signed-in user can see, as the API sends it.
class Business {
  const Business({
    required this.id,
    required this.name,
    required this.currency,
    required this.operatingReserveKobo,
    required this.isDemo,
  });

  /// Reads one business object. `is_demo` is only sent by the demo route, so
  /// it defaults to false. Anything else that is missing or the wrong type is
  /// refused with a fixed message, never with the raw object.
  factory Business.fromJson(Json json) {
    final id = json['id'];
    final name = json['name'];
    final currency = json['currency'];
    final reserve = json['operating_reserve_kobo'];
    final demo = json['is_demo'];
    if (id is! String ||
        name is! String ||
        currency is! String ||
        reserve is! int ||
        (demo != null && demo is! bool)) {
      throw const ApiException(
        status: 200,
        code: 'bad_response',
        message: 'The server sent an answer the app could not read.',
      );
    }
    return Business(
      id: id,
      name: name,
      currency: currency,
      operatingReserveKobo: reserve,
      isDemo: demo == true,
    );
  }

  final String id;
  final String name;
  final String currency;
  final int operatingReserveKobo;
  final bool isDemo;
}
