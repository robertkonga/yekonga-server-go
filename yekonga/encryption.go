package yekonga

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	mainConfig "github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/helper/logger"
)

// Payload encryption (config endToEndEncryption) for the GraphQL routes, the
// REST API and the socket graphql-request event. A request body is the
// envelope {"encrypted": "<cipher>"} and so is the response.
//
// There are two schemes, picked by config endToEndEncryptionMode:
//
//   - "legacy" (the default): AES-CBC with the fixed authentication.cryptoJsKey
//     and cryptoJsIv, the format of the Node/TypeScript Yekonga servers and
//     their CryptoJS clients. The key is served to every browser by /config,
//     so this only hides payloads from casual inspection.
//   - "session": the client sends a P-256 public key with each request (the
//     envelope's "key", or the X-Yekonga-Encryption-Key header when there is
//     no body). Both sides derive an AES-256-GCM key from the ECDH secret, and
//     every message has a random nonce in front of the cipher text.
const (
	encryptionModeLegacy  = "legacy"
	encryptionModeSession = "session"

	encryptionKeyHeader = "X-Yekonga-Encryption-Key"

	// The server's P-256 key is derived from authentication.secretToken with
	// this label, so every instance of a deployment has the same key.
	sessionServerKeyLabel = "yekonga-e2e-p256-v1"
	sessionKeyInfo        = "yekonga-e2e-v1"

	// GCM additional data, by direction: a request can't be replayed to the
	// client as a response.
	sessionRequestData  = "yekonga-e2e-v1|req"
	sessionResponseData = "yekonga-e2e-v1|res"

	// Derived keys are kept by client public key so the ECDH runs once per
	// client. The cache is emptied when it reaches this size.
	sessionKeyCacheSize = 4096
)

var (
	errEncryptedPayloadRequired = errors.New("Encrypted payload required")
	errEncryptionKeyRequired    = errors.New("Encryption key required")
	errInvalidEncryptedPayload  = errors.New("Invalid encrypted payload")
)

// payloadEncryption is the server's side of the scheme in the config. Apart
// from the session key cache it is not changed after it's built.
type payloadEncryption struct {
	mode string
	err  error // the config can't be used; every request fails

	legacyBlock cipher.Block
	legacyIV    []byte

	serverKey *ecdh.PrivateKey
	publicKey string // base64, sent to clients

	mu          sync.Mutex
	sessionKeys map[string]cipher.AEAD // by the client's raw public key
}

// payloadSealer opens and seals the payloads of one client.
type payloadSealer struct {
	encryption *payloadEncryption
	aead       cipher.AEAD // session mode only
}

func newPayloadEncryption(cfg *mainConfig.YekongaConfig) *payloadEncryption {
	p := &payloadEncryption{mode: encryptionModeLegacy}

	switch strings.ToLower(strings.TrimSpace(cfg.EndToEndEncryptionMode)) {
	case "", encryptionModeLegacy:
		p.err = p.setLegacyKey(cfg.Authentication.CryptoJsKey, cfg.Authentication.CryptoJsIv)
	case encryptionModeSession:
		p.mode = encryptionModeSession
		p.sessionKeys = make(map[string]cipher.AEAD)
		p.err = p.setServerKey(cfg.Authentication.SecretToken)
	default:
		p.err = fmt.Errorf("endToEndEncryptionMode %q is not %q or %q", cfg.EndToEndEncryptionMode, encryptionModeLegacy, encryptionModeSession)
	}

	return p
}

func (p *payloadEncryption) setLegacyKey(keyHex, ivHex string) error {
	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return errors.New("authentication.cryptoJsKey must be hexadecimal")
	}
	iv, err := hex.DecodeString(ivHex)
	if err != nil || len(iv) != aes.BlockSize {
		return errors.New("authentication.cryptoJsIv must be 32 hexadecimal characters")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return errors.New("authentication.cryptoJsKey must be 32, 48 or 64 hexadecimal characters")
	}

	p.legacyBlock = block
	p.legacyIV = iv

	return nil
}

func (p *payloadEncryption) setServerKey(secret string) error {
	if secret == "" {
		return errors.New("authentication.secretToken is required for the session mode")
	}

	// A few 32-byte values are not valid P-256 keys, so derive until one is.
	for i := 0; i < 16; i++ {
		seed, err := hkdf.Key(sha256.New, []byte(secret), nil, fmt.Sprintf("%s|%d", sessionServerKeyLabel, i), 32)
		if err != nil {
			return err
		}

		key, err := ecdh.P256().NewPrivateKey(seed)
		if err != nil {
			continue
		}

		p.serverKey = key
		p.publicKey = base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())

		return nil
	}

	return errors.New("could not derive the encryption key from authentication.secretToken")
}

