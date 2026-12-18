import 'dart:async';
import 'dart:math';

import 'client.dart';
import 'encryption.dart';
import 'socket.dart';
import 'token_store.dart';

typedef YekongaCallback = void Function(YekongaResponse response);

class _Listener {
  _Listener(this.model, this.query, this.callback, this.id);

  final Object? model; // a model name, or a list of them
  String query;
  final YekongaCallback callback;
  final Object? id; // a record id: only its changes refresh the query
  bool loading = false;
}

/// An application's connection to the server: GraphQL over HTTP or the
/// socket, live queries that run again when the server reports a change to
/// their models, and custom socket namespaces. The Dart counterpart of the JS
/// SDK's `YekongaCloudFunction`.
///
/// ```dart
/// final app = await YekongaServer.config('https://example.com');
///
/// final result = await app.fetch('{ products { id name } }');
///
/// app.live('Product', '{ products { id name } }', (response) {
///   print(response.data);
/// }, 'products');
/// ```
class YekongaCloudFunction {
  YekongaCloudFunction(
    this.client, {
    YekongaEncryption? encryption,
    this.userId,
    bool connectSocket = true,
  }) : _ownEncryption = encryption {
    if (connectSocket) _setSocketListeners();
  }

  final YekongaClient client;
  final YekongaEncryption? _ownEncryption;

  /// Sent with `subscribe` so the server puts this socket in the user's room.
  String? userId;

  /// The root namespace (`/`): GraphQL requests and database changes.
  YekongaSocket? socket;

  /// The `/system` namespace.
  YekongaSocket? socketSystem;

  final Map<String, YekongaSocket> customSockets = {};
  final Map<String, _Listener> _listeners = {};

  /// This client's id: its device room on the server.
  final String socketId = _uuid();

  /// The `encryption` option, or the client's (the server's settings).
  YekongaEncryption get encryption => _ownEncryption ?? client.encryption;

  String get url => client.baseUrl;

  // === Live queries ===

  /// Runs [query] over the socket now and every time the server reports a
  /// change to [model] (a model name or a list of them), or with [id] to that
  /// record only. [name] identifies the listener.
  void live(Object model, String query, YekongaCallback callback, String name, {Object? id}) {
    _listeners[name] = _Listener(model, query, callback, id);
    graphql(query, name: name, isSocket: true);
  }

  /// Replaces the query of the listener [name] and runs it.
  void liveUpdate(String query, String name) {
    final listener = _listeners[name];  
    if (listener == null) return;

    listener.query = query;
    graphql(query, name: name, isSocket: true);
  }

  void liveRemove(String name) => _listeners.remove(name);

  // === GraphQL ===

  Future<YekongaResponse> fetch(String query, [YekongaCallback? callback]) =>
      graphql(query, callback: callback);

  /// Runs [query]: over HTTP, or over the socket with [isSocket] (its answer
  /// goes to the listener [name]). [data] is sent as the `input` variable.
  Future<YekongaResponse> graphql(
    String query, {
    YekongaCallback? callback,
    String? name,
    bool isSocket = false,
    Object? data,
    Map<String, dynamic>? variables,
  }) async {
    final listener = name == null ? null : _listeners[name];
    if (listener != null && listener.loading) {
      return const YekongaResponse(102, null);
    }
    listener?.loading = true;

    final body = {
      'query': query,
      'variables': variables ?? (data != null ? {'input': data} : null),
      'operationName': null,
    };

    if (isSocket) {
      return _graphqlSocket(name, body);
    }

    final response = await client.request(client.apiRoute, body: body, encryption: encryption);
    listener?.loading = false;
    callback?.call(response);

    return response;
  }

  Future<YekongaResponse> _graphqlSocket(String? name, Map<String, dynamic> body) async {
    final socket = this.socket;
    final listener = name == null ? null : _listeners[name];

    if (socket == null) {
      listener?.loading = false;
      return const YekongaResponse(503, null, [
        {'message': 'The socket is not connected'},
      ]);
    }

    try {
      // With endToEndEncryption the body goes as {encrypted: "<cipher>"}.
      final envelope = await encryption.encrypt(body);

      if (!socket.connected) {
        // Sent by _refreshListeners when the socket connects.
        listener?.loading = false;
        return const YekongaResponse(202, null);
      }

      socket.emit('graphql-request', {
        'room': socketId,
        'listener': name,
        'body': envelope,
      });
    } catch (error) {
      listener?.loading = false;
      return YekongaResponse(500, null, [
        {'message': error.toString()},
      ]);
    }

    return const YekongaResponse(202, null);
  }

  // === Sockets ===

