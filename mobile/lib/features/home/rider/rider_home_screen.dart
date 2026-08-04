import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

import '../../../core/api/client.dart';
import '../../../core/api/maps_api.dart';
import '../../../core/api/trip_api.dart';
import '../../../core/location/location_service.dart';
import '../../../core/maps/ride_map.dart';
import '../../../core/realtime/reconnecting_banner.dart';
import '../../../core/realtime/reconnecting_sse.dart';
import '../../../core/realtime/trip_stream.dart';
import '../../auth/providers/auth_notifier.dart';
import '../../trip/domain/trip_state.dart';
import '../../trip/presentation/place_search_screen.dart';
import '../../trip/providers/trip_notifier.dart';

/// Default map center when location is unavailable (San Francisco).
const _fallbackCenter = LatLng(37.7749, -122.4194);

class RiderHomeScreen extends ConsumerStatefulWidget {
  const RiderHomeScreen({super.key});

  @override
  ConsumerState<RiderHomeScreen> createState() => _RiderHomeScreenState();
}

class _RiderHomeScreenState extends ConsumerState<RiderHomeScreen> {
  final _mapController = MapController();

  LatLng? _pickup;
  LatLng? _dropoff;
  String? _dropoffLabel;
  List<LatLng> _route = const [];
  bool _locating = true;

  LatLng? _driver;
  int? _etaSeconds;
  StreamSubscription<TripStreamEvent>? _tripSub;
  String? _trackingTripId;
  SseConnectionState _connState = SseConnectionState.connected;

  @override
  void initState() {
    super.initState();
    _initLocation();
  }

  @override
  void dispose() {
    _tripSub?.cancel();
    super.dispose();
  }

  /// Subscribe to the trip's SSE stream and move the driver marker live.
  void _trackTrip(String tripId) {
    if (_trackingTripId == tripId) return;
    _tripSub?.cancel();
    _trackingTripId = tripId;
    final dio = ref.read(dioProvider);
    _tripSub = reconnectingSse(
      (lastId) => tripEventStream(dio, tripId, lastEventId: lastId),
      onState: (s) {
        if (mounted) setState(() => _connState = s);
      },
    ).listen((ev) {
      switch (ev.type) {
        case 'driver_location':
          final lat = (ev.data['lat'] as num?)?.toDouble();
          final lng = (ev.data['lng'] as num?)?.toDouble();
          if (lat != null && lng != null && mounted) {
            setState(() => _driver = LatLng(lat, lng));
          }
        case 'eta':
          final secs = (ev.data['eta_seconds'] as num?)?.toInt();
          if (secs != null && mounted) setState(() => _etaSeconds = secs);
        default:
          // Trip state events (TripNoDrivers/TripCompleted/TripCancelled/…)
          // advance the booking state; the ref.listen below reacts to it.
          ref.read(tripNotifierProvider.notifier).onStreamEvent(ev.type);
      }
    }, onError: (_) {});
  }

  void _stopTracking() {
    _tripSub?.cancel();
    _tripSub = null;
    _trackingTripId = null;
    _driver = null;
    _etaSeconds = null;
    _connState = SseConnectionState.connected;
  }

  Future<void> _initLocation() async {
    try {
      final p = await ref.read(locationServiceProvider).current();
      _pickup = LatLng(p.lat, p.lng);
    } catch (_) {
      _pickup = _fallbackCenter;
    }
    if (!mounted) return;
    setState(() => _locating = false);
    _mapController.move(_pickup!, 15);
  }

