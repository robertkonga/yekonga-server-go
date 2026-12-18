import 'dart:convert';
import 'dart:math';
import 'dart:typed_data';

import 'package:pointycastle/export.dart';

// The labels of the server's session scheme (yekonga/encryption.go).
const _sessionKeyInfo = 'yekonga-e2e-v1';
const _sessionRequestData = 'yekonga-e2e-v1|req';
const _sessionResponseData = 'yekonga-e2e-v1|res';

/// The header that carries the client's public key on a request with no body
/// (session mode), so the server can still encrypt its response.
const yekongaEncryptionKeyHeader = 'X-Yekonga-Encryption-Key';

/// The server's encryption settings (config `endToEndEncryption`).
class YekongaEncryptionConfig {
  const YekongaEncryptionConfig({
    this.enabled = true,
    this.mode = 'legacy',
    this.publicKey,
    this.routes = const {},
    this.key,
    this.iv,
  });

  final bool enabled;

  /// `legacy` (AES-CBC with the server's fixed key and IV) or `session`
  /// (ECDH P-256 + HKDF-SHA256 + AES-256-GCM).
  final String mode;

  /// The server's P-256 public key, base64 (session mode).
  final String? publicKey;

  /// The encrypted routes by HTTP method: regular expressions on the path.
  final Map<String, List<String>> routes;

  /// The AES key and IV, hexadecimal (legacy mode).
  final String? key;
  final String? iv;

  /// The `encryption` object of /yekonga/yekonga.js:
  /// `{enabled, mode, publicKey, routes, key, iv}`.
  factory YekongaEncryptionConfig.fromJson(Map<String, dynamic> json) {
    return YekongaEncryptionConfig(
      enabled: json['enabled'] == true,
      mode: (json['mode'] as String?) ?? 'legacy',
      publicKey: json['publicKey'] as String?,
      routes: _routes(json['routes']),
      key: json['key'] as String?,
      iv: json['iv'] as String?,
    );
  }

  /// The settings in the `config` of /config/data, or null when the server
  /// doesn't encrypt.
  static YekongaEncryptionConfig? fromSystemConfig(Map<String, dynamic>? config) {
    if (config == null || config['endToEndEncryption'] != true) return null;

    return YekongaEncryptionConfig(
      enabled: true,
      mode: (config['endToEndEncryptionMode'] as String?) ?? 'legacy',
      publicKey: config['encryptionPublicKey'] as String?,
      routes: _routes(config['encryptionRoutes']),
      key: config['cryptojsKey'] as String?,
      iv: config['cryptojsIv'] as String?,
    );
  }

  static Map<String, List<String>> _routes(dynamic value) {
    if (value is! Map) return const {};

    return {
      for (final entry in value.entries)
        if (entry.value is List)
          entry.key.toString().toUpperCase(): [
            for (final route in entry.value as List) route.toString(),
          ],
    };
  }
}

class _Keys {
  _Keys({required this.key, this.iv, this.publicKey});

  final Uint8List key;
  final Uint8List? iv; // legacy
  final String? publicKey; // session, base64
}

/// Payload encryption for servers with config `endToEndEncryption`. A request
/// body is sent as `{"encrypted": "<cipher>"}` and the response comes back the
/// same way. The server's `endToEndEncryptionMode` picks the scheme:
///
///  - `legacy`: AES-CBC with the server's fixed key and IV, as CryptoJS
///    clients send it.
///  - `session`: this client makes a P-256 key pair, sends its public key with
///    each request (`key` in the envelope, or the
///    [yekongaEncryptionKeyHeader] when there is no body) and both sides derive
///    an AES-256-GCM key from it.
///
/// The keys are made once and used for every request of this instance.
class YekongaEncryption {
  YekongaEncryption([this._config]);

  YekongaEncryptionConfig? _config;
  _Keys? _keys;

  YekongaEncryptionConfig? get config => _config;

  /// Replaces the settings, and with them the keys.
  set config(YekongaEncryptionConfig? value) {
    _config = value;
    _keys = null;
  }

  bool get enabled => _config?.enabled == true;

  bool get isSession => enabled && _config!.mode == 'session';

  /// Whether the server encrypts a [method] request to [url].
  bool covers(Uri url, String method) {
    if (!enabled) return false;

    final routes = _config!.routes[method.toUpperCase()] ?? const [];
    final path = url.path.isEmpty ? '/' : url.path;

    return routes.any((route) {
      try {
        return RegExp(route).hasMatch(path);
      } on FormatException {
        return false;
      }
    });
  }

  /// The envelope to send in place of [value]. With encryption off it is
  /// [value] itself.
  Future<Object?> encrypt(Object? value) async {
    if (!enabled) return value;

    final keys = _load();
    final data = Uint8List.fromList(utf8.encode(jsonEncode(value)));

    if (!isSession) {
      return {'encrypted': base64.encode(_cbc(true, keys, data))};
    }

    final nonce = _randomBytes(12);
    final cipher = _gcm(true, keys.key, nonce, _sessionRequestData, data);

    return {
      'encrypted': base64.encode([...nonce, ...cipher]),
      'key': keys.publicKey,
    };
  }

