# yekonga (Dart / Flutter)

The Dart counterpart of the JS SDK served at `/yekonga/yekonga.js`, for apps
talking to a yekonga-server-go server.

| JS SDK | Dart |
|---|---|
| `YekongaServer.Config(name, options)`, `YekongaServer.app(name)` | `YekongaServer.config(baseUrl, name: …)`, `YekongaServer.app(name)` |
| `YekongaCloudFunction`: `fetch`, `graphql`, `live`, `liveUpdate`, `liveRemove`, `setChannel`, `setSocket`, `of` | `YekongaCloudFunction`, same methods |
| `$ajaxGet`, `$ajaxPost`, `$ajaxRequest`, `$ajaxUpload`, `$ajaxGraphql` | `YekongaClient.get`, `post`, `request`, `upload`, `graphql` (plus `put`, `patch`, `delete`) |
| `$refreshAccessToken` | `YekongaClient.refreshAccessToken` (automatic on a 401) |
| `YekongaEncryption` (`legacy`, `session`) | `YekongaEncryption`, same schemes |
| `YekongaSocket` (yekonga.io.js) | `YekongaSocket` |

There is no WebRTC part (the JS `webRTC()`): use flutter_webrtc over a
`YekongaSocket` channel for that.

## Install

```yaml
dependencies:
  yekonga:
    git:
      url: https://github.com/robertkonga/yekonga-server-go
      path: yekonga/static/sdk-dart
```

or with `path:` to a local checkout.

## Use

```dart
import 'package:yekonga/yekonga.dart';

final app = await YekongaServer.config(
  'https://api.example.com',
  tokenStore: MySecureTokenStore(), // see "Tokens"
  onSessionExpired: () => goToLogin(),
);
final client = app.client;

// Sign in on the authentication schema and keep the tokens.
final login = await client.graphql(
  r'mutation($input: LoginInput) { login(input: $input) { accessToken refreshToken } }',
  variables: {'input': {'username': 'alice@example.com', 'usernameType': 'email', 'password': '…'}},
  url: client.authRoute,
);
await client.setTokensFrom(login.data);

// A query over HTTP.
final products = await app.fetch('{ products { id name } }');
if (products.ok) print(products.data['products']);

// A live query: answered over the socket now, and again whenever the server
// reports a change to the Product model.
app.live('Product', '{ products { id name } }', (response) {
  print(response.data);
}, 'products');

// REST and uploads.
await client.get('api/products');
await client.upload('upload',
    files: [await http.MultipartFile.fromPath('file', path)],
    onProgress: (sent, total) => print('$sent / $total'));

// A custom socket namespace.
final chat = app.setChannel('chat');
chat.on('message', print);
chat.to('room-1').emit('message', 'Hello');
```

`YekongaServer.config` reads `/config/data` for the GraphQL routes and the
encryption settings. Use `YekongaClient(baseUrl: …)` and `loadConfig()` for
an HTTP client without sockets.

Every request answers a `YekongaResponse`: `status`, `data` (the GraphQL
`data`, or the body), `errors`, and `ok`. A request that never reached the
server answers status 502.

## URLs

Paths resolve against the base URL as a browser resolves them against its
page: `graphql` is under the base URL's path, `/auth/refresh` is on its origin
and `https://…` is used as it is.

## Tokens

The access token goes out as `Authorization: Bearer …`, on HTTP requests and
on the socket's connection. A request answered 401 calls
`<authBase>/refresh/<moduleName>` once, with the refresh token in
`X-Refresh-Token`, stores the new tokens and sends the request again (a
multipart upload is not sent again). If the refresh fails, `onSessionExpired`
is called.

The default `YekongaMemoryTokenStore` forgets the tokens when the app stops.
Implement `YekongaTokenStore` over secure storage to keep the session:

```dart
class MySecureTokenStore implements YekongaTokenStore {
  final storage = const FlutterSecureStorage();

  @override
  Future<String?> read(String key) => storage.read(key: key);

  @override
  Future<void> write(String key, String? value) =>
      value == null ? storage.delete(key: key) : storage.write(key: key, value: value);
}
```

## Encryption

With the server's `endToEndEncryption` on, requests to its encrypted routes
(GraphQL, REST API, the socket's `graphql-request`) are sent as
`{"encrypted": …}` and their responses decrypted, in the server's
`endToEndEncryptionMode`:

- `legacy`: AES-CBC with the server's `cryptoJsKey` and `cryptoJsIv`.
- `session`: an ECDH P-256 key pair per client, HKDF-SHA256 and AES-256-GCM.

Nothing to configure: the settings come from `/config/data`.

## Tests

```bash
dart pub get
dart test
```
