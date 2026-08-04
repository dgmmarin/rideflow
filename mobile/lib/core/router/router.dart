import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../features/auth/domain/auth_state.dart';
import '../../features/auth/presentation/login_screen.dart';
import '../../features/auth/presentation/otp_screen.dart';
import '../../features/auth/providers/auth_notifier.dart';
import '../../features/home/driver/driver_home_screen.dart';
import '../../features/home/rider/rider_home_screen.dart';
import '../api/client.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final flavor = ref.read(appFlavorProvider);

  return GoRouter(
    initialLocation: '/login',
    redirect: (context, state) {
      final authState = ref.read(authNotifierProvider).valueOrNull;
      final isLoggedIn = authState is Authenticated;
      final isLoginPath =
          state.matchedLocation == '/login' || state.matchedLocation == '/otp';

      if (!isLoggedIn && !isLoginPath) return '/login';
      if (isLoggedIn && isLoginPath) return '/home';
      return null;
    },
    refreshListenable: _AuthStateListenable(ref),
    routes: [
      GoRoute(
        path: '/login',
        builder: (_, __) => const LoginScreen(),
      ),
      GoRoute(
        path: '/otp',
        builder: (_, __) => const OtpScreen(),
      ),
      GoRoute(
        path: '/home',
        builder: (_, __) => flavor == AppFlavor.rider
            ? const RiderHomeScreen()
            : const DriverHomeScreen(),
      ),
    ],
  );
});

/// Notifies GoRouter when auth state changes so redirects fire automatically.
class _AuthStateListenable extends ChangeNotifier {
  _AuthStateListenable(Ref ref) {
    ref.listen(authNotifierProvider, (_, __) => notifyListeners());
  }
}
