import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:latlong2/latlong.dart';
import 'package:rideflow/core/api/maps_api.dart';
import 'package:rideflow/features/trip/presentation/place_search_screen.dart';

class FakeMapsApi extends MapsApi {
  FakeMapsApi() : super(Dio());

  String? lastQuery;

  @override
  Future<List<PlaceSuggestion>> autocomplete(String query, {LatLng? near}) async {
    lastQuery = query;
    return const [
      PlaceSuggestion(
        placeId: 'oak-airport',
        primaryText: 'Oakland International Airport',
        secondaryText: 'Oakland, CA',
      ),
      PlaceSuggestion(
        placeId: 'sf-airport',
        primaryText: 'San Francisco International Airport',
        secondaryText: 'San Francisco, CA',
      ),
    ];
  }
}

void main() {
  testWidgets('typing shows debounced autocomplete results', (tester) async {
    final fake = FakeMapsApi();
    await tester.pumpWidget(ProviderScope(
      overrides: [mapsApiProvider.overrideWithValue(fake)],
      child: const MaterialApp(home: PlaceSearchScreen()),
    ));

    await tester.enterText(find.byKey(const Key('place_search_field')), 'air');
    // Fire the 250ms debounce timer and let the async search resolve.
    await tester.pump(const Duration(milliseconds: 300));
    await tester.pump();

    expect(fake.lastQuery, 'air');
    expect(find.text('Oakland International Airport'), findsOneWidget);
    expect(find.text('San Francisco International Airport'), findsOneWidget);
  });

  testWidgets('empty query clears results without calling the API',
      (tester) async {
    final fake = FakeMapsApi();
    await tester.pumpWidget(ProviderScope(
      overrides: [mapsApiProvider.overrideWithValue(fake)],
      child: const MaterialApp(home: PlaceSearchScreen()),
    ));

    await tester.enterText(find.byKey(const Key('place_search_field')), '   ');
    await tester.pump(const Duration(milliseconds: 300));

    expect(fake.lastQuery, isNull);
    expect(find.byType(ListTile), findsNothing);
  });
}
