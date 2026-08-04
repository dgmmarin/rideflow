import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';

import 'package:rideflow/core/api/driver_api.dart';
import 'package:rideflow/core/api/trip_api.dart';
import 'package:rideflow/features/trip/domain/driver_trip_state.dart';
import 'package:rideflow/features/trip/providers/driver_trip_notifier.dart';

// ── fakes ─────────────────────────────────────────────────────────────────────

class _FakeDriverApi extends Mock implements DriverApi {}

// ── helpers ───────────────────────────────────────────────────────────────────

const _pickup = TripLocation(lat: 37.7749, lng: -122.4194);
const _dropoff = TripLocation(lat: 37.8044, lng: -122.2712);

final _fakeTrip = Trip(
  id: 'trip-1',
  status: 'accepted',
  pickup: _pickup,
  dropoff: _dropoff,
);

final _expiresAt = DateTime.now().add(const Duration(seconds: 30));

ProviderContainer _makeContainer({required DriverApi api}) {
  return ProviderContainer(
    overrides: [driverApiProvider.overrideWithValue(api)],
  );
}

void main() {
  late _FakeDriverApi api;

  setUp(() {
    api = _FakeDriverApi();
  });

  test('initial state is DriverIdle', () {
    final container = _makeContainer(api: api);
    addTearDown(container.dispose);
    expect(container.read(driverTripNotifierProvider), isA<DriverIdle>());
  });

  group('receiveOffer', () {
    test('transitions DriverIdle → DriverOffered', () {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);

      final state = container.read(driverTripNotifierProvider);
      expect(state, isA<DriverOffered>());
      expect((state as DriverOffered).trip.id, 'trip-1');
    });
  });

  group('accept', () {
    test('transitions DriverOffered → DriverEnRoute', () async {
      when(() => api.acceptTrip(any())).thenAnswer((_) async {});

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);

      await container.read(driverTripNotifierProvider.notifier).accept();

      final state = container.read(driverTripNotifierProvider);
      expect(state, isA<DriverEnRoute>());
      expect((state as DriverEnRoute).trip.id, 'trip-1');
      verify(() => api.acceptTrip('trip-1')).called(1);
    });

    test('does nothing when not DriverOffered', () async {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      await container.read(driverTripNotifierProvider.notifier).accept();

      expect(container.read(driverTripNotifierProvider), isA<DriverIdle>());
      verifyNever(() => api.acceptTrip(any()));
    });

    test('transitions to DriverTripError on API failure', () async {
      when(() => api.acceptTrip(any())).thenThrow(Exception('server error'));

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);

      await container.read(driverTripNotifierProvider.notifier).accept();

      expect(container.read(driverTripNotifierProvider), isA<DriverTripError>());
    });
  });

  group('decline', () {
    test('transitions DriverOffered → DriverIdle', () async {
      when(() => api.declineTrip(any())).thenAnswer((_) async {});

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);

      await container.read(driverTripNotifierProvider.notifier).decline();

      expect(container.read(driverTripNotifierProvider), isA<DriverIdle>());
      verify(() => api.declineTrip('trip-1')).called(1);
    });

    test('does nothing when not DriverOffered', () async {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      await container.read(driverTripNotifierProvider.notifier).decline();

      verifyNever(() => api.declineTrip(any()));
    });
  });

  group('arrive', () {
    test('transitions DriverEnRoute → DriverArrived', () async {
      when(() => api.acceptTrip(any())).thenAnswer((_) async {});
      final arrivedTrip = Trip(
        id: 'trip-1',
        status: 'arrived',
        pickup: _pickup,
        dropoff: _dropoff,
      );
      when(() => api.arriveAtPickup(any()))
          .thenAnswer((_) async => arrivedTrip);

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);
      await container.read(driverTripNotifierProvider.notifier).accept();

      await container.read(driverTripNotifierProvider.notifier).arrive();

      final state = container.read(driverTripNotifierProvider);
      expect(state, isA<DriverArrived>());
      expect((state as DriverArrived).trip.status, 'arrived');
      verify(() => api.arriveAtPickup('trip-1')).called(1);
    });

    test('does nothing when not DriverEnRoute', () async {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      await container.read(driverTripNotifierProvider.notifier).arrive();

      verifyNever(() => api.arriveAtPickup(any()));
    });
  });

  group('start', () {
    test('transitions DriverArrived → DriverInTrip', () async {
      when(() => api.acceptTrip(any())).thenAnswer((_) async {});
      when(() => api.arriveAtPickup(any()))
          .thenAnswer((_) async => Trip(
                id: 'trip-1',
                status: 'arrived',
                pickup: _pickup,
                dropoff: _dropoff,
              ));
      final inProgressTrip = Trip(
        id: 'trip-1',
        status: 'in_progress',
        pickup: _pickup,
        dropoff: _dropoff,
      );
      when(() => api.startTrip(any()))
          .thenAnswer((_) async => inProgressTrip);

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);
      await container.read(driverTripNotifierProvider.notifier).accept();
      await container.read(driverTripNotifierProvider.notifier).arrive();

      await container.read(driverTripNotifierProvider.notifier).start();

      final state = container.read(driverTripNotifierProvider);
      expect(state, isA<DriverInTrip>());
      expect((state as DriverInTrip).trip.status, 'in_progress');
      verify(() => api.startTrip('trip-1')).called(1);
    });

    test('does nothing when not DriverArrived', () async {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      await container.read(driverTripNotifierProvider.notifier).start();

      verifyNever(() => api.startTrip(any()));
    });
  });

  group('complete', () {
    test('transitions DriverInTrip → DriverTripDone', () async {
      when(() => api.acceptTrip(any())).thenAnswer((_) async {});
      when(() => api.arriveAtPickup(any())).thenAnswer((_) async => Trip(
            id: 'trip-1',
            status: 'arrived',
            pickup: _pickup,
            dropoff: _dropoff,
          ));
      when(() => api.startTrip(any())).thenAnswer((_) async => Trip(
            id: 'trip-1',
            status: 'in_progress',
            pickup: _pickup,
            dropoff: _dropoff,
          ));
      final doneTrip = Trip(
        id: 'trip-1',
        status: 'completed',
        pickup: _pickup,
        dropoff: _dropoff,
      );
      when(() => api.completeTrip(any())).thenAnswer((_) async => doneTrip);

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);
      await container.read(driverTripNotifierProvider.notifier).accept();
      await container.read(driverTripNotifierProvider.notifier).arrive();
      await container.read(driverTripNotifierProvider.notifier).start();

      await container.read(driverTripNotifierProvider.notifier).complete();

      final state = container.read(driverTripNotifierProvider);
      expect(state, isA<DriverTripDone>());
      expect((state as DriverTripDone).trip.status, 'completed');
      verify(() => api.completeTrip('trip-1')).called(1);
    });

    test('does nothing when not DriverInTrip', () async {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      await container.read(driverTripNotifierProvider.notifier).complete();

      verifyNever(() => api.completeTrip(any()));
    });
  });

  group('reset', () {
    test('returns to DriverIdle from DriverOffered', () {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);
      expect(
          container.read(driverTripNotifierProvider), isA<DriverOffered>());

      container.read(driverTripNotifierProvider.notifier).reset();
      expect(container.read(driverTripNotifierProvider), isA<DriverIdle>());
    });

    test('returns to DriverIdle from DriverTripError', () async {
      when(() => api.acceptTrip(any())).thenThrow(Exception('boom'));

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      container
          .read(driverTripNotifierProvider.notifier)
          .receiveOffer(trip: _fakeTrip, expiresAt: _expiresAt);
      await container.read(driverTripNotifierProvider.notifier).accept();
      expect(
          container.read(driverTripNotifierProvider), isA<DriverTripError>());

      container.read(driverTripNotifierProvider.notifier).reset();
      expect(container.read(driverTripNotifierProvider), isA<DriverIdle>());
    });
  });
}