// sealer returns the sealer for a client. clientKey is its base64 public key,
// which only the session mode uses.
func (p *payloadEncryption) sealer(clientKey string) (*payloadSealer, error) {
	if p.err != nil {
		return nil, p.err
	}
	if p.mode == encryptionModeLegacy {
		return &payloadSealer{encryption: p}, nil
	}

	if clientKey == "" {
		return nil, errEncryptionKeyRequired
	}
	raw, err := base64.StdEncoding.DecodeString(clientKey)
	if err != nil {
		return nil, errInvalidEncryptedPayload
	}

	p.mu.Lock()
	aead, ok := p.sessionKeys[string(raw)]
	p.mu.Unlock()

	if !ok {
		aead, err = p.deriveSessionKey(raw)
		if err != nil {
			return nil, errInvalidEncryptedPayload
		}

		p.mu.Lock()
		if len(p.sessionKeys) >= sessionKeyCacheSize {
			clear(p.sessionKeys)
		}
		p.sessionKeys[string(raw)] = aead
		p.mu.Unlock()
	}

	return &payloadSealer{encryption: p, aead: aead}, nil
}

// deriveSessionKey is HKDF-SHA256 over the ECDH secret, salted with both
// public keys (the client's first) so the key belongs to this pair.
func (p *payloadEncryption) deriveSessionKey(clientKey []byte) (cipher.AEAD, error) {
	public, err := ecdh.P256().NewPublicKey(clientKey)
	if err != nil {
		return nil, err
	}
	secret, err := p.serverKey.ECDH(public)
	if err != nil {
		return nil, err
	}

	salt := append(append([]byte{}, clientKey...), p.serverKey.PublicKey().Bytes()...)
	key, err := hkdf.Key(sha256.New, secret, salt, sessionKeyInfo, 32)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	return cipher.NewGCM(block)
}

// open decrypts a request's cipher text.
func (s *payloadSealer) open(cipherText string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		return nil, errInvalidEncryptedPayload
	}

	if s.aead != nil {
		nonceSize := s.aead.NonceSize()
		if len(data) < nonceSize+s.aead.Overhead() {
			return nil, errInvalidEncryptedPayload
		}

		plain, err := s.aead.Open(nil, data[:nonceSize], data[nonceSize:], []byte(sessionRequestData))
		if err != nil {
			return nil, errInvalidEncryptedPayload
		}

		return plain, nil
	}

	p := s.encryption
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, errInvalidEncryptedPayload
	}

	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(p.legacyBlock, p.legacyIV).CryptBlocks(plain, data)

	// PKCS7 padding.
	padding := int(plain[len(plain)-1])
	if padding == 0 || padding > aes.BlockSize || !bytes.HasSuffix(plain, bytes.Repeat([]byte{byte(padding)}, padding)) {
		return nil, errInvalidEncryptedPayload
	}

	return plain[:len(plain)-padding], nil
}

// seal encrypts a response and returns its cipher text.
func (s *payloadSealer) seal(plain []byte) (string, error) {
	if s.aead != nil {
		nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(plain)+s.aead.Overhead())
		if _, err := rand.Read(nonce); err != nil {
			return "", err
		}

		return base64.StdEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, []byte(sessionResponseData))), nil
	}

	p := s.encryption
	padding := aes.BlockSize - len(plain)%aes.BlockSize
	data := append(append(make([]byte, 0, len(plain)+padding), plain...), bytes.Repeat([]byte{byte(padding)}, padding)...)
	cipher.NewCBCEncrypter(p.legacyBlock, p.legacyIV).CryptBlocks(data, data)

	return base64.StdEncoding.EncodeToString(data), nil
}

// sealJSON is the response envelope for a value.
func (s *payloadSealer) sealJSON(value interface{}) (map[string]interface{}, error) {
	plain, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	cipherText, err := s.seal(plain)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{"encrypted": cipherText}, nil
}

// openEnvelope decrypts a request envelope: its sealer (for the response) and
// the JSON value it carried. An envelope with no cipher text carries nil.
// headerKey is the client's public key when the envelope has none.
func (p *payloadEncryption) openEnvelope(envelope map[string]interface{}, headerKey string) (*payloadSealer, interface{}, error) {
	clientKey, _ := envelope["key"].(string)
	if clientKey == "" {
		clientKey = headerKey
	}

	sealer, err := p.sealer(clientKey)
	if err != nil {
		return nil, nil, err
	}

	cipherText, _ := envelope["encrypted"].(string)
	if cipherText == "" {
		return sealer, nil, nil
	}

	plain, err := sealer.open(cipherText)
	if err != nil {
		return nil, nil, err
	}

	var value interface{}
	if err := json.Unmarshal(plain, &value); err != nil {
		return nil, nil, errInvalidEncryptedPayload
	}

	return sealer, value, nil
}

