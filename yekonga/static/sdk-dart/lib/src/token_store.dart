import 'dart:async';

/// Where a [YekongaClient] keeps the access and refresh tokens.
///
/// The default, [YekongaMemoryTokenStore], forgets them when the app stops.
/// To keep a session across launches, implement this over persistent storage
/// (for example flutter_secure_storage or shared_preferences).
abstract class YekongaTokenStore {
  FutureOr<String?> read(String key);

  /// Stores [value] under [key]; null removes it.
  FutureOr<void> write(String key, String? value);
}

/// Keeps the tokens in memory.
class YekongaMemoryTokenStore implements YekongaTokenStore {
  final Map<String, String> _values = {};

  @override
  String? read(String key) => _values[key];

  @override
  void write(String key, String? value) {
    if (value == null) {
      _values.remove(key);
    } else {
      _values[key] = value;
    }
  }
}
