import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:latlong2/latlong.dart';

import '../../../core/api/client.dart';
import '../../../core/api/driver_api.dart';
import '../../../core/api/maps_api.dart';
import '../../../core/api/trip_api.dart';
import '../../../core/location/location_service.dart';
import '../../../core/maps/ride_map.dart';
import '../../../core/realtime/driver_stream.dart';
import '../../../core/realtime/reconnecting_banner.dart';
import '../../../core/realtime/reconnecting_sse.dart';
import '../../auth/providers/auth_notifier.dart';
import '../../trip/domain/driver_trip_state.dart';
import '../../trip/providers/driver_trip_notifier.dart';

const _fallbackCenter = LatLng(37.7749, -122.4194);
const _pingInterval = Duration(seconds: 4);

class DriverHomeScreen extends ConsumerStatefulWidget {
  const DriverHomeScreen({super.key});

  @override
  ConsumerState<DriverHomeScreen> createState() => _DriverHomeScreenState();
}

class _DriverHomeScreenState extends ConsumerState<DriverHomeScreen> {
  final _mapController = MapController();

  bool _isOnline = false;
  bool _togglingOnline = false;
  bool _locating = true;
  LatLng? _here;
  List<LatLng> _route = const [];

  Timer? _ticker;
  StreamSubscription<dynamic>? _offerSub;
  SseConnectionState _connState = SseConnectionState.connected;

  @override
  void initState() {
    super.initState();
    _initLocation();
  }

  @override
  void dispose() {
    _ticker?.cancel();
    _offerSub?.cancel();
    super.dispose();
  }

  Future<void> _initLocation() async {
    try {
      final p = await ref.read(locationServiceProvider).current();
      _here = LatLng(p.lat, p.lng);
    } catch (_) {
      _here = _fallbackCenter;
    }
    if (!mounted) return;
    setState(() => _locating = false);
    _mapController.move(_here!, 15);
  }