  /// Opens a socket on the server namespace [namespace] (once).
  YekongaSocket setChannel(String namespace) {
    return customSockets[namespace] ??= YekongaSocket(
      url,
      namespace: namespace.startsWith('/') ? namespace : '/$namespace',
      headers: client.authHeaders,
    );
  }

  YekongaSocket setSocket(String namespace) => setChannel(namespace);

  YekongaSocket? of(String namespace) => customSockets[namespace];

  /// Closes the sockets.
  void dispose() {
    socket?.destroy();
    socketSystem?.destroy();
    for (final custom in customSockets.values) {
      custom.destroy();
    }
    customSockets.clear();
    socket = null;
    socketSystem = null;
  }

  void _setSocketListeners() {
    final socket = YekongaSocket(url, namespace: '/', headers: client.authHeaders);
    this.socket = socket;
    socketSystem = YekongaSocket(url, namespace: '/system', headers: client.authHeaders);

    socket.on('connect', (_) {
      socket.emit('subscribe', {
        'deviceId': socketId,
        if (userId != null) 'userId': userId,
      });
      _refreshListeners();
    });

    socket.on('graphql-response', (message) async {
      if (message is! Map) return;

      final listener = _listeners[message['listener']];
      if (listener == null) return;

      try {
        final body = await encryption.decrypt(message['body']);
        listener.callback(_socketResult(body));
      } catch (error) {
        listener.callback(YekongaResponse(500, null, [
          {'message': error.toString()},
        ]));
      } finally {
        listener.loading = false;
      }
    });

    socket.on('database', (message) {
      if (message is! Map) return;
      _refreshListeners(model: message['model'], id: message['id']);
    });
  }

  void _refreshListeners({Object? model, Object? id}) {
    for (final entry in _listeners.entries.toList()) {
      final listener = entry.value;

      if (model == null) {
        graphql(listener.query, name: entry.key, isSocket: true);
        continue;
      }
      if (listener.loading) continue;

      final bool matches;
      if (listener.id != null && id != null) {
        matches = id is List ? id.contains(listener.id) : id == listener.id;
      } else {
        final models = listener.model;
        matches = models is List ? models.contains(model) : models == model;
      }

      if (matches) graphql(listener.query, name: entry.key, isSocket: true);
    }
  }

  static YekongaResponse _socketResult(dynamic body) {
    if (body is Map) {
      final errors = body['errors'];
      return YekongaResponse(
        200,
        body['data'],
        errors is List
            ? [
                for (final error in errors)
                  error is Map ? Map<String, dynamic>.from(error) : {'message': error.toString()},
              ]
            : const [],
      );
    }

    return YekongaResponse(200, body);
  }

  static String _uuid() {
    final random = Random.secure();
    final bytes = List<int>.generate(16, (_) => random.nextInt(256));
    bytes[6] = (bytes[6] & 0x0f) | 0x40;
    bytes[8] = (bytes[8] & 0x3f) | 0x80;

    final hex = bytes.map((b) => b.toRadixString(16).padLeft(2, '0')).join();

    return '${hex.substring(0, 8)}-${hex.substring(8, 12)}-${hex.substring(12, 16)}-'
        '${hex.substring(16, 20)}-${hex.substring(20)}';
  }
}

/// The applications of this process, by name: the Dart counterpart of the JS
/// SDK's `YekongaServer.Config` and `YekongaServer.app`.
class YekongaServer {
  YekongaServer._();

  static final Map<String, YekongaCloudFunction> applications = {};

  /// The application [name], or the default one.
  static YekongaCloudFunction? app([String name = 'default']) => applications[name];

  /// Connects to the server at [baseUrl] (reading its settings from
  /// /config/data) and registers the application as [name].
  static Future<YekongaCloudFunction> config(
    String baseUrl, {
    String name = 'default',
    String? moduleName,
    String authBase = '/auth',
    YekongaTokenStore? tokenStore,
    Map<String, String>? headers,
    YekongaEncryption? encryption,
    String? userId,
    bool connectSocket = true,
    void Function()? onSessionExpired,
  }) async {
    if (name != 'default' && applications.containsKey(name)) {
      throw StateError('The app name "$name" is already taken');
    }

    final client = await YekongaClient.connect(
      baseUrl,
      moduleName: moduleName,
      authBase: authBase,
      tokenStore: tokenStore,
      headers: headers,
      onSessionExpired: onSessionExpired,
    );

    applications[name]?.dispose();

    return applications[name] = YekongaCloudFunction(
      client,
      encryption: encryption,
      userId: userId,
      connectSocket: connectSocket,
    );
  }
}
