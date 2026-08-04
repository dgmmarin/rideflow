import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../core/api/driver_api.dart';
import '../../../core/api/trip_api.dart';
import '../domain/driver_trip_state.dart';

class DriverTripNotifier extends Notifier<DriverTripState> {
  @override
  DriverTripState build() => const DriverIdle();

  /// Called when the matching service pushes an offer over SSE. Ignored unless
  /// the driver is idle (don't clobber an in-progress trip with a stray offer).
  void receiveOffer({required Trip trip, required DateTime expiresAt}) {
    if (state is! DriverIdle) return;
    state = DriverOffered(trip: trip, expiresAt: expiresAt);
  }

  Future<void> accept() async {
    final current = state;
    if (current is! DriverOffered) return;
    try {
      await ref.read(driverApiProvider).acceptTrip(current.trip.id);
      state = DriverEnRoute(trip: current.trip);
    } catch (e) {
      state = DriverTripError(message: e.toString());
    }
  }

  Future<void> decline() async {
    final current = state;
    if (current is! DriverOffered) return;
    try {
      await ref.read(driverApiProvider).declineTrip(current.trip.id);
      state = const DriverIdle();
    } catch (e) {
      state = DriverTripError(message: e.toString());
    }
  }

  Future<void> arrive() async {
    final current = state;
    if (current is! DriverEnRoute) return;
    try {
      final updated = await ref.read(driverApiProvider).arriveAtPickup(current.trip.id);
      state = DriverArrived(trip: updated);
    } catch (e) {
      state = DriverTripError(message: e.toString());
    }
  }

  Future<void> start() async {
    final current = state;
    if (current is! DriverArrived) return;
    try {
      final updated = await ref.read(driverApiProvider).startTrip(current.trip.id);
      state = DriverInTrip(trip: updated);
    } catch (e) {
      state = DriverTripError(message: e.toString());
    }
  }

  Future<void> complete() async {
    final current = state;
    if (current is! DriverInTrip) return;
    try {
      final updated = await ref.read(driverApiProvider).completeTrip(current.trip.id);
      state = DriverTripDone(trip: updated);
    } catch (e) {
      state = DriverTripError(message: e.toString());
    }
  }

  void reset() => state = const DriverIdle();
}

final driverTripNotifierProvider =
    NotifierProvider<DriverTripNotifier, DriverTripState>(
        () => DriverTripNotifier());
