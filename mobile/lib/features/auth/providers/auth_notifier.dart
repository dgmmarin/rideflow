import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../data/auth_repository.dart';
import '../domain/auth_state.dart';

/// Manages the authentication state machine.
///
/// Initial state is derived from persisted storage; callers use [requestOtp],
/// [verifyOtp], and [logout] to drive transitions.
class AuthNotifier extends AsyncNotifier<AuthState> {
  @override
  Future<AuthState> build() async {
    final userId = await ref.read(authRepositoryProvider).currentUserId();
    if (userId != null && userId.isNotEmpty) {
      return Authenticated(userId: userId);
    }
    return const Unauthenticated();
  }

  /// Sends an OTP to [phone] and transitions to [AwaitingOtp].
  Future<void> requestOtp(String phone) async {
    state = const AsyncLoading();
    state = await AsyncValue.guard(() async {
      final challengeId =
          await ref.read(authRepositoryProvider).requestOtp(phone);
      return AwaitingOtp(challengeId: challengeId, phone: phone);
    });
  }

  /// Verifies [code] against the current [AwaitingOtp] challenge.
  Future<void> verifyOtp(String code) async {
    final current = state.valueOrNull;
    if (current is! AwaitingOtp) return;

    state = const AsyncLoading();
    state = await AsyncValue.guard(() async {
      final userId = await ref
          .read(authRepositoryProvider)
          .verifyOtp(current.challengeId, code);
      return Authenticated(userId: userId);
    });
  }

  Future<void> logout() async {
    state = const AsyncLoading();
    await ref.read(authRepositoryProvider).logout();
    state = const AsyncData(Unauthenticated());
  }
}

final authNotifierProvider =
    AsyncNotifierProvider<AuthNotifier, AuthState>(() => AuthNotifier());
