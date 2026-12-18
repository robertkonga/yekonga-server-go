import 'dart:async';
import 'dart:convert';

import 'package:web_socket_channel/web_socket_channel.dart';

import 'socket_connect.dart';

typedef YekongaEventCallback = void Function(dynamic data);
typedef YekongaAckCallback = void Function(dynamic response);

/// The headers sent when the socket connects, read again on every
/// reconnection so a refreshed token is used.
typedef YekongaHeadersBuilder = FutureOr<Map<String, String>> Function();

/// The server's WebSocket (`/yekonga.io`), the Dart counterpart of
/// yekonga.io.js. It has a Socket.IO-like API: namespaces, rooms,
/// acknowledgments, reconnection with exponential backoff and a queue for
/// messages with an acknowledgment sent while disconnected.
///
/// Events: `connect`, `disconnect`, `reconnecting`, `reconnect_failed`,
/// `error`, `id`, and every event the server emits.
///
/// ```dart
/// final socket = YekongaSocket('https://example.com', namespace: '/chat');
///
/// socket
///   ..on('connect', (_) => print('Connected'))
///   ..on('message', (msg) => print('Server: $msg'));
///
/// socket.emit('chat_message', 'Hello!', (ack) => print('Ack: $ack'));
/// socket.join('general');
/// socket.to('general').emit('chat_message', 'Hi room!');
/// ```
class YekongaSocket {
  /// [url] is the server's base URL (http, https, ws or wss). [namespace]
  /// picks the server namespace (`/` by default).
  YekongaSocket(
    this.url, {
    this.namespace = '/',
    this.reconnection = true,
    this.reconnectionAttempts = 10,
    this.reconnectionDelay = const Duration(seconds: 1),
    this.reconnectionDelayMax = const Duration(seconds: 5),
    this.timeout = const Duration(seconds: 10),
    this.heartbeatInterval = const Duration(seconds: 30),
    YekongaHeadersBuilder? headers,
    bool autoConnect = true,
  }) : _headers = headers {
    if (autoConnect) connect();
  }

  final String url;
  final String namespace;
  bool reconnection;
  final int reconnectionAttempts;
  final Duration reconnectionDelay;
  final Duration reconnectionDelayMax;
  final Duration timeout;
  final Duration heartbeatInterval;
  final YekongaHeadersBuilder? _headers;

  WebSocketChannel? _channel;
  final Map<String, List<YekongaEventCallback>> _eventListeners = {};
  final Set<String> _rooms = {};
  final List<_PendingMessage> _pendingMessages = [];
  final Map<String, _PendingAck> _pendingAcks = {};

  int _reconnectAttempts = 0;
  Timer? _reconnectTimer;
  Timer? _heartbeatTimer;
  bool _connecting = false;
  bool _closedByUser = false;
  int _generation = 0;
  int _nextMsgId = 0;

  /// The id the server gave this connection.
  String? id;
  bool connected = false;
  bool get disconnected => !connected;

  /// The WebSocket URL: `<ws|wss>://host<base path>/yekonga.io?ns=<namespace>`.
  Uri get socketUri {
    final base = Uri.parse(url);
    final secure = base.scheme == 'https' || base.scheme == 'wss';
    final path = base.path.endsWith('/') ? base.path.substring(0, base.path.length - 1) : base.path;

    return Uri(
      scheme: secure ? 'wss' : 'ws',
      host: base.host,
      port: base.hasPort ? base.port : null,
      path: '$path/yekonga.io',
      queryParameters: {'ns': namespace.isEmpty ? '/' : namespace},
    );
  }

  Future<void> connect() async {
    if (_connecting || connected) return;
    _connecting = true;
    _closedByUser = false;

    final generation = ++_generation;

    try {
      final headers = await (_headers?.call() ?? const <String, String>{});
      final channel = connectSocket(socketUri, headers);
      _channel = channel;

      channel.stream.listen(
        _onData,
        onDone: () => _onClosed(generation, channel),
        onError: (Object error) => _emitLocal('error', error),
        cancelOnError: false,
      );

      await channel.ready;
      if (generation != _generation) return;

      connected = true;
      _connecting = false;
      _reconnectAttempts = 0;
      _reconnectTimer?.cancel();
      _reconnectTimer = null;

      _flushPendingMessages();
      _rejoinRooms();
      _startHeartbeat();
      _emitLocal('connect');
    } catch (error) {
      if (generation != _generation) return;

      _connecting = false;
      _emitLocal('error', error);
      _reconnectIfAllowed();
    }
  }

