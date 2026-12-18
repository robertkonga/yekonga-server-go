/// Dart and Flutter client for yekonga-server-go.
///
/// - [YekongaClient]: GraphQL, REST and uploads over HTTP, with token refresh
///   and the server's end-to-end encryption.
/// - [YekongaCloudFunction]: GraphQL over the socket, live queries and custom
///   socket namespaces; [YekongaServer] keeps them by name.
/// - [YekongaSocket]: the server's WebSocket (`/yekonga.io`).
/// - [YekongaEncryption]: the `legacy` and `session` payload encryption.
library;

export 'src/client.dart';
export 'src/cloud_function.dart';
export 'src/encryption.dart';
export 'src/socket.dart';
export 'src/token_store.dart';
