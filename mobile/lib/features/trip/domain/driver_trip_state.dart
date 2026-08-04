import '../../../core/api/trip_api.dart';

/// State machine for the driver's active trip from the driver's perspective.
sealed class DriverTripState {
  const DriverTripState();
}

final class DriverIdle extends DriverTripState {
  const DriverIdle();
}

final class DriverOffered extends DriverTripState {
  const DriverOffered({required this.trip, required this.expiresAt});
  final Trip trip;
  final DateTime expiresAt;
}

final class DriverEnRoute extends DriverTripState {
  const DriverEnRoute({required this.trip});
  final Trip trip;
}

final class DriverArrived extends DriverTripState {
  const DriverArrived({required this.trip});
  final Trip trip;
}

final class DriverInTrip extends DriverTripState {
  const DriverInTrip({required this.trip});
  final Trip trip;
}

final class DriverTripDone extends DriverTripState {
  const DriverTripDone({required this.trip});
  final Trip trip;
}

final class DriverTripError extends DriverTripState {
  const DriverTripError({required this.message});
  final String message;
}