  Future<void> _toggleOnline(bool value) async {
    setState(() => _togglingOnline = true);
    try {
      final api = ref.read(driverApiProvider);
      final here = _here ?? _fallbackCenter;
      if (value) {
        await api.goOnline(lat: here.latitude, lng: here.longitude);
        _startTicker();
        _subscribeOffers();
      } else {
        _ticker?.cancel();
        await _offerSub?.cancel();
        _offerSub = null;
        _connState = SseConnectionState.connected;
        await api.goOffline();
        ref.read(driverTripNotifierProvider.notifier).reset();
      }
      if (mounted) setState(() => _isOnline = value);
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text('Failed: $e')));
      }
    } finally {
      if (mounted) setState(() => _togglingOnline = false);
    }
  }

  void _startTicker() {
    _ticker?.cancel();
    _ticker = Timer.periodic(_pingInterval, (_) => _pingLocation());
  }

  Future<void> _pingLocation() async {
    try {
      final p = await ref.read(locationServiceProvider).current();
      final here = LatLng(p.lat, p.lng);
      if (mounted) setState(() => _here = here);
      await ref
          .read(driverApiProvider)
          .updateLocation(lat: here.latitude, lng: here.longitude);
    } catch (_) {
      // Best-effort; the next tick retries.
    }
  }

  void _subscribeOffers() {
    _offerSub?.cancel();
    final dio = ref.read(dioProvider);
    _offerSub = reconnectingSse(
      (lastId) => driverEventStream(dio, lastEventId: lastId),
      onState: (s) {
        if (mounted) setState(() => _connState = s);
      },
    ).listen((ev) {
      if (ev.type == 'offer') {
        final offer = DriverOffer.fromJson(ev.data);
        ref.read(driverTripNotifierProvider.notifier).receiveOffer(
              trip: _offerToTrip(offer),
              expiresAt: offer.expiresAt,
            );
      }
      // 'offer_revoked' is handled implicitly: if the driver doesn't accept,
      // the offer card's countdown lapses back to idle.
    }, onError: (_) {});
  }

  Trip _offerToTrip(DriverOffer o) {
    // Dropoff is unknown at offer time; placeholder it to the pickup (never
    // shown — the offer card displays pickup only, and the real dropoff arrives
    // with the trip once the driver accepts).
    final dropoff = o.dropoff ?? o.pickup;
    return Trip(
      id: o.tripId,
      status: 'offered',
      pickup: TripLocation(lat: o.pickup.latitude, lng: o.pickup.longitude),
      dropoff: TripLocation(lat: dropoff.latitude, lng: dropoff.longitude),
    );
  }

  LatLng _ll(TripLocation l) => LatLng(l.lat, l.lng);

  Future<void> _loadRoute(LatLng from, LatLng to) async {
    try {
      final r = await ref.read(mapsApiProvider).route(from, to);
      if (mounted) setState(() => _route = r.polyline);
      _mapController.fitCamera(
        CameraFit.coordinates(
            coordinates: [from, to], padding: const EdgeInsets.all(80)),
      );
    } catch (_) {/* best-effort */}
  }

  List<MapMarker> _markersFor(DriverTripState s) {
    final here = _here;
    return [
      if (here != null) MapMarker(point: here, kind: MarkerKind.driver),
      switch (s) {
        DriverOffered(:final trip) => MapMarker(
            point: _ll(trip.pickup), kind: MarkerKind.pickup),
        DriverEnRoute(:final trip) =>
          MapMarker(point: _ll(trip.pickup), kind: MarkerKind.pickup),
        DriverArrived(:final trip) =>
          MapMarker(point: _ll(trip.pickup), kind: MarkerKind.pickup),
        DriverInTrip(:final trip) =>
          MapMarker(point: _ll(trip.dropoff), kind: MarkerKind.dropoff),
        _ => null,
      },
    ].whereType<MapMarker>().toList();
  }

  @override
  Widget build(BuildContext context) {
    final tripState = ref.watch(driverTripNotifierProvider);
    final mapBuilder = ref.watch(rideMapBuilderProvider);

    // Draw the relevant leg as the trip advances.
    ref.listen<DriverTripState>(driverTripNotifierProvider, (_, next) {
      final here = _here ?? _fallbackCenter;
      switch (next) {
        case DriverEnRoute(:final trip):
          _loadRoute(here, _ll(trip.pickup));
        case DriverInTrip(:final trip):
          _loadRoute(_ll(trip.pickup), _ll(trip.dropoff));
        case DriverIdle() || DriverTripDone():
          if (_route.isNotEmpty) setState(() => _route = const []);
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
              center: _here ?? _fallbackCenter,
              zoom: 15,
              markers: _markersFor(tripState),
              route: _route,
              controller: _mapController,
            ),

          // Top: online toggle + logout.
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Row(
                children: [
                  Expanded(
                    child: _OnlineToggle(
                      isOnline: _isOnline,
                      loading: _togglingOnline,
                      onChanged: _toggleOnline,
                    ),
                  ),
                  const SizedBox(width: 8),
                  Card(
                    elevation: 4,
                    shape: const CircleBorder(),
                    child: IconButton(
                      icon: const Icon(Icons.logout),
                      onPressed: () =>
                          ref.read(authNotifierProvider.notifier).logout(),
                    ),
                  ),
                ],
              ),
            ),
          ),

          // Reconnecting hint while the offer stream recovers a dropped link.
          if (_isOnline && _connState == SseConnectionState.reconnecting)
            const ReconnectingBanner(),

          // Bottom: contextual trip card.
          Align(
            alignment: Alignment.bottomCenter,
            child: switch (tripState) {
              DriverIdle() =>
                _isOnline ? const _WaitingForOffer() : const _OfflinePrompt(),
              DriverOffered(:final trip, :final expiresAt) =>
                _OfferCard(trip: trip, expiresAt: expiresAt),
              DriverEnRoute(:final trip) =>
                _ActiveTripCard(trip: trip, phase: 'Head to pickup'),
              DriverArrived(:final trip) => _ActiveTripCard(
                  trip: trip, phase: 'Arrived — waiting for rider'),
              DriverInTrip(:final trip) =>
                _ActiveTripCard(trip: trip, phase: 'Trip in progress'),
              DriverTripDone(:final trip) => _TripDoneCard(trip: trip),
              DriverTripError(:final message) => _ErrorCard(message: message),
            },
          ),
        ],
      ),
    );
  }
}

// ── sub-widgets ───────────────────────────────────────────────────────────────

class _OnlineToggle extends StatelessWidget {
  const _OnlineToggle({
    required this.isOnline,
    required this.loading,
    required this.onChanged,
  });

  final bool isOnline;
  final bool loading;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    return Card(
      elevation: 4,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        child: Row(
          children: [
            Icon(
              isOnline ? Icons.circle : Icons.circle_outlined,
              color: isOnline ? Colors.green : Colors.grey,
              size: 14,
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                isOnline ? 'Online — accepting trips' : 'Offline',
                style: Theme.of(context).textTheme.titleMedium,
              ),
            ),
            if (loading)
              const SizedBox(
                width: 24,
                height: 24,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            else
              Switch(
                key: const Key('online_toggle'),
                value: isOnline,
                onChanged: onChanged,
              ),
          ],
        ),
      ),
    );
  }
}

