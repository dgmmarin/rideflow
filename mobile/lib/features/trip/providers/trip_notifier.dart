import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:uuid/uuid.dart';
import '../../../core/api/trip_api.dart';
import '../domain/trip_state.dart';

class TripNotifier extends Notifier<TripBookingState> {
  static const _uuid = Uuid();

  @override
  TripBookingState build() => const Idle();

  Future<void> getQuote({
    required TripLocation pickup,
    required TripLocation dropoff,
    String productType = 'economy',
  }) async {
    state = const FetchingQuote();
    try {
      final quote = await ref.read(tripApiProvider).getQuote(
            pickup: pickup,
            dropoff: dropoff,
            productType: productType,
          );
      state = QuoteReady(quote: quote);
    } catch (e) {
      state = BookingError(message: e.toString());
    }
  }

  Future<void> bookTrip({
    required TripLocation pickup,
    required TripLocation dropoff,
  }) async {
    final current = state;
    if (current is! QuoteReady) return;

    state = CreatingTrip(quote: current.quote);
    try {
      final trip = await ref.read(tripApiProvider).createTrip(
            quoteId: current.quote.quoteId,
            pickup: pickup,
            dropoff: dropoff,
            idempotencyKey: _uuid.v4(),
          );
      state = TripActive(trip: trip);
    } catch (e) {
      state = BookingError(message: e.toString());
    }
  }

  Future<void> cancelActiveTrip() async {
    final current = state;
    if (current is! TripActive) return;
    try {
      final cancelled =
          await ref.read(tripApiProvider).cancelTrip(current.trip.id);
      state = TripCompleted(trip: cancelled);
    } catch (e) {
      state = BookingError(message: e.toString());
    }
  }

  Future<void> refreshTrip() async {
    final current = state;
    if (current is! TripActive) return;
    try {
      final updated =
          await ref.read(tripApiProvider).getTrip(current.trip.id);
      if (updated.status == 'COMPLETED') {
        state = TripCompleted(trip: updated);
      } else {
        state = TripActive(trip: updated);
      }
    } catch (_) {
      // Silent — background refresh; don't clobber UI state on transient errors.
    }
  }

  /// React to a trip SSE event by [type] (e.g. 'TripNoDrivers', 'TripCompleted',
  /// 'TripCancelled'). Only meaningful while a trip is in flight
  /// (TripActive/CreatingTrip); a no-op otherwise. Idempotent and null-safe.
  /// Uppercase state names ('NO_DRIVERS', …) are accepted defensively.
  void onStreamEvent(String type) {
    final current = state;
    final isActive = current is TripActive || current is CreatingTrip;
    if (!isActive) return;

    switch (type) {
      case 'TripNoDrivers':
      case 'NO_DRIVERS':
        state = const BookingError(message: 'No drivers available');
      case 'TripCompleted':
      case 'COMPLETED':
        if (current is TripActive) {
          state = TripCompleted(trip: current.trip);
        }
      case 'TripCancelled':
      case 'CANCELLED':
        state = const Idle();
    }
  }

  void reset() => state = const Idle();
}

final tripNotifierProvider =
    NotifierProvider<TripNotifier, TripBookingState>(() => TripNotifier());
