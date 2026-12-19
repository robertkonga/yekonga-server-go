import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

import 'encryption.dart';
import 'token_store.dart';

/// The outcome of a request: the HTTP status, the response's `data` (or the
/// whole body when it has none) and its errors.
///
/// A request that never reached the server answers status 502.
class YekongaResponse {
  const YekongaResponse(this.status, this.data, [this.errors = const []]);

  final int status;
  final dynamic data;
  final List<Map<String, dynamic>> errors;

  bool get ok => status >= 200 && status < 300 && errors.isEmpty;

  /// The first error's message, or null.
  String? get message => errors.isEmpty ? null : errors.first['message']?.toString();

  @override
  String toString() => 'YekongaResponse($status, $data, $errors)';
}

/// The HTTP side of the SDK, the Dart counterpart of the JS SDK's `$ajaxGet`,
/// `$ajaxPost`, `$ajaxRequest`, `$ajaxUpload`, `$ajaxGraphql` and
/// `$refreshAccessToken`.
///
/// URLs resolve against [baseUrl] as a browser resolves them against its
/// page: `https://…` is used as it is, `/auth/refresh` is on the server's
/// origin, and `graphql` is under the base URL's path.
///
/// The access token is sent as `Authorization: Bearer …`. A request answered
/// 401 refreshes the tokens once, with the refresh token in
/// `X-Refresh-Token`, and is sent again. With the server's
/// `endToEndEncryption` on, a request to one of its encrypted routes (GraphQL,
/// REST API) is sent as `{"encrypted": …}` and its response is decrypted.
class YekongaClient {
  YekongaClient({
    required String baseUrl,
    this.apiRoute = 'graphql',
    this.authRoute,
    this.authBase = '/auth',
    this.moduleName,
    YekongaTokenStore? tokenStore,
    http.Client? httpClient,
    YekongaEncryption? encryption,
    Map<String, String>? headers,
    this.onSessionExpired,
  })  : baseUri = Uri.parse(baseUrl.endsWith('/') ? baseUrl : '$baseUrl/'),
        tokenStore = tokenStore ?? YekongaMemoryTokenStore(),
        encryption = encryption ?? YekongaEncryption(),
        defaultHeaders = {...?headers},
        _http = httpClient ?? http.Client();

  /// A client with the server's settings already read ([loadConfig]).
  static Future<YekongaClient> connect(
    String baseUrl, {
    String? moduleName,
    String authBase = '/auth',
    YekongaTokenStore? tokenStore,
    http.Client? httpClient,
    Map<String, String>? headers,
    void Function()? onSessionExpired,
  }) async {
    final client = YekongaClient(
      baseUrl: baseUrl,
      moduleName: moduleName,
      authBase: authBase,
      tokenStore: tokenStore,
      httpClient: httpClient,
      headers: headers,
      onSessionExpired: onSessionExpired,
    );
    await client.loadConfig();

    return client;
  }

  static const accessTokenKey = 'accessToken';
  static const refreshTokenKey = 'refreshToken';

  /// The server's base URL, ending in "/".
  final Uri baseUri;

  /// The GraphQL route ([loadConfig] sets it from the server).
  String apiRoute;

  /// The authentication GraphQL route (login, OTP, …), from [loadConfig].
  String? authRoute;

  /// Where the refresh route is: `<authBase>/refresh/<moduleName>`.
  String authBase;

  /// The module the tokens are refreshed for.
  String? moduleName;

  final YekongaTokenStore tokenStore;
  YekongaEncryption encryption;

  /// Sent with every request.
  final Map<String, String> defaultHeaders;

  /// Called when the tokens could not be refreshed: the user must sign in
  /// again.
  void Function()? onSessionExpired;

  /// The `config` of /config/data, once [loadConfig] has read it.
  Map<String, dynamic>? systemConfig;

  final http.Client _http;
  Future<bool>? _refreshing;

  /// The outcome of the last token refresh.
  bool lastRefreshStatus = false;

  /// The base URL without its trailing "/".
  String get baseUrl => baseUri.toString().replaceFirst(RegExp(r'/$'), '');

  Uri resolve(String url) => baseUri.resolve(url);

  /// Reads the server's settings from /config/data: the GraphQL routes and the
  /// encryption (what the browser gets from /yekonga/yekonga.js). Returns the
  /// whole answer: `config`, `profileConfig`, `systemLanguages`, …
  Future<Map<String, dynamic>?> loadConfig() async {
    final response = await _http.get(
      resolve('config/data'),
      headers: {'Accept': 'application/json', ...defaultHeaders},
    );

    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw http.ClientException(
          'Yekonga: /config/data answered ${response.statusCode}', resolve('config/data'));
    }
 
    final body = jsonDecode(response.body);
    if (body is! Map<String, dynamic>) return null;

    final config = body['config'];
    if (config is Map<String, dynamic>) {
      systemConfig = config;

      final api = config['apiRoute'];
      if (api is String && api.isNotEmpty) apiRoute = api;

      final auth = config['authRoute'];
      if (auth is String && auth.isNotEmpty) authRoute = auth;

      encryption.config = YekongaEncryptionConfig.fromSystemConfig(config);
    }

