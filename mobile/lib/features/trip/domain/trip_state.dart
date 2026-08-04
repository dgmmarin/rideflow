import '../../../core/api/trip_api.dart';

/// Trip booking state from the rider's perspective.
sealed class TripBookingState {
  const TripBookingState();
}

final class Idle extends TripBookingState {
  const Idle();
}

final class FetchingQuote extends TripBookingState {
  const FetchingQuote();
}

final class QuoteReady extends TripBookingState {
  const QuoteReady({required this.quote});
  final Quote quote;
}

final class CreatingTrip extends TripBookingState {
  const CreatingTrip({required this.quote});
  final Quote quote;
}

final class TripActive extends TripBookingState {
  const TripActive({required this.trip});
  final Trip trip;
}

final class TripCompleted extends TripBookingState {
  const TripCompleted({required this.trip});
  final Trip trip;
}

final class BookingError extends TripBookingState {
  const BookingError({required this.message});
  final String message;
}