  /// The value of a response. A body that isn't an envelope (encryption is
  /// off, or the server refused the request in plain text) is returned as it
  /// is.
  Future<dynamic> decrypt(dynamic body) async {
    if (!enabled || body is! Map || body['encrypted'] is! String) return body;

    final keys = _load();
    final message = base64.decode(body['encrypted'] as String);
    final Uint8List data;

    if (!isSession) {
      data = _cbc(false, keys, message);
    } else {
      if (message.length < 12 + 16) {
        throw const FormatException('Invalid encrypted payload');
      }

      data = _gcm(false, keys.key, Uint8List.sublistView(message, 0, 12),
          _sessionResponseData, Uint8List.sublistView(message, 12));
    }

    return jsonDecode(utf8.decode(data));
  }

  /// Headers for a request with no body (GET, DELETE), so the server can still
  /// encrypt its response.
  Future<Map<String, String>> headers() async {
    if (!isSession) return const {};

    return {yekongaEncryptionKeyHeader: _load().publicKey!};
  }

  _Keys _load() => _keys ??= isSession ? _sessionKeys() : _legacyKeys();

  _Keys _legacyKeys() {
    final key = _fromHex(_config!.key ?? '');
    final iv = _fromHex(_config!.iv ?? '');

    if (![16, 24, 32].contains(key.length)) {
      throw StateError('Yekonga encryption: the key must be 32, 48 or 64 hexadecimal characters');
    }
    if (iv.length != 16) {
      throw StateError('Yekonga encryption: the IV must be 32 hexadecimal characters');
    }

    return _Keys(key: key, iv: iv);
  }

  _Keys _sessionKeys() {
    final publicKey = _config!.publicKey;
    if (publicKey == null || publicKey.isEmpty) {
      throw StateError('Yekonga encryption: the server sent no public key');
    }

    final serverKey = base64.decode(publicKey);
    final domain = ECCurve_secp256r1();
    final serverPoint = domain.curve.decodePoint(serverKey);
    if (serverPoint == null) {
      throw StateError('Yekonga encryption: the server public key is invalid');
    }

    final generator = ECKeyGenerator()
      ..init(ParametersWithRandom(ECKeyGeneratorParameters(domain), _secureRandom()));
    final pair = generator.generateKeyPair();
    final clientKey = (pair.publicKey as ECPublicKey).Q!.getEncoded(false);

    final agreement = ECDHBasicAgreement()..init(pair.privateKey as ECPrivateKey);
    final secret = _bigIntBytes(
        agreement.calculateAgreement(ECPublicKey(serverPoint, domain)), 32);

    // HKDF-SHA256, salted with both public keys, the client's first.
    final key = _hkdfSha256(
      secret,
      Uint8List.fromList([...clientKey, ...serverKey]),
      utf8.encode(_sessionKeyInfo),
      32,
    );

    return _Keys(key: key, publicKey: base64.encode(clientKey));
  }
}

Uint8List _cbc(bool encrypt, _Keys keys, Uint8List input) {
  final cipher = PaddedBlockCipherImpl(PKCS7Padding(), CBCBlockCipher(AESEngine()))
    ..init(
      encrypt,
      PaddedBlockCipherParameters<CipherParameters, CipherParameters?>(
        ParametersWithIV<KeyParameter>(KeyParameter(keys.key), keys.iv!),
        null,
      ),
    );

  return cipher.process(input);
}

Uint8List _gcm(bool encrypt, Uint8List key, Uint8List nonce, String additionalData,
    Uint8List input) {
  final cipher = GCMBlockCipher(AESEngine())
    ..init(
      encrypt,
      AEADParameters(KeyParameter(key), 128, nonce,
          Uint8List.fromList(utf8.encode(additionalData))),
    );

  return cipher.process(input);
}

Uint8List _hmacSha256(Uint8List key, Uint8List data) {
  final mac = HMac(SHA256Digest(), 64)..init(KeyParameter(key));

  return mac.process(data);
}

Uint8List _hkdfSha256(Uint8List secret, Uint8List salt, List<int> info, int length) {
  final pseudoRandomKey = _hmacSha256(salt, secret);
  final out = BytesBuilder(copy: false);
  var block = Uint8List(0);

  for (var counter = 1; out.length < length; counter++) {
    block = _hmacSha256(pseudoRandomKey, Uint8List.fromList([...block, ...info, counter]));
    out.add(block);
  }

  return Uint8List.sublistView(out.takeBytes(), 0, length);
}

Uint8List _bigIntBytes(BigInt value, int length) {
  final out = Uint8List(length);
  final mask = BigInt.from(0xff);
  var rest = value;

  for (var i = length - 1; i >= 0; i--) {
    out[i] = (rest & mask).toInt();
    rest = rest >> 8;
  }

  return out;
}

Uint8List _fromHex(String text) {
  if (text.length.isOdd) return Uint8List(0);

  final out = Uint8List(text.length ~/ 2);
  for (var i = 0; i < out.length; i++) {
    final byte = int.tryParse(text.substring(i * 2, i * 2 + 2), radix: 16);
    if (byte == null) return Uint8List(0);
    out[i] = byte;
  }

  return out;
}

final _random = Random.secure();

Uint8List _randomBytes(int length) =>
    Uint8List.fromList(List.generate(length, (_) => _random.nextInt(256)));

SecureRandom _secureRandom() => FortunaRandom()..seed(KeyParameter(_randomBytes(32)));
