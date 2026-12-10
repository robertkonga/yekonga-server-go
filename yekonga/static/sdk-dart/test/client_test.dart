import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:test/test.dart';
import 'package:yekonga/yekonga.dart';

void main() {
  test('a 401 refreshes the tokens once and sends the request again', () async {
    final seen = <String>[];

    final mock = MockClient((request) async {
      seen.add('${request.method} ${request.url.path} ${request.headers['Authorization'] ?? ''}'
          '${request.headers['X-Refresh-Token'] ?? ''}');

      if (request.url.path == '/auth/refresh') {
        if (request.headers['X-Refresh-Token'] != 'refresh-1') return http.Response('', 401);

        return http.Response(jsonEncode({'accessToken': 'access-2', 'refreshToken': 'refresh-2'}), 200);
      }

      if (request.headers['Authorization'] != 'Bearer access-2') {
        return http.Response(jsonEncode({'status': 401, 'error': 'Token expired'}), 401);
      }

      return http.Response(jsonEncode({'data': {'me': {'id': '1'}}}), 200);
    });

    final client = YekongaClient(baseUrl: 'https://example.com/app', httpClient: mock);
    await client.setTokens(accessToken: 'access-1', refreshToken: 'refresh-1');

    final response = await client.graphql('{ me { id } }');

    expect(response.ok, isTrue);
    expect(response.data, {'me': {'id': '1'}});
    expect(await client.accessToken, 'access-2');
    expect(await client.refreshToken, 'refresh-2');
    expect(seen, [
      'POST /app/graphql Bearer access-1',
      'GET /auth/refresh refresh-1',
      'POST /app/graphql Bearer access-2',
    ]);
  });

  test('a refresh that fails reports the session as expired', () async {
    var expired = 0;
    final mock = MockClient((request) async => http.Response('', 401));
    final client = YekongaClient(
      baseUrl: 'https://example.com',
      httpClient: mock,
      onSessionExpired: () => expired++,
    );

    final response = await client.get('api/users');

    expect(response.status, 401);
    expect(response.ok, isFalse);
    expect(expired, 1);
  });

  test('a refused request carries its error', () async {
    final mock = MockClient((request) async =>
        http.Response(jsonEncode({'status': 400, 'error': 'Encrypted payload required'}), 400));
    final client = YekongaClient(baseUrl: 'https://example.com', httpClient: mock);

    final response = await client.post('graphql', {'query': '{ a }'});

    expect(response.message, 'Encrypted payload required');
  });

  test('a network failure answers 502', () async {
    final mock = MockClient((request) async => throw http.ClientException('offline'));
    final client = YekongaClient(baseUrl: 'https://example.com', httpClient: mock);

    final response = await client.get(null);

    expect(response.status, 502);
    expect(response.message, contains('offline'));
  });

  test('setTokensFrom reads a sign-in answer and skips cookie placeholders', () async {
    final client = YekongaClient(baseUrl: 'https://example.com');

    expect(await client.setTokensFrom({'login': {'accessToken': 'a', 'refreshToken': 'r'}}), isTrue);
    expect(await client.accessToken, 'a');

    expect(await client.setTokensFrom({'accessToken': 'Cookie is set', 'refreshToken': 'Cookie is set'}), isFalse);
    expect(await client.accessToken, 'a');
  });

  test('uploads report their progress', () async {
    final mock = MockClient.streaming((request, body) async {
      await body.drain<void>();
      return http.StreamedResponse(Stream.value(utf8.encode('{"data":{"url":"/f.png"}}')), 200);
    });
    final client = YekongaClient(baseUrl: 'https://example.com', httpClient: mock);
    final progress = <int>[];

    final response = await client.upload(
      null,
      files: [http.MultipartFile.fromBytes('file', List.filled(1000, 1), filename: 'f.png')],
      onProgress: (sent, total) => progress.add(sent),
    );

    expect(response.data, {'url': '/f.png'});
    expect(progress, isNotEmpty);
    expect(progress.last, greaterThan(1000));
  });

  test('covers matches the server route patterns by method', () {
    final encryption = YekongaEncryption(const YekongaEncryptionConfig(routes: {
      'POST': [r'^/graphql$', r'^/api/([a-zA-Z0-9_]+)$'],
    }));

    expect(encryption.covers(Uri.parse('https://x.com/graphql'), 'post'), isTrue);
    expect(encryption.covers(Uri.parse('https://x.com/api/users'), 'POST'), isTrue);
    expect(encryption.covers(Uri.parse('https://x.com/api/users'), 'GET'), isFalse);
    expect(encryption.covers(Uri.parse('https://x.com/webhook'), 'POST'), isFalse);
  });

  test('legacy encryption matches the server test vector', () async {
    // yekonga/encryption_test.go: testLegacyPlain / testLegacyCipher.
    final encryption = YekongaEncryption(const YekongaEncryptionConfig(
      key: 'fe1a1915a379f3be5394b64d14794932',
      iv: 'abcdef9876543210abcdef9876543210',
    ));

    final envelope = await encryption.encrypt({'query': '{ users { id } }', 'variables': null, 'operationName': null});

    expect(envelope, {
      'encrypted': 'Lf31k0c75njSeQANxK0v+xUHoMwoPOAngcWM19dP+msz/QD0ZErWtlAQLjpVQP3upDop4cgusDgA3WUfmL1Jd7h4HXXlDkTr9GX+Y11WEME=',
    });
    expect(await encryption.decrypt(envelope), {'query': '{ users { id } }', 'variables': null, 'operationName': null});
  });
}
