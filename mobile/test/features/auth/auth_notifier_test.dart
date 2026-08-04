import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mocktail/mocktail.dart';

import 'package:rideflow/features/auth/data/auth_repository.dart';
import 'package:rideflow/features/auth/domain/auth_state.dart';
import 'package:rideflow/features/auth/providers/auth_notifier.dart';

// ── fakes ────────────────────────────────────────────────────────────────────

class _FakeAuthRepository extends Mock implements AuthRepository {}

// ── helpers ───────────────────────────────────────────────────────────────────

ProviderContainer _makeContainer({required AuthRepository repo}) {
  return ProviderContainer(
    overrides: [
      authRepositoryProvider.overrideWithValue(repo),
    ],
  );
}

// ── tests ─────────────────────────────────────────────────────────────────────

void main() {
  late _FakeAuthRepository repo;

  setUp(() {
    repo = _FakeAuthRepository();
  });

  group('AuthNotifier initial state', () {
    test('is Unauthenticated when no stored user id', () async {
      when(() => repo.currentUserId()).thenAnswer((_) async => null);
      final container = _makeContainer(repo: repo);
      addTearDown(container.dispose);

      final state = await container.read(authNotifierProvider.future);
      expect(state, isA<Unauthenticated>());
    });

    test('is Authenticated when stored user id exists', () async {
      when(() => repo.currentUserId()).thenAnswer((_) async => 'user-42');
      final container = _makeContainer(repo: repo);
      addTearDown(container.dispose);

      final state = await container.read(authNotifierProvider.future);
      expect(state, isA<Authenticated>());
      expect((state as Authenticated).userId, 'user-42');
    });
  });

  group('requestOtp', () {
    test('transitions to AwaitingOtp on success', () async {
      when(() => repo.currentUserId()).thenAnswer((_) async => null);
      when(() => repo.requestOtp('+15550001111'))
          .thenAnswer((_) async => 'chal-123');

      final container = _makeContainer(repo: repo);
      addTearDown(container.dispose);
      await container.read(authNotifierProvider.future); // let build finish

      await container
          .read(authNotifierProvider.notifier)
          .requestOtp('+15550001111');
      final state = container.read(authNotifierProvider).value;

      expect(state, isA<AwaitingOtp>());
      expect((state as AwaitingOtp).challengeId, 'chal-123');
      expect(state.phone, '+15550001111');
    });

    test('transitions to AsyncError on API failure', () async {
      when(() => repo.currentUserId()).thenAnswer((_) async => null);
      when(() => repo.requestOtp(any()))
          .thenThrow(Exception('network error'));

      final container = _makeContainer(repo: repo);
      addTearDown(container.dispose);
      await container.read(authNotifierProvider.future);

      await container
          .read(authNotifierProvider.notifier)
          .requestOtp('+15550001111');

      expect(container.read(authNotifierProvider).hasError, isTrue);
    });
  });

  group('verifyOtp', () {
    test('transitions to Authenticated on correct code', () async {
      when(() => repo.currentUserId()).thenAnswer((_) async => null);
      when(() => repo.requestOtp(any()))
          .thenAnswer((_) async => 'chal-456');
      when(() => repo.verifyOtp('chal-456', '123456'))
          .thenAnswer((_) async => 'user-99');

      final container = _makeContainer(repo: repo);
      addTearDown(container.dispose);
      await container.read(authNotifierProvider.future);

      // Move to AwaitingOtp first.
      await container.read(authNotifierProvider.notifier).requestOtp('+1555');
      await container
          .read(authNotifierProvider.notifier)
          .verifyOtp('123456');

      final state = container.read(authNotifierProvider).value;
      expect(state, isA<Authenticated>());
      expect((state as Authenticated).userId, 'user-99');
    });

    test('does nothing when not in AwaitingOtp state', () async {
      when(() => repo.currentUserId()).thenAnswer((_) async => null);

      final container = _makeContainer(repo: repo);
      addTearDown(container.dispose);
      await container.read(authNotifierProvider.future);

      // State is Unauthenticated — verifyOtp should be a no-op.
      await container.read(authNotifierProvider.notifier).verifyOtp('999999');
      verifyNever(() => repo.verifyOtp(any(), any()));
    });
  });

  group('logout', () {
    test('returns to Unauthenticated and calls repo.logout', () async {
      when(() => repo.currentUserId()).thenAnswer((_) async => 'user-1');
      when(() => repo.logout()).thenAnswer((_) async {});

      final container = _makeContainer(repo: repo);
      addTearDown(container.dispose);
      await container.read(authNotifierProvider.future);

      await container.read(authNotifierProvider.notifier).logout();

      final state = container.read(authNotifierProvider).value;
      expect(state, isA<Unauthenticated>());
      verify(() => repo.logout()).called(1);
    });
  });
}
