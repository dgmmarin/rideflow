/// Authentication state — sealed union across all phases.
sealed class AuthState {
  const AuthState();
}

/// No session — show login screen.
final class Unauthenticated extends AuthState {
  const Unauthenticated();
}

/// OTP sent, waiting for code entry.
final class AwaitingOtp extends AuthState {
  const AwaitingOtp({required this.challengeId, required this.phone});

  final String challengeId;
  final String phone;
}

/// Fully authenticated with a valid access token.
final class Authenticated extends AuthState {
  const Authenticated({required this.userId});

  final String userId;
}
