package yekonga

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	mainConfig "github.com/robertkonga/yekonga-server-go/v3/config"
)

const (
	testCryptoKey = "fe1a1915a379f3be5394b64d14794932"
	testCryptoIv  = "abcdef9876543210abcdef9876543210"

	// testLegacyPlain encrypted with testCryptoKey/testCryptoIv by
	// `openssl enc -aes-128-cbc -K <key> -iv <iv> -base64 -A`, which is also
	// what CryptoJS.AES.encrypt(text, key, {iv}).toString() returns.
	testLegacyPlain  = `{"query":"{ users { id } }","variables":null,"operationName":null}`
	testLegacyCipher = "Lf31k0c75njSeQANxK0v+xUHoMwoPOAngcWM19dP+msz/QD0ZErWtlAQLjpVQP3upDop4cgusDgA3WUfmL1Jd7h4HXXlDkTr9GX+Y11WEME="
)

func testEncryptionConfig(mode string) *mainConfig.YekongaConfig {
	cfg := &mainConfig.YekongaConfig{
		EndToEndEncryption:     true,
		EndToEndEncryptionMode: mode,
	}
	cfg.Authentication.CryptoJsKey = testCryptoKey
	cfg.Authentication.CryptoJsIv = testCryptoIv
	cfg.Authentication.SecretToken = "cc927c050982A67Cec9Eb9fbbDA8aAfF"
	cfg.Graphql.ApiRoute = "/graphql"

	return cfg
}

// testSessionClient is the client's side of the session mode.
type testSessionClient struct {
	publicKey string
	aead      cipher.AEAD
}

func newTestSessionClient(t *testing.T, serverPublicKey string) *testSessionClient {
	t.Helper()

	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serverRaw, err := base64.StdEncoding.DecodeString(serverPublicKey)
	if err != nil {
		t.Fatal(err)
	}
	server, err := ecdh.P256().NewPublicKey(serverRaw)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := key.ECDH(server)
	if err != nil {
		t.Fatal(err)
	}

	salt := append(append([]byte{}, key.PublicKey().Bytes()...), serverRaw...)
	aesKey, err := hkdf.Key(sha256.New, secret, salt, "yekonga-e2e-v1", 32)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := aes.NewCipher(aesKey)
	aead, _ := cipher.NewGCM(block)

	return &testSessionClient{
		publicKey: base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()),
		aead:      aead,
	}
}

func (c *testSessionClient) seal(plain, direction string) string {
	nonce := make([]byte, c.aead.NonceSize())
	rand.Read(nonce)

	return base64.StdEncoding.EncodeToString(c.aead.Seal(nonce, nonce, []byte(plain), []byte("yekonga-e2e-v1|"+direction)))
}

func (c *testSessionClient) open(t *testing.T, cipherText string) string {
	t.Helper()

	data, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := c.aead.Open(nil, data[:c.aead.NonceSize()], data[c.aead.NonceSize():], []byte("yekonga-e2e-v1|res"))
	if err != nil {
		t.Fatalf("the client could not open the response: %v", err)
	}

	return string(plain)
}

func TestEncryptionLegacyMatchesCryptoJS(t *testing.T) {
	p := newPayloadEncryption(testEncryptionConfig(""))
	if p.err != nil || p.mode != encryptionModeLegacy {
		t.Fatalf("mode = %q, err = %v", p.mode, p.err)
	}

	sealer, err := p.sealer("")
	if err != nil {
		t.Fatal(err)
	}

	plain, err := sealer.open(testLegacyCipher)
	if err != nil || string(plain) != testLegacyPlain {
		t.Errorf("open = %q, %v", plain, err)
	}

	cipherText, err := sealer.seal([]byte(testLegacyPlain))
	if err != nil || cipherText != testLegacyCipher {
		t.Errorf("seal = %q, %v", cipherText, err)
	}

	// Every length, including whole blocks, survives the padding.
	for size := 0; size <= 2*aes.BlockSize+1; size++ {
		text := strings.Repeat("x", size)
		sealed, _ := sealer.seal([]byte(text))
		opened, err := sealer.open(sealed)
		if err != nil || string(opened) != text {
			t.Errorf("round trip of %d bytes = %q, %v", size, opened, err)
		}
	}
}