  // === Public API ===

  YekongaSocket on(String event, YekongaEventCallback callback) {
    _eventListeners.putIfAbsent(event, () => []).add(callback);
    return this;
  }

  YekongaSocket off(String event, [YekongaEventCallback? callback]) {
    if (callback == null) {
      _eventListeners.remove(event);
    } else {
      _eventListeners[event]?.remove(callback);
    }
    return this;
  }

  YekongaSocket once(String event, YekongaEventCallback callback) {
    void wrapper(dynamic data) {
      off(event, wrapper);
      callback(data);
    }

    return on(event, wrapper);
  }

  /// Sends [event] to the server's handler of that event, or to the other
  /// clients of the namespace when it has none.
  YekongaSocket emit(String event, [dynamic data, YekongaAckCallback? ack]) {
    _send({
      'type': 'emit',
      if (ack != null) 'msgId': _generateMsgId(),
      'data': {'event': event, 'payload': data},
    }, ack);
    return this;
  }

  /// [emit] with an acknowledgment, as a Future. It fails with a
  /// [TimeoutException] when the server doesn't answer within [timeout].
  Future<dynamic> emitWithAck(String event, [dynamic data]) {
    final completer = Completer<dynamic>();
    emit(event, data, (response) {
      if (completer.isCompleted) return;
      if (response is TimeoutException) {
        completer.completeError(response);
      } else {
        completer.complete(response);
      }
    });
    return completer.future;
  }

  /// Fluent room emitter: `socket.to('room').emit(...)`.
  YekongaRoomEmitter to(String room) => YekongaRoomEmitter(this, room);

  /// Sends [event] to the clients in [room].
  YekongaSocket toRoom(String room, String event, [dynamic data, YekongaAckCallback? ack]) {
    _send({
      'type': 'toRoom',
      if (ack != null) 'msgId': _generateMsgId(),
      'data': {'room': room, 'event': event, 'payload': data},
    }, ack);
    return this;
  }

  YekongaSocket join(String room) {
    if (_rooms.add(room)) {
      _send({
        'type': 'join',
        'data': {'room': room},
      });
    }
    return this;
  }

  YekongaSocket leave(String room) {
    if (_rooms.remove(room)) {
      _send({
        'type': 'leave',
        'data': {'room': room},
      });
    }
    return this;
  }

  YekongaSocket createChannel(String channel) {
    _send({
      'type': 'createChannel',
      'data': {'channel': channel},
    });
    return join(channel);
  }

  /// Closes the connection and stops reconnecting. [connect] opens it again.
  YekongaSocket disconnect() {
    _closedByUser = true;
    _reconnectTimer?.cancel();
    _reconnectTimer = null;
    _stopHeartbeat();
    _channel?.sink.close(1001); // going away
    return this;
  }

  /// [disconnect], and forgets the listeners, rooms and queued messages.
  YekongaSocket destroy() {
    disconnect();
    _eventListeners.clear();
    _rooms.clear();
    _pendingMessages.clear();
    for (final pending in _pendingAcks.values) {
      pending.timer.cancel();
    }
    _pendingAcks.clear();
    return this;
  }

  // === Private helpers ===

  void _onData(dynamic raw) {
    try {
      final msg = jsonDecode(raw is String ? raw : utf8.decode(raw as List<int>));
      if (msg is! Map) return;

      // Acknowledgment
      if (msg['type'] == 'ack' && msg['msgId'] != null) {
        final pending = _pendingAcks.remove(msg['msgId']);
        if (pending != null) {
          pending.timer.cancel();
          pending.ack(msg['payload']);
        }
        return;
      }

      if (msg['type'] == 'ping') {
        _send({'type': 'pong'});
        return;
      }

      // The client id from the server
      if (msg['event'] == 'id') {
        id = msg['data']?.toString();
        _emitLocal('id', id);
        return;
      }

      if (msg['event'] is String) {
        _emitLocal(msg['event'] as String, msg['data']);
      }
    } catch (error) {
      _emitLocal('error', error);
    }
  }