// payloadEncryption is the server's encryption, built from the config on
// first use.
func (y *YekongaData) payloadEncryption() *payloadEncryption {
	y.encryptionOnce.Do(func() {
		y.encryption = newPayloadEncryption(y.Config)

		if y.Config.EndToEndEncryption && y.encryption.err != nil {
			logger.Error("endToEndEncryption", y.encryption.err.Error())
		}
	})

	return y.encryption
}

// isEncryptedPattern reports whether a route (its pattern, with the base URL)
// is one whose payloads are encrypted when endToEndEncryption is on: the
// GraphQL routes and the REST API.
func (y *YekongaData) isEncryptedPattern(pattern string) bool {
	graphql := y.Config.Graphql
	if graphql.ApiRoute != "" && pattern == y.AppendBaseUrl(graphql.ApiRoute) {
		return true
	}
	if graphql.ApiAuthRoute != "" && pattern == y.AppendBaseUrl(graphql.ApiAuthRoute) {
		return true
	}

	return strings.HasPrefix(pattern, y.AppendBaseUrl("/api/:moduleName"))
}

// openEncryptedRequest decrypts the body of a request to an encrypted route
// and has its JSON response encrypted. It returns false when it has rejected
// the request.
func (y *YekongaData) openEncryptedRequest(route *Route, req *Request, res *Response) bool {
	if !y.Config.EndToEndEncryption || route == nil || !route.encrypted {
		return true
	}
	if req.HttpRequest.Method == http.MethodOptions {
		return true
	}

	envelope, _ := req.RawBody.(map[string]interface{})
	cipherText, _ := envelope["encrypted"].(string)

	// A query in the URL is a plain text request too.
	if (req.RawBody != nil && cipherText == "") || req.HttpRequest.URL.Query().Has("query") {
		y.rejectEncryptedRequest(req, res, http.StatusBadRequest, errEncryptedPayloadRequired)
		return false
	}

	sealer, body, err := y.payloadEncryption().openEnvelope(envelope, req.GetHeader(encryptionKeyHeader))
	if err != nil {
		status := http.StatusBadRequest
		if y.payloadEncryption().err != nil {
			status = http.StatusInternalServerError
			err = errors.New("Encryption is not configured")
		}

		y.rejectEncryptedRequest(req, res, status, err)
		return false
	}

	req.RawBody = body
	req.sealer = sealer

	return true
}

// openSocketBody decrypts the "body" of a socket event's data in place and
// returns the sealer for the reply. The sealer is nil, and the body is left
// alone, when endToEndEncryption is off.
func (y *YekongaData) openSocketBody(data map[string]interface{}) (*payloadSealer, error) {
	if !y.Config.EndToEndEncryption {
		return nil, nil
	}

	envelope, _ := data["body"].(map[string]interface{})
	if cipherText, _ := envelope["encrypted"].(string); cipherText == "" {
		return nil, errEncryptedPayloadRequired
	}

	encryption := y.payloadEncryption()
	if encryption.err != nil {
		return nil, errors.New("Encryption is not configured")
	}

	sealer, body, err := encryption.openEnvelope(envelope, "")
	if err != nil {
		return nil, err
	}

	data["body"] = body

	return sealer, nil
}

// rejectEncryptedRequest answers in plain JSON: there is no key to encrypt
// the error with, or the client isn't using one.
func (y *YekongaData) rejectEncryptedRequest(req *Request, res *Response, status int, err error) {
	y.recordErrorResponse(req, status)

	res.Status(status)
	res.Json(map[string]interface{}{
		"status": status,
		"error":  err.Error(),
	})
}

// encryptedRoutes is the encrypted routes by method, each a regular
// expression on the request's path. Clients use it to tell which requests
// to encrypt.
func (y *YekongaData) encryptedRoutes() map[string][]string {
	y.mut.RLock()
	defer y.mut.RUnlock()

	routes := make(map[string][]string)
	for method, list := range y.routes {
		if method == http.MethodOptions {
			continue
		}

		for i := range list {
			if list[i].encrypted {
				routes[method] = append(routes[method], list[i].pattern)
			}
		}
	}

	return routes
}

// encryptionWebConfig is what a client needs to encrypt its requests, or nil
// when encryption is off.
func (y *YekongaData) encryptionWebConfig() map[string]interface{} {
	if !y.Config.EndToEndEncryption {
		return nil
	}

	encryption := y.payloadEncryption()
	config := map[string]interface{}{
		"enabled": true,
		"mode":    encryption.mode,
		"routes":  y.encryptedRoutes(),
	}

	if encryption.mode == encryptionModeSession {
		config["publicKey"] = encryption.publicKey
	} else {
		config["key"] = y.Config.Authentication.CryptoJsKey
		config["iv"] = y.Config.Authentication.CryptoJsIv
	}

	return config
}