func TestEncryptionLegacyRejectsBadCipher(t *testing.T) {
	sealer, _ := newPayloadEncryption(testEncryptionConfig("legacy")).sealer("")

	other := testEncryptionConfig("legacy")
	other.Authentication.CryptoJsKey = "00000000000000000000000000000000"
	otherSealer, _ := newPayloadEncryption(other).sealer("")
	wrongKey, _ := otherSealer.seal([]byte(testLegacyPlain))

	for name, cipherText := range map[string]string{
		"not base64":      "***",
		"empty":           "",
		"partial block":   base64.StdEncoding.EncodeToString([]byte("short")),
		"another key":     wrongKey,
		"missing padding": base64.StdEncoding.EncodeToString(make([]byte, aes.BlockSize)),
	} {
		if plain, err := sealer.open(cipherText); err == nil && string(plain) == testLegacyPlain {
			t.Errorf("%s: opened", name)
		} else if name != "another key" && err == nil {
			t.Errorf("%s: no error, got %q", name, plain)
		}
	}
}

func TestEncryptionSessionRoundTrip(t *testing.T) {
	p := newPayloadEncryption(testEncryptionConfig("session"))
	if p.err != nil || p.mode != encryptionModeSession {
		t.Fatalf("mode = %q, err = %v", p.mode, p.err)
	}

	// The key comes from the secret token, so every instance has the same one.
	if again := newPayloadEncryption(testEncryptionConfig("session")); again.publicKey != p.publicKey {
		t.Error("two servers with the same secret token have different keys")
	}

	client := newTestSessionClient(t, p.publicKey)
	sealer, body, err := p.openEnvelope(map[string]interface{}{
		"encrypted": client.seal(`{"query":"{ me { id } }"}`, "req"),
		"key":       client.publicKey,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if query := body.(map[string]interface{})["query"]; query != "{ me { id } }" {
		t.Errorf("query = %v", query)
	}

	first, _ := sealer.seal([]byte(`{"data":1}`))
	second, _ := sealer.seal([]byte(`{"data":1}`))
	if first == second {
		t.Error("the same response was sealed to the same cipher text twice")
	}
	if plain := client.open(t, first); plain != `{"data":1}` {
		t.Errorf("response = %q", plain)
	}

	// The client's key is derived once and reused.
	if _, err := p.sealer(client.publicKey); err != nil || len(p.sessionKeys) != 1 {
		t.Errorf("cached keys = %d, err = %v", len(p.sessionKeys), err)
	}

	// With no body the key comes in the header.
	if sealer, body, err := p.openEnvelope(nil, client.publicKey); err != nil || sealer == nil || body != nil {
		t.Errorf("header key: sealer = %v, body = %v, err = %v", sealer, body, err)
	}
}

func TestEncryptionSessionRejects(t *testing.T) {
	p := newPayloadEncryption(testEncryptionConfig("session"))
	client := newTestSessionClient(t, p.publicKey)
	stranger := newTestSessionClient(t, p.publicKey)

	request := client.seal(`{"query":"{ me { id } }"}`, "req")
	tampered := []byte(request)
	if tampered[20] == 'A' {
		tampered[20] = 'B'
	} else {
		tampered[20] = 'A'
	}

	tests := map[string]map[string]interface{}{
		"legacy envelope":       {"encrypted": testLegacyCipher},
		"tampered":              {"encrypted": string(tampered), "key": client.publicKey},
		"another client's key":  {"encrypted": request, "key": stranger.publicKey},
		"a response as request": {"encrypted": client.seal(`{}`, "res"), "key": client.publicKey},
		"not a public key":      {"encrypted": request, "key": base64.StdEncoding.EncodeToString([]byte("nope"))},
		"too short":             {"encrypted": "AAAA", "key": client.publicKey},
		"not json":              {"encrypted": client.seal(`nope`, "req"), "key": client.publicKey},
	}
	for name, envelope := range tests {
		if _, _, err := p.openEnvelope(envelope, ""); err == nil {
			t.Errorf("%s: opened", name)
		}
	}
}

func TestEncryptionBadConfig(t *testing.T) {
	tests := map[string]func(cfg *mainConfig.YekongaConfig){
		"key is not hex": func(cfg *mainConfig.YekongaConfig) { cfg.Authentication.CryptoJsKey = "not hexadecimal" },
		"key length":     func(cfg *mainConfig.YekongaConfig) { cfg.Authentication.CryptoJsKey = "abcd" },
		"iv length":      func(cfg *mainConfig.YekongaConfig) { cfg.Authentication.CryptoJsIv = "abcd" },
		"unknown mode":   func(cfg *mainConfig.YekongaConfig) { cfg.EndToEndEncryptionMode = "rot13" },
		"no secret token": func(cfg *mainConfig.YekongaConfig) {
			cfg.EndToEndEncryptionMode = "session"
			cfg.Authentication.SecretToken = ""
		},
	}
	for name, change := range tests {
		cfg := testEncryptionConfig("")
		change(cfg)

		p := newPayloadEncryption(cfg)
		if p.err == nil {
			t.Errorf("%s: no error", name)
		}
		if _, err := p.sealer(""); err == nil {
			t.Errorf("%s: got a sealer", name)
		}
	}
}

// newEncryptionTestServer echoes the body it was sent on the GraphQL route,
// a REST route and a route that is never encrypted.
func newEncryptionTestServer(cfg *mainConfig.YekongaConfig) *YekongaData {
	y := &YekongaData{Config: cfg, routes: make(map[string][]Route)}

	echo := func(req *Request, res *Response) {
		res.Json(map[string]interface{}{"body": req.Body()})
	}
	y.All("/graphql", echo)
	y.All("/api/:moduleName", echo)
	y.All("/webhook", echo)

	return y
}

func jsonRequest(method, path, body string) *http.Request {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	r.Header.Set("Content-Type", "application/json")

	return r
}

func envelopeOf(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()

	var envelope map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("response is not JSON: %s", w.Body.String())
	}
	cipherText, _ := envelope["encrypted"].(string)
	if cipherText == "" || len(envelope) != 1 {
		t.Fatalf("response is not an envelope: %s", w.Body.String())
	}

	return cipherText
}

func TestEncryptionOffLeavesRequestsAlone(t *testing.T) {
	cfg := testEncryptionConfig("")
	cfg.EndToEndEncryption = false
	y := newEncryptionTestServer(cfg)

	w := serve(y, jsonRequest("POST", "/graphql", `{"query":"{ a }"}`))
	if w.Code != http.StatusOK || w.Body.String() != `{"body":{"query":"{ a }"}}` {
		t.Errorf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestEncryptionLegacyRequests(t *testing.T) {
	y := newEncryptionTestServer(testEncryptionConfig("legacy"))
	sealer, _ := y.payloadEncryption().sealer("")

	for _, path := range []string{"/graphql", "/api/users"} {
		w := serve(y, jsonRequest("POST", path, `{"encrypted":"`+testLegacyCipher+`"}`))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, body = %s", path, w.Code, w.Body.String())
		}

		// Maps are written with their keys sorted.
		plain, err := sealer.open(envelopeOf(t, w))
		if err != nil || string(plain) != `{"body":{"operationName":null,"query":"{ users { id } }","variables":null}}` {
			t.Errorf("%s: response = %q, %v", path, plain, err)
		}
	}

	// No body: the response is still encrypted.
	w := serve(y, jsonRequest("GET", "/api/users", ""))
	if plain, err := sealer.open(envelopeOf(t, w)); err != nil || string(plain) != `{"body":null}` {
		t.Errorf("GET response = %q, %v", plain, err)
	}

	rejected := map[string]*http.Request{
		"plain text body": jsonRequest("POST", "/graphql", `{"query":"{ a }"}`),
		"query in url":    jsonRequest("GET", "/graphql?query=%7Ba%7D", ""),
		"bad cipher":      jsonRequest("POST", "/graphql", `{"encrypted":"AAAA"}`),
		"plain rest body": jsonRequest("POST", "/api/users", `{"name":"a"}`),
	}
	for name, r := range rejected {
		w := serve(y, r)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("%s: status = %d, body = %s", name, w.Code, w.Body.String())
		}
	}

	// Other routes are not touched.
	w = serve(y, jsonRequest("POST", "/webhook", `{"event":"paid"}`))
	if w.Code != http.StatusOK || w.Body.String() != `{"body":{"event":"paid"}}` {
		t.Errorf("webhook: status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestEncryptionSessionRequests(t *testing.T) {
	y := newEncryptionTestServer(testEncryptionConfig("session"))
	client := newTestSessionClient(t, y.payloadEncryption().publicKey)

	body, _ := json.Marshal(map[string]string{
		"encrypted": client.seal(`{"query":"{ a }"}`, "req"),
		"key":       client.publicKey,
	})
	w := serve(y, jsonRequest("POST", "/graphql", string(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if plain := client.open(t, envelopeOf(t, w)); plain != `{"body":{"query":"{ a }"}}` {
		t.Errorf("response = %q", plain)
	}

	// No body: the key comes in the header.
	r := jsonRequest("GET", "/api/users", "")
	r.Header.Set(encryptionKeyHeader, client.publicKey)
	if plain := client.open(t, envelopeOf(t, serve(y, r))); plain != `{"body":null}` {
		t.Errorf("GET response = %q", plain)
	}

	rejected := map[string]*http.Request{
		"no key":          jsonRequest("GET", "/api/users", ""),
		"legacy envelope": jsonRequest("POST", "/graphql", `{"encrypted":"`+testLegacyCipher+`"}`),
		"plain text body": jsonRequest("POST", "/graphql", `{"query":"{ a }"}`),
	}
	for name, r := range rejected {
		w := serve(y, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, body = %s", name, w.Code, w.Body.String())
		}
	}
}

func TestEncryptionBadConfigFailsClosed(t *testing.T) {
	cfg := testEncryptionConfig("legacy")
	cfg.Authentication.CryptoJsKey = "abcd"
	y := newEncryptionTestServer(cfg)

	w := serve(y, jsonRequest("POST", "/graphql", `{"encrypted":"`+testLegacyCipher+`"}`))
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "query") {
		t.Errorf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestEncryptionSocketBody(t *testing.T) {
	off := testEncryptionConfig("")
	off.EndToEndEncryption = false
	y := &YekongaData{Config: off}

	data := map[string]interface{}{"body": map[string]interface{}{"query": "{ a }"}}
	if sealer, err := y.openSocketBody(data); sealer != nil || err != nil {
		t.Errorf("encryption off: sealer = %v, err = %v", sealer, err)
	}

	y = &YekongaData{Config: testEncryptionConfig("legacy")}
	if _, err := y.openSocketBody(data); err == nil {
		t.Error("a plain text body was accepted")
	}

	data = map[string]interface{}{"body": map[string]interface{}{"encrypted": testLegacyCipher}}
	sealer, err := y.openSocketBody(data)
	if err != nil {
		t.Fatal(err)
	}
	if query := data["body"].(map[string]interface{})["query"]; query != "{ users { id } }" {
		t.Errorf("query = %v", query)
	}

	envelope, err := sealer.sealJSON(map[string]interface{}{"data": 1})
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := sealer.open(envelope["encrypted"].(string)); err != nil || string(plain) != `{"data":1}` {
		t.Errorf("reply = %q, %v", plain, err)
	}
}

func TestEncryptionWebConfigListsEncryptedRoutes(t *testing.T) {
	off := testEncryptionConfig("")
	off.EndToEndEncryption = false
	if config := newEncryptionTestServer(off).encryptionWebConfig(); config != nil {
		t.Errorf("encryption off: config = %v", config)
	}

	y := newEncryptionTestServer(testEncryptionConfig("session"))
	config := y.encryptionWebConfig()
	if config["mode"] != "session" || config["publicKey"] == "" || config["key"] != nil {
		t.Errorf("config = %v", config)
	}

	// What a client is told matches what the server does with the request.
	routes := config["routes"].(map[string][]string)
	covered := func(method, path string) bool {
		for _, pattern := range routes[method] {
			if regexp.MustCompile(pattern).MatchString(path) {
				return true
			}
		}
		return false
	}
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		for path, want := range map[string]bool{"/graphql": true, "/api/users": true, "/webhook": false, "/graphql/other": false} {
			if got := covered(method, path); got != want {
				t.Errorf("%s %s: covered = %v, want %v", method, path, got, want)
			}

			route, _ := y.findRoute(method, path)
			if server := route != nil && route.encrypted; server != want {
				t.Errorf("%s %s: the server encrypts = %v, want %v", method, path, server, want)
			}
		}
	}
	if len(routes["OPTIONS"]) != 0 {
		t.Error("OPTIONS routes are listed")
	}
}