    return body;
  }

  // === Tokens ===

  Future<String?> get accessToken async => await tokenStore.read(accessTokenKey);

  Future<String?> get refreshToken async => await tokenStore.read(refreshTokenKey);

  /// Stores the tokens of a sign-in (a login or OTP answer's `accessToken` and
  /// `refreshToken`). A value the server sent as "Cookie is set" is skipped.
  Future<void> setTokens({String? accessToken, String? refreshToken}) async {
    if (_isToken(accessToken)) await tokenStore.write(accessTokenKey, accessToken);
    if (_isToken(refreshToken)) await tokenStore.write(refreshTokenKey, refreshToken);
  }

  /// Stores the tokens found in a sign-in answer, at its top level or one
  /// level down (`{login: {accessToken, refreshToken}}`). Returns whether it
  /// found any.
  Future<bool> setTokensFrom(dynamic data) async {
    final maps = [
      if (data is Map) data,
      if (data is Map) ...data.values.whereType<Map>(),
    ];

    for (final map in maps) {
      final access = map['accessToken'] ?? map['access_token'];
      final refresh = map['refreshToken'] ?? map['refresh_token'];

      if (_isToken(access) || _isToken(refresh)) {
        await setTokens(
          accessToken: access is String ? access : null,
          refreshToken: refresh is String ? refresh : null,
        );
        return true;
      }
    }

    return false;
  }

  Future<void> clearTokens() async {
    await tokenStore.write(accessTokenKey, null);
    await tokenStore.write(refreshTokenKey, null);
  }

  /// The headers that sign a request in: `Authorization: Bearer <access token>`.
  Future<Map<String, String>> authHeaders() async {
    final token = await accessToken;

    return {if (token != null && token.isNotEmpty) 'Authorization': 'Bearer $token'};
  }

  // === Requests ===

  /// `$ajaxGet`.
  Future<YekongaResponse> get(String? url, {Map<String, String>? headers}) =>
      request(url, method: 'GET', headers: headers);

  /// `$ajaxPost`. [body] is sent as JSON (a String is sent as it is).
  Future<YekongaResponse> post(String? url, Object? body, {Map<String, String>? headers}) =>
      request(url, method: 'POST', body: body, headers: headers);

  Future<YekongaResponse> put(String? url, Object? body, {Map<String, String>? headers}) =>
      request(url, method: 'PUT', body: body, headers: headers);

  Future<YekongaResponse> patch(String? url, Object? body, {Map<String, String>? headers}) =>
      request(url, method: 'PATCH', body: body, headers: headers);

  Future<YekongaResponse> delete(String? url, {Object? body, Map<String, String>? headers}) =>
      request(url, method: 'DELETE', body: body, headers: headers);

  /// `$ajaxGraphql`: [query] with [variables] to the GraphQL route, or to
  /// [url]. Use `url: client.authRoute` for the authentication schema.
  Future<YekongaResponse> graphql(
    String query, {
    Map<String, dynamic>? variables,
    String? operationName,
    String? url,
  }) =>
      request(url ?? apiRoute, body: {
        'query': query,
        'variables': variables ?? const <String, dynamic>{},
        if (operationName != null) 'operationName': operationName,
      });

  /// `$ajaxRequest` / `processRequestWithToken`: one request to [url] (the
  /// GraphQL route when null).
  Future<YekongaResponse> request(
    String? url, {
    String method = 'POST',
    Object? body,
    Map<String, String>? headers,
    bool retry = true,
    YekongaEncryption? encryption,
  }) async {
    final crypto = encryption ?? this.encryption;

    try {
      await _refreshDone();

      final uri = resolve(url ?? apiRoute);
      final encrypted = crypto.covers(uri, method);
      final requestHeaders = <String, String>{
        'Content-Type': 'application/json',
        'Accept': 'application/json',
        ...await authHeaders(),
        ...defaultHeaders,
        ...?headers,
      };

      // The key the server encrypts the response with (session mode).
      if (encrypted) requestHeaders.addAll(await crypto.headers());

      final request = http.Request(method.toUpperCase(), uri)..headers.addAll(requestHeaders);

      if (body != null) {
        final text = body is String ? body : jsonEncode(body);
        request.body = encrypted ? await _encryptBody(crypto, text) : text;
      }

      final response = await http.Response.fromStream(await _http.send(request));

      if (response.statusCode == 401 && retry && await refreshAccessToken()) {
        return await this.request(url,
            method: method, body: body, headers: headers, retry: false, encryption: encryption);
      }

      // A response that isn't an envelope (another route, or the server
      // refused the request) comes back from decrypt as it is.
      return _result(response.statusCode, await crypto.decrypt(_decode(response.body)));
    } catch (error) {
      return YekongaResponse(502, null, [
        {'message': error.toString()},
      ]);
    }
  }

  /// `$ajaxUpload`: [files] and [fields] as multipart/form-data to [url]
  /// (default `upload`). [onProgress] is told how many bytes are sent.
  ///
  /// Without files, [body] is sent as JSON, encrypted on an encrypted route.
  /// A multipart upload is sent once: a 401 refreshes the tokens for the next
  /// one but the upload isn't repeated.
  Future<YekongaResponse> upload(
    String? url, {
    List<http.MultipartFile> files = const [],
    Map<String, String> fields = const {},
    Object? body,
    Map<String, String>? headers,
    void Function(int sent, int total)? onProgress,
  }) async {
    if (files.isEmpty && fields.isEmpty) {
      return request(url ?? 'upload', body: body, headers: headers);
    }

    try {
      await _refreshDone();

      final uri = resolve(url ?? 'upload');
      final multipart = http.MultipartRequest('POST', uri)
        ..fields.addAll(fields)
        ..files.addAll(files)
        ..headers.addAll({
          'Accept': 'application/json',
          ...await authHeaders(),
          ...defaultHeaders,
          ...?headers,
        });

      final total = multipart.contentLength;
      final stream = multipart.finalize(); // sets the multipart content type
      final request = http.StreamedRequest('POST', uri)
        ..headers.addAll(multipart.headers)
        ..contentLength = total;

      var sent = 0;
      stream.listen(
        (chunk) {
          sent += chunk.length;
          request.sink.add(chunk);
          onProgress?.call(sent, total);
        },
        onDone: request.sink.close,
        onError: request.sink.addError,
        cancelOnError: true,
      );

      final response = await http.Response.fromStream(await _http.send(request));
      if (response.statusCode == 401) await refreshAccessToken();

      return _result(response.statusCode, _decode(response.body));
    } catch (error) {
      return YekongaResponse(502, null, [
        {'message': error.toString()},
      ]);
    }
  }

  /// `$refreshAccessToken`: new tokens from `<authBase>/refresh/<moduleName>`
  /// (or [url]). Concurrent calls share one refresh, and requests wait for it.
  /// Returns whether the session is still valid.
  Future<bool> refreshAccessToken({String? moduleName, String? url}) {
    return _refreshing ??= _refresh(moduleName ?? this.moduleName, url).whenComplete(() {
      _refreshing = null;
    });
  }

  Future<bool> _refresh(String? moduleName, String? url) async {
    final module = (moduleName != null && moduleName.isNotEmpty) ? '/$moduleName' : '';
    final path = url ?? '${authBase.replaceFirst(RegExp(r'/$'), '')}/refresh$module';
    final token = await refreshToken;

    try {
      final response = await _http.get(resolve(path), headers: {
        'Accept': 'application/json',
        ...defaultHeaders,
        if (token != null && token.isNotEmpty) 'X-Refresh-Token': token,
      });

      lastRefreshStatus = response.statusCode >= 200 && response.statusCode < 300;
      if (lastRefreshStatus) await setTokensFrom(_decode(response.body));
    } catch (_) {
      lastRefreshStatus = false;
    }

    if (!lastRefreshStatus) onSessionExpired?.call();

    return lastRefreshStatus;
  }

  /// Closes the underlying HTTP client.
  void close() => _http.close();

  Future<void> _refreshDone() async {
    final running = _refreshing;
    if (running != null) await running;
  }

  /// The envelope, as text, for a JSON body. A body that isn't JSON is sent as
  /// it is.
  static Future<String> _encryptBody(YekongaEncryption encryption, String body) async {
    final Object? value;
    try {
      value = jsonDecode(body);
    } on FormatException {
      return body;
    }

    return jsonEncode(await encryption.encrypt(value));
  }

  static dynamic _decode(String body) {
    if (body.isEmpty) return null;

    try {
      return jsonDecode(body);
    } on FormatException {
      return body;
    }
  }

  static YekongaResponse _result(int status, dynamic data) {
    if (data is Map) {
      final errors = data['errors'];
      if (errors is List && errors.isNotEmpty) {
        return YekongaResponse(status, data['data'], _errors(errors));
      }
      if (errors is Map) {
        return YekongaResponse(status, data['data'], _errors([errors]));
      }

      // A refused request answers {"status": …, "error": "…"}.
      final error = data['error'];
      if (status >= 400 && error is String && error.isNotEmpty) {
        return YekongaResponse(status, data, [
          {'message': error},
        ]);
      }

      return YekongaResponse(status, data['data'] ?? data);
    }

    if (status >= 400) {
      return YekongaResponse(status, data, [
        {'message': data?.toString() ?? 'HTTP $status'},
      ]);
    }

    return YekongaResponse(status, data);
  }

  static List<Map<String, dynamic>> _errors(List errors) => [
        for (final error in errors)
          error is Map ? Map<String, dynamic>.from(error) : {'message': error.toString()},
      ];

  static bool _isToken(Object? value) =>
      value is String && value.isNotEmpty && value != 'Cookie is set';
}
