import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'client.dart';

class TripLocation {
  const TripLocation({
    required this.lat,
    required this.lng,
    this.address,
  });

  final double lat;
  final double lng;
  final String? address;

  Map<String, dynamic> toJson() => {
        'lat': lat,
        'lng': lng,
        if (address != null) 'address': address,
      };
}

class Quote {
  const Quote({
    required this.quoteId,
    required this.estimatedFare,
    required this.currency,
    required this.productType,
    required this.expiresAt,
  });

  final String quoteId;
  final int estimatedFare;
  final String currency;
  final String productType;
  final DateTime expiresAt;

  factory Quote.fromJson(Map<String, dynamic> json) {
    final fare = json['fare'] as Map<String, dynamic>;
    return Quote(
      quoteId: json['id'] as String,
      estimatedFare: (fare['amount_minor'] as num).toInt(),
      currency: fare['currency'] as String,
      productType: json['product_type'] as String,
      expiresAt: DateTime.parse(json['expires_at'] as String),
    );
  }
}

class Trip {
  const Trip({
    required this.id,
    required this.status,
    required this.pickup,
    required this.dropoff,
  });

  final String id;
  final String status;
  final TripLocation pickup;
  final TripLocation dropoff;

  factory Trip.fromJson(Map<String, dynamic> json) {
    TripLocation loc(Map<String, dynamic> m) => TripLocation(
          lat: (m['lat'] as num).toDouble(),
          lng: (m['lng'] as num).toDouble(),
          address: m['address'] as String?,
        );
    return Trip(
      id: json['id'] as String,
      status: json['state'] as String,
      pickup: loc(json['pickup'] as Map<String, dynamic>),
      dropoff: loc(json['dropoff'] as Map<String, dynamic>),
    );
  }
}

class TripApi {
  TripApi(this._dio);

  final Dio _dio;

  Future<Quote> getQuote({
    required TripLocation pickup,
    required TripLocation dropoff,
    String productType = 'economy',
  }) async {
    final resp = await _dio.post('/v1/quotes', data: {
      'pickup': pickup.toJson(),
      'dropoff': dropoff.toJson(),
      'product_type': productType,
    });
    return Quote.fromJson(resp.data as Map<String, dynamic>);
  }

  Future<Trip> createTrip({
    required String quoteId,
    required TripLocation pickup,
    required TripLocation dropoff,
    String? idempotencyKey,
  }) async {
    final resp = await _dio.post(
      '/v1/trips',
      data: {
        'quote_id': quoteId,
        'pickup': pickup.toJson(),
        'dropoff': dropoff.toJson(),
      },
      options: Options(headers: {
        if (idempotencyKey != null) 'Idempotency-Key': idempotencyKey,
      }),
    );
    return Trip.fromJson(resp.data as Map<String, dynamic>);
  }

  Future<Trip> getTrip(String tripId) async {
    final resp = await _dio.get('/v1/trips/$tripId');
    return Trip.fromJson(resp.data as Map<String, dynamic>);
  }

  Future<void> acceptTrip(String tripId) async {
    await _dio.post('/v1/trips/$tripId/accept');
  }

  Future<void> declineTrip(String tripId) async {
    await _dio.post('/v1/trips/$tripId/decline');
  }

  Future<Trip> cancelTrip(String tripId) async {
    final resp = await _dio.post('/v1/trips/$tripId/cancel');
    return Trip.fromJson(resp.data as Map<String, dynamic>);
  }

  Future<void> rateTrip(String tripId, int score, {String? comment}) async {
    await _dio.post('/v1/trips/$tripId/ratings', data: {
      'score': score,
      if (comment != null) 'comment': comment,
    });
  }
}

final tripApiProvider = Provider<TripApi>((ref) {
  return TripApi(ref.read(dioProvider));
});
