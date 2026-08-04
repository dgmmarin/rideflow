// Default entry point — selects flavor via --dart-define=FLAVOR=rider|driver.
// Run with:
//   fvm flutter run --dart-define=FLAVOR=rider   -t lib/main.dart
//   fvm flutter run --dart-define=FLAVOR=driver  -t lib/main.dart
//
// Or use the dedicated entry points directly:
//   fvm flutter run -t lib/main_rider.dart
//   fvm flutter run -t lib/main_driver.dart

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'app.dart';
import 'core/api/client.dart';

void main() {
  const flavor = String.fromEnvironment('FLAVOR', defaultValue: 'rider');
  runApp(
    ProviderScope(
      overrides: [
        appFlavorProvider.overrideWithValue(
          flavor == 'driver' ? AppFlavor.driver : AppFlavor.rider,
        ),
      ],
      child: const RideFlowApp(),
    ),
  );
}
