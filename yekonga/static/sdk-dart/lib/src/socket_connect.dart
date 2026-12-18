// Opens the WebSocket. On the Dart VM and Flutter (dart:io) the headers are
// sent with the upgrade request; a browser can't set them and sends its
// cookies instead.
export 'socket_connect_web.dart' if (dart.library.io) 'socket_connect_io.dart';