  void _onClosed(int generation, WebSocketChannel channel) {
    if (generation != _generation) return;

    final wasConnected = connected;
    connected = false;
    _connecting = false;
    id = null;
    _stopHeartbeat();

    if (wasConnected) {
      _emitLocal('disconnect', {'code': channel.closeCode, 'reason': channel.closeReason});
    }

    _reconnectIfAllowed();
  }

  void _reconnectIfAllowed() {
    if (_closedByUser || !reconnection) return;

    if (_reconnectAttempts < reconnectionAttempts) {
      _scheduleReconnect();
    } else {
      _emitLocal('reconnect_failed');
    }
  }

  void _scheduleReconnect() {
    if (_reconnectTimer != null) return;

    var delay = reconnectionDelay * (1 << _reconnectAttempts.clamp(0, 16));
    if (delay > reconnectionDelayMax) delay = reconnectionDelayMax;

    _reconnectAttempts++;
    _emitLocal('reconnecting', {'attempt': _reconnectAttempts, 'delay': delay.inMilliseconds});

    _reconnectTimer = Timer(delay, () {
      _reconnectTimer = null;
      connect();
    });
  }

  void _rejoinRooms() {
    if (_rooms.isNotEmpty) {
      _send({
        'type': 'rejoinRooms',
        'data': {'rooms': _rooms.toList()},
      });
    }
  }

  void _flushPendingMessages() {
    while (_pendingMessages.isNotEmpty && connected) {
      final pending = _pendingMessages.removeAt(0);
      _send(pending.message, pending.ack);
    }
  }

  void _startHeartbeat() {
    _stopHeartbeat();
    _heartbeatTimer = Timer.periodic(heartbeatInterval, (_) {
      if (connected) _send({'type': 'ping'});
    });
  }

  void _stopHeartbeat() {
    _heartbeatTimer?.cancel();
    _heartbeatTimer = null;
  }

  void _emitLocal(String event, [dynamic data]) {
    for (final callback in List.of(_eventListeners[event] ?? const <YekongaEventCallback>[])) {
      callback(data);
    }
  }

  String _generateMsgId() => 'c_${DateTime.now().millisecondsSinceEpoch}_${_nextMsgId++}';

  void _send(Map<String, dynamic> message, [YekongaAckCallback? ack]) {
    final channel = _channel;

    if (!connected || channel == null || channel.closeCode != null) {
      // Messages with an acknowledgment wait for the connection; joins are
      // sent again on connect.
      if (ack != null || message['msgId'] != null) {
        _pendingMessages.add(_PendingMessage(message, ack));
      }
      return;
    }

    final msgId = message['msgId'];
    if (msgId is String && ack != null) {
      final timer = Timer(timeout, () {
        if (_pendingAcks.remove(msgId) != null) {
          ack(TimeoutException('Acknowledgment timeout', timeout));
        }
      });

      _pendingAcks[msgId] = _PendingAck(ack, timer);
    }

    try {
      channel.sink.add(jsonEncode(message));
    } catch (error) {
      _pendingAcks.remove(msgId)?.timer.cancel();
      if (ack != null || msgId != null) {
        _pendingMessages.add(_PendingMessage(message, ack));
      }
    }
  }
}

/// `socket.to('room').emit(...)`.
class YekongaRoomEmitter {
  YekongaRoomEmitter(this.socket, this.room);

  final YekongaSocket socket;
  final String room;

  YekongaRoomEmitter emit(String event, [dynamic data, YekongaAckCallback? ack]) {
    socket.toRoom(room, event, data, ack);
    return this;
  }
}

class _PendingMessage {
  _PendingMessage(this.message, this.ack);

  final Map<String, dynamic> message;
  final YekongaAckCallback? ack;
}

class _PendingAck {
  _PendingAck(this.ack, this.timer);

  final YekongaAckCallback ack;
  final Timer timer;
}
