# Dev recipe: GPS in the Android emulator

The app uses real device GPS via the `geolocator` plugin (see
`mobile/lib/core/location/location_service.dart`). On the Android emulator there
is no real GPS — you inject a mock location over ADB, and `geolocator` reads it.

## Set a fixed location

```bash
adb -s emulator-5554 emu geo fix <lng> <lat>
# e.g. San Francisco (note: longitude FIRST, then latitude):
adb -s emulator-5554 emu geo fix -122.4194 37.7749
```

A successful inject prints `OK`. The next `geolocator` read returns this point.

> ADB lives at `~/Android/Sdk/platform-tools/adb` (not on PATH by default).
> List running emulators with `adb devices`.

## Play back a moving route (for live-tracking demos)

Use the emulator's **Extended controls → Location** panel: load a GPX/KML route
and press play, or step through points. Each step is delivered to
`Geolocator.getPositionStream()` so a moving driver marker can be demoed with a
single emulator.

## Permissions

`android/app/src/main/AndroidManifest.xml` declares `ACCESS_FINE_LOCATION` and
`ACCESS_COARSE_LOCATION`. The app requests runtime permission on first use; on a
fresh emulator, accept the dialog (or pre-grant:
`adb -s emulator-5554 shell pm grant com.rideflow.rideflow android.permission.ACCESS_FINE_LOCATION`).

## Status

Verified in Phase 0: `adb emu geo fix` is accepted by the running emulator (`OK`).
The `geolocator` wrapper is unit-tested against a mocked `GeolocatorPlatform`
(`mobile/test/core/location/location_service_test.dart`). Live in-app read is
exercised by the Phase 2 rider map-home screen (first consumer of
`locationServiceProvider`).

## Related

- Simulated-driver tool (POST synthetic positions to `/v1/drivers/me/location`)
  lands in Phase 3, once the location→NATS→trip-SSE relay makes those positions
  visible to riders. Until then it has nothing to render against.
