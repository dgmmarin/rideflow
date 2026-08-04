import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'core/router/router.dart';
import 'core/api/client.dart';

class RideFlowApp extends ConsumerWidget {
  const RideFlowApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final router = ref.watch(routerProvider);
    final flavor = ref.read(appFlavorProvider);

    return MaterialApp.router(
      title: flavor == AppFlavor.rider ? 'RideFlow Rider' : 'RideFlow Driver',
      theme: _buildTheme(flavor),
      routerConfig: router,
      debugShowCheckedModeBanner: false,
    );
  }

  ThemeData _buildTheme(AppFlavor flavor) {
    final seed = flavor == AppFlavor.rider ? Colors.blue : Colors.green;
    return ThemeData(
      useMaterial3: true,
      colorSchemeSeed: seed,
      fontFamily: 'Inter',
    );
  }
}