  Future<void> _pickDestination() async {
    final choice = await Navigator.of(context).push<PlaceSuggestion>(
      MaterialPageRoute(
        builder: (_) => PlaceSearchScreen(near: _pickup),
        fullscreenDialog: true,
      ),
    );
    if (choice == null) return;
    try {
      final dest = await ref.read(mapsApiProvider).place(choice.placeId);
      setState(() {
        _dropoff = dest;
        _dropoffLabel = choice.primaryText;
      });
      await _refreshRouteAndQuote();
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text('Could not load place: $e')));
      }
    }
  }

  Future<void> _refreshRouteAndQuote() async {
    final pickup = _pickup;
    final dropoff = _dropoff;
    if (pickup == null || dropoff == null) return;

    try {
      final route = await ref.read(mapsApiProvider).route(pickup, dropoff);
      if (mounted) setState(() => _route = route.polyline);
      _mapController.fitCamera(
        CameraFit.coordinates(
          coordinates: [pickup, dropoff],
          padding: const EdgeInsets.all(80),
        ),
      );
    } catch (_) {
      // Route preview is best-effort; the quote below is the source of truth.
    }

    await ref.read(tripNotifierProvider.notifier).getQuote(
          pickup: TripLocation(lat: pickup.latitude, lng: pickup.longitude),
          dropoff: TripLocation(lat: dropoff.latitude, lng: dropoff.longitude),
        );
  }

  void _book() {
    final pickup = _pickup!;
    final dropoff = _dropoff!;
    ref.read(tripNotifierProvider.notifier).bookTrip(
          pickup: TripLocation(lat: pickup.latitude, lng: pickup.longitude),
          dropoff: TripLocation(lat: dropoff.latitude, lng: dropoff.longitude),
        );
  }

  List<MapMarker> get _markers => [
        if (_pickup != null) MapMarker(point: _pickup!, kind: MarkerKind.pickup),
        if (_dropoff != null)
          MapMarker(point: _dropoff!, kind: MarkerKind.dropoff),
        if (_driver != null) MapMarker(point: _driver!, kind: MarkerKind.driver),
      ];

  @override
  Widget build(BuildContext context) {
    final tripState = ref.watch(tripNotifierProvider);
    final mapBuilder = ref.watch(rideMapBuilderProvider);

    // Start/stop live driver tracking as the trip becomes active/terminal.
    ref.listen<TripBookingState>(tripNotifierProvider, (_, next) {
      switch (next) {
        case TripActive(:final trip):
          _trackTrip(trip.id);
        case TripCompleted() || Idle() || BookingError():
          if (_trackingTripId != null) setState(_stopTracking);
        default:
          break;
      }
    });

    return Scaffold(
      body: Stack(
        children: [
          if (_locating)
            const Center(child: CircularProgressIndicator())
          else
            mapBuilder.build(
              center: _pickup ?? _fallbackCenter,
              zoom: 15,
              markers: _markers,
              route: _route,
              controller: _mapController,
            ),

          // Top: destination search + menu.
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Row(
                children: [
                  Expanded(
                    child: Card(
                      elevation: 4,
                      child: ListTile(
                        key: const Key('where_to_field'),
                        leading: const Icon(Icons.search),
                        title: Text(_dropoffLabel ?? 'Where to?'),
                        onTap: _pickDestination,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  _MenuButton(),
                ],
              ),
            ),
          ),

          // Reconnecting hint while live tracking recovers a dropped stream.
          if (_trackingTripId != null &&
              _connState == SseConnectionState.reconnecting)
            const ReconnectingBanner(),

          // Bottom: contextual booking panel.
          Align(
            alignment: Alignment.bottomCenter,
            child: _BookingPanel(
              state: tripState,
              hasDestination: _dropoff != null,
              etaSeconds: _etaSeconds,
              onBook: _book,
              onReset: () {
                ref.read(tripNotifierProvider.notifier).reset();
                setState(() {
                  _dropoff = null;
                  _dropoffLabel = null;
                  _route = const [];
                });
              },
            ),
          ),
        ],
      ),
    );
  }
}

class _MenuButton extends ConsumerWidget {
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Card(
      elevation: 4,
      shape: const CircleBorder(),
      child: PopupMenuButton<String>(
        icon: const Icon(Icons.menu),
        onSelected: (v) {
          if (v == 'logout') {
            ref.read(authNotifierProvider.notifier).logout();
          }
        },
        itemBuilder: (_) => const [
          PopupMenuItem(value: 'logout', child: Text('Log out')),
        ],
      ),
    );
  }
}

class _BookingPanel extends StatelessWidget {
  const _BookingPanel({
    required this.state,
    required this.hasDestination,
    required this.etaSeconds,
    required this.onBook,
    required this.onReset,
  });

  final TripBookingState state;
  final bool hasDestination;
  final int? etaSeconds;
  final VoidCallback onBook;
  final VoidCallback onReset;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.all(12),
      elevation: 6,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: switch (state) {
          QuoteReady(:final quote) => Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text('Estimated fare',
                    style: Theme.of(context).textTheme.titleMedium),
                Text('\$${(quote.estimatedFare / 100).toStringAsFixed(2)}',
                    style: Theme.of(context).textTheme.headlineMedium),
                const SizedBox(height: 12),
                FilledButton(
                  key: const Key('book_button'),
                  onPressed: onBook,
                  child: const Text('Book ride'),
                ),
                TextButton(onPressed: onReset, child: const Text('Cancel')),
              ],
            ),
          FetchingQuote() || CreatingTrip() => const Padding(
              padding: EdgeInsets.all(8),
              child: Center(child: CircularProgressIndicator()),
            ),
          TripActive(:final trip) => Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(Icons.local_taxi, size: 40, color: Colors.green),
                Text('Trip ${trip.status}',
                    style: Theme.of(context).textTheme.titleMedium),
                if (etaSeconds != null)
                  Text('Arriving in ~${(etaSeconds! / 60).round().clamp(1, 999)} min',
                      style: Theme.of(context).textTheme.bodyMedium),
                Text('ID: ${trip.id}',
                    style: Theme.of(context).textTheme.bodySmall),
              ],
            ),
          TripCompleted() => Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Icon(Icons.check_circle, size: 40, color: Colors.green),
                const Text('Trip complete!'),
                FilledButton(onPressed: onReset, child: const Text('Done')),
              ],
            ),
          BookingError(:final message) => Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(message, style: const TextStyle(color: Colors.red)),
                FilledButton(onPressed: onReset, child: const Text('Try again')),
              ],
            ),
          _ => Text(
              hasDestination
                  ? 'Getting your quote…'
                  : 'Where do you want to go?',
              textAlign: TextAlign.center,
            ),
        },
      ),
    );
  }
}
