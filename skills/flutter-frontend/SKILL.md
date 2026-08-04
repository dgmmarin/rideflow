---
name: flutter-frontend
description: >-
  Build RideFlow's Flutter mobile app the test-first way. Use this skill for ANY
  work in app/* — rider or driver screens, Riverpod state, the generated API
  client, map/location UI, or the two build flavors. It carries the feature-first
  folder layout, the widget/unit test loop, Riverpod provider patterns, the
  rider-vs-driver flavor setup, and how to consume the OpenAPI-generated Dart
  client instead of hand-writing HTTP. Load it BEFORE touching Dart so state and
  tests follow one shape.
---

# Flutter frontend

One app, two flavors (rider, driver), shared core. You write the widget or
provider test first, then the UI.

## Folder layout (feature-first)

```
app/
  lib/
    core/            # theme, router, env, dio client, error mapping
    api/             # GENERATED OpenAPI Dart client — do not hand-edit
    features/
      auth/
        data/        # repositories wrapping the generated client
        application/ # Riverpod providers / notifiers (state)
        presentation/# screens + widgets
      trip/
      tracking/
      payment/
    flavors/
      rider_main.dart
      driver_main.dart
  test/              # mirrors lib/features structure
  integration_test/
```

A feature owns its `data` / `application` / `presentation` triplet. Cross-feature
sharing goes through `core`, never sideways between features.

## The loop

**RED.** Write the failing test first.

- Provider/notifier logic → `ProviderContainer` unit test, no widgets.
- Screen behavior → `testWidgets` with a pumped widget and overridden providers.

```dart
testWidgets('shows quote price when quote loads', (tester) async {
  final container = ProviderContainer(overrides: [
    quoteProvider.overrideWith((ref) => Quote(total: Money(amount: 1240, currency: 'USD'))),
  ]);
  await tester.pumpWidget(UncontrolledProviderScope(
    container: container, child: const MaterialApp(home: QuoteCard())));
  expect(find.text('\$12.40'), findsOneWidget);
});
```

Run `flutter test` and confirm it fails first.

**GREEN.** Build the minimum widget/provider to pass.

**REFACTOR.** Extract widgets, name things, keep `flutter test` green and
`dart analyze` clean.

## State with Riverpod

- State is held in `AsyncNotifier` / `Notifier` providers under `application/`.
- Screens `ref.watch` providers; they never call `dio` or the API client directly.
- A repository in `data/` wraps the generated client and returns domain models.
- Test by overriding providers — that is why nothing reaches for a singleton.

## API client — generated, not hand-written

Do not write HTTP calls by hand. The client is generated from the same specs in
`api/openapi/` that the backend implements:

```bash
dart run build_runner build   # or openapi-generator for the dart-dio client
```

Wrap the generated client in a feature repository so the rest of the app depends
on your models, not on generated types. When an endpoint changes, the contract
changes first (load `openapi-contract`), then you regenerate, then the repo and
tests follow.

## Flavors (rider vs driver)

Two entrypoints, one codebase. `rider_main.dart` and `driver_main.dart` each call
a shared `bootstrap(Flavor flavor)` that picks the initial route, theme accent,
and which feature set is enabled. Run with:

```bash
flutter run -t lib/flavors/rider_main.dart  --flavor rider
flutter run -t lib/flavors/driver_main.dart --flavor driver
```

Never branch on flavor deep inside a widget; resolve it once at bootstrap and
inject the result through a provider.

## Conventions

- Money arrives as `{amount:int, currency:string}` minor units — format at the
  edge for display, never compute fares on the client.
- All times are UTC from the API; convert to local only for display.
- The live map subscribes to trip updates through a provider; throttle redraws so
  a moving driver doesn't rebuild the tree every frame.
- Keep secrets out of the app; the client talks only to the API gateway.

## Done

`flutter test` green, `dart analyze` clean, `dart format` applied, both flavors
launch, and a conventional commit referencing the story ID
(e.g. `feat(app): quote card (US-017)`).