class _OfflinePrompt extends StatelessWidget {
  const _OfflinePrompt();

  @override
  Widget build(BuildContext context) {
    return const _PanelCard(
      child: Text(
        'Toggle online to start receiving trip offers.',
        textAlign: TextAlign.center,
      ),
    );
  }
}

class _WaitingForOffer extends StatelessWidget {
  const _WaitingForOffer();

  @override
  Widget build(BuildContext context) {
    return const _PanelCard(
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          SizedBox(
              width: 20,
              height: 20,
              child: CircularProgressIndicator(strokeWidth: 2)),
          SizedBox(width: 16),
          Text('Waiting for a trip offer…'),
        ],
      ),
    );
  }
}

class _PanelCard extends StatelessWidget {
  const _PanelCard({required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.all(12),
      elevation: 6,
      child: Padding(padding: const EdgeInsets.all(20), child: child),
    );
  }
}

class _OfferCard extends ConsumerStatefulWidget {
  const _OfferCard({required this.trip, required this.expiresAt});

  final Trip trip;
  final DateTime expiresAt;

  @override
  ConsumerState<_OfferCard> createState() => _OfferCardState();
}

class _OfferCardState extends ConsumerState<_OfferCard> {
  Timer? _countdown;
  int _remaining = 0;

  @override
  void initState() {
    super.initState();
    _tick();
    _countdown = Timer.periodic(const Duration(seconds: 1), (_) => _tick());
  }

  void _tick() {
    final secs = widget.expiresAt.difference(DateTime.now()).inSeconds;
    if (mounted) setState(() => _remaining = secs < 0 ? 0 : secs);
  }

  @override
  void dispose() {
    _countdown?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final trip = widget.trip;
    final notifier = ref.read(driverTripNotifierProvider.notifier);

    return _PanelCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text('Trip offer!',
                  style: Theme.of(context).textTheme.headlineSmall),
              Chip(label: Text('${_remaining}s')),
            ],
          ),
          const SizedBox(height: 8),
          Text(
              'Pickup: ${trip.pickup.address ?? '${trip.pickup.lat.toStringAsFixed(4)}, ${trip.pickup.lng.toStringAsFixed(4)}'}'),
          const Text('Destination shown after you accept',
              style: TextStyle(color: Colors.black54, fontSize: 12)),
          const SizedBox(height: 16),
          Row(
            children: [
              Expanded(
                child: OutlinedButton(
                  key: const Key('decline_button'),
                  onPressed: notifier.decline,
                  child: const Text('Decline'),
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: FilledButton(
                  key: const Key('accept_button'),
                  onPressed: notifier.accept,
                  child: const Text('Accept'),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _ActiveTripCard extends ConsumerWidget {
  const _ActiveTripCard({required this.trip, required this.phase});

  final Trip trip;
  final String phase;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final notifier = ref.read(driverTripNotifierProvider.notifier);
    final tripState = ref.watch(driverTripNotifierProvider);

    return _PanelCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(phase, style: Theme.of(context).textTheme.titleLarge),
          const SizedBox(height: 16),
          switch (tripState) {
            DriverEnRoute() => FilledButton(
                key: const Key('arrived_button'),
                onPressed: notifier.arrive,
                child: const Text("I've arrived"),
              ),
            DriverArrived() => FilledButton(
                key: const Key('start_trip_button'),
                onPressed: notifier.start,
                child: const Text('Start trip'),
              ),
            DriverInTrip() => FilledButton(
                key: const Key('complete_button'),
                onPressed: notifier.complete,
                child: const Text('Complete trip'),
              ),
            _ => const SizedBox.shrink(),
          },
        ],
      ),
    );
  }
}

class _TripDoneCard extends ConsumerWidget {
  const _TripDoneCard({required this.trip});

  final Trip trip;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return _PanelCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          const Icon(Icons.check_circle, color: Colors.green, size: 48),
          const SizedBox(height: 12),
          Text('Trip completed!',
              style: Theme.of(context).textTheme.titleLarge,
              textAlign: TextAlign.center),
          const SizedBox(height: 16),
          FilledButton(
            onPressed: () =>
                ref.read(driverTripNotifierProvider.notifier).reset(),
            child: const Text('Done'),
          ),
        ],
      ),
    );
  }
}

class _ErrorCard extends ConsumerWidget {
  const _ErrorCard({required this.message});

  final String message;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return _PanelCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(message, style: const TextStyle(color: Colors.red)),
          const SizedBox(height: 12),
          FilledButton(
            onPressed: () =>
                ref.read(driverTripNotifierProvider.notifier).reset(),
            child: const Text('OK'),
          ),
        ],
      ),
    );
  }
}
