import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';

import 'package:rideflow/core/api/trip_api.dart';
import 'package:rideflow/features/trip/domain/trip_state.dart';
import 'package:rideflow/features/trip/providers/trip_notifier.dart';

// ── fakes ─────────────────────────────────────────────────────────────────────

class _FakeTripApi extends Mock implements TripApi {}

// ── helpers ───────────────────────────────────────────────────────────────────

const _pickup = TripLocation(lat: 37.7749, lng: -122.4194);
const _dropoff = TripLocation(lat: 37.8044, lng: -122.2712);

final _fakeQuote = Quote(
  quoteId: 'q-1',
  estimatedFare: 1200,
  currency: 'USD',
  productType: 'economy',
  expiresAt: DateTime.now().add(const Duration(minutes: 5)),
);

final _fakeTrip = Trip(
  id: 'trip-1',
  status: 'requested',
  pickup: _pickup,
  dropoff: _dropoff,
);

ProviderContainer _makeContainer({required TripApi api}) {
  return ProviderContainer(
    overrides: [tripApiProvider.overrideWithValue(api)],
  );
}

void main() {
  late _FakeTripApi api;

  setUp(() {
    api = _FakeTripApi();
    registerFallbackValue(_pickup);
    registerFallbackValue(_dropoff);
  });

  test('initial state is Idle', () {
    final container = _makeContainer(api: api);
    addTearDown(container.dispose);
    expect(container.read(tripNotifierProvider), isA<Idle>());
  });

  group('getQuote', () {
    test('transitions Idle → FetchingQuote → QuoteReady', () async {
      when(() => api.getQuote(
            pickup: any(named: 'pickup'),
            dropoff: any(named: 'dropoff'),
            productType: any(named: 'productType'),
          )).thenAnswer((_) async => _fakeQuote);

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      final future = container
          .read(tripNotifierProvider.notifier)
          .getQuote(pickup: _pickup, dropoff: _dropoff);

      // Mid-flight should be FetchingQuote.
      expect(container.read(tripNotifierProvider), isA<FetchingQuote>());

      await future;
      final state = container.read(tripNotifierProvider);
      expect(state, isA<QuoteReady>());
      expect((state as QuoteReady).quote.quoteId, 'q-1');
    });

    test('transitions to BookingError on failure', () async {
      when(() => api.getQuote(
            pickup: any(named: 'pickup'),
            dropoff: any(named: 'dropoff'),
            productType: any(named: 'productType'),
          )).thenThrow(Exception('no drivers'));

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      await container
          .read(tripNotifierProvider.notifier)
          .getQuote(pickup: _pickup, dropoff: _dropoff);

      expect(container.read(tripNotifierProvider), isA<BookingError>());
    });
  });

  group('bookTrip', () {
    test('transitions QuoteReady → CreatingTrip → TripActive', () async {
      when(() => api.createTrip(
            quoteId: any(named: 'quoteId'),
            pickup: any(named: 'pickup'),
            dropoff: any(named: 'dropoff'),
            idempotencyKey: any(named: 'idempotencyKey'),
          )).thenAnswer((_) async => _fakeTrip);

      when(() => api.getQuote(
            pickup: any(named: 'pickup'),
            dropoff: any(named: 'dropoff'),
            productType: any(named: 'productType'),
          )).thenAnswer((_) async => _fakeQuote);

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      // Get to QuoteReady first.
      await container
          .read(tripNotifierProvider.notifier)
          .getQuote(pickup: _pickup, dropoff: _dropoff);

      await container
          .read(tripNotifierProvider.notifier)
          .bookTrip(pickup: _pickup, dropoff: _dropoff);

      final state = container.read(tripNotifierProvider);
      expect(state, isA<TripActive>());
      expect((state as TripActive).trip.id, 'trip-1');
    });

    test('does nothing when not in QuoteReady state', () async {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      await container
          .read(tripNotifierProvider.notifier)
          .bookTrip(pickup: _pickup, dropoff: _dropoff);

      verifyNever(() => api.createTrip(
            quoteId: any(named: 'quoteId'),
            pickup: any(named: 'pickup'),
            dropoff: any(named: 'dropoff'),
            idempotencyKey: any(named: 'idempotencyKey'),
          ));
    });
  });

  group('onStreamEvent', () {
    // Drives the notifier QuoteReady → TripActive so terminal events apply.
    Future<ProviderContainer> activeTrip() async {
      when(() => api.getQuote(
            pickup: any(named: 'pickup'),
            dropoff: any(named: 'dropoff'),
            productType: any(named: 'productType'),
          )).thenAnswer((_) async => _fakeQuote);
      when(() => api.createTrip(
            quoteId: any(named: 'quoteId'),
            pickup: any(named: 'pickup'),
            dropoff: any(named: 'dropoff'),
            idempotencyKey: any(named: 'idempotencyKey'),
          )).thenAnswer((_) async => _fakeTrip);

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);
      final notifier = container.read(tripNotifierProvider.notifier);
      await notifier.getQuote(pickup: _pickup, dropoff: _dropoff);
      await notifier.bookTrip(pickup: _pickup, dropoff: _dropoff);
      expect(container.read(tripNotifierProvider), isA<TripActive>());
      return container;
    }

    test('TripNoDrivers → BookingError', () async {
      final container = await activeTrip();
      container.read(tripNotifierProvider.notifier).onStreamEvent('TripNoDrivers');
      final state = container.read(tripNotifierProvider);
      expect(state, isA<BookingError>());
      expect((state as BookingError).message, 'No drivers available');
    });

    test('TripCompleted → TripCompleted with the active trip', () async {
      final container = await activeTrip();
      container.read(tripNotifierProvider.notifier).onStreamEvent('TripCompleted');
      final state = container.read(tripNotifierProvider);
      expect(state, isA<TripCompleted>());
      expect((state as TripCompleted).trip.id, 'trip-1');
    });

    test('TripCancelled → Idle', () async {
      final container = await activeTrip();
      container.read(tripNotifierProvider.notifier).onStreamEvent('TripCancelled');
      expect(container.read(tripNotifierProvider), isA<Idle>());
    });

    test('is a no-op when idle', () {
      final container = _makeContainer(api: api);
      addTearDown(container.dispose);
      container.read(tripNotifierProvider.notifier).onStreamEvent('TripNoDrivers');
      expect(container.read(tripNotifierProvider), isA<Idle>());
    });
  });

  group('reset', () {
    test('returns to Idle from any state', () async {
      when(() => api.getQuote(
            pickup: any(named: 'pickup'),
            dropoff: any(named: 'dropoff'),
            productType: any(named: 'productType'),
          )).thenAnswer((_) async => _fakeQuote);

      final container = _makeContainer(api: api);
      addTearDown(container.dispose);

      await container
          .read(tripNotifierProvider.notifier)
          .getQuote(pickup: _pickup, dropoff: _dropoff);
      expect(container.read(tripNotifierProvider), isA<QuoteReady>());

      container.read(tripNotifierProvider.notifier).reset();
      expect(container.read(tripNotifierProvider), isA<Idle>());
    });
  });
}
