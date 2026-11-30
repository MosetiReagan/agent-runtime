// Package relay defines the capabilities used for hosted guest API requests.
package relay

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/MosetiReagan/runstead/internal/security"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

const Header = "X-Agent-Runtime-Capability"
const capabilityLifetime = 30 * time.Second
const maxURI = 8192

var ErrBodyLimit = errors.New("request body exceeds the relay limit")

type claims struct {
	Version int    `json:"v"`
	Node    string `json:"node"`
	Tenant  string `json:"tenant"`
	Method  string `json:"method"`
	URI     string `json:"uri"`
	Digest  string `json:"body_sha256"`
	Nonce   string `json:"nonce"`
	Expires int64  `json:"exp"`
}

// Machine returns the machine ID only for operations that can be relayed to a
// host. Hosted placement and lifecycle mutations have a separate dispatch path.
func Machine(method string, target *url.URL) string {
	if target == nil || len(target.RequestURI()) > maxURI || target.EscapedPath() != target.Path || target.ForceQuery {
		return ""
	}
	parts := strings.Split(target.Path, "/")
	if len(parts) < 5 || parts[0] != "" || parts[1] != "v1" || parts[2] != "machines" || !security.ID(parts[3]) {
		return ""
	}
	query, err := url.ParseQuery(target.RawQuery)
	if err != nil {
		return ""
	}
	none := len(query) == 0 && target.RawQuery == ""
	allowed := false
	switch parts[4] {
	case "exec":
		allowed = len(parts) == 5 && method == http.MethodPost && none
	case "executions":
		if len(parts) >= 6 && security.ID(parts[5]) && none {
			allowed = (len(parts) == 6 && method == http.MethodGet) ||
				(len(parts) == 7 && ((parts[6] == "stream" && method == http.MethodGet) ||
					(parts[6] == "cancel" && method == http.MethodPost)))
		}
	case "files":
		values := query["path"]
		allowed = len(parts) == 5 && len(query) == 1 && len(values) == 1 && values[0] != "" &&
			(method == http.MethodGet || method == http.MethodPost || method == http.MethodDelete)
	case "checkpoints", "backups":
		if len(parts) == 5 {
			allowed = none && (method == http.MethodGet || method == http.MethodPost)
		} else if parts[4] == "checkpoints" && len(parts) == 6 && security.ID(parts[5]) {
			allowed = none && method == http.MethodDelete
		} else if len(parts) == 7 && security.ID(parts[5]) && parts[6] == "restore" && method == http.MethodPost {
			source := query["source_machine"]
			allowed = none || (parts[4] == "backups" && len(query) == 1 && len(source) == 1 && security.ID(source[0]))
		}
	}
	if allowed {
		return parts[3]
	}
	return ""
}

func Body(request *http.Request) ([]byte, error) {
	if request.Body == nil || request.Body == http.NoBody {
		return nil, nil
	}
	defer request.Body.Close()
	if request.ContentLength > protocol.MaxBody {
		return nil, ErrBodyLimit
	}
	data, err := io.ReadAll(io.LimitReader(request.Body, protocol.MaxBody+1))
	if err != nil {
		return nil, err
	}
	if len(data) > protocol.MaxBody {
		return nil, ErrBodyLimit
	}
	return data, nil
}

func WithBody(request *http.Request, body []byte) {
	request.Body = http.NoBody
	request.ContentLength = int64(len(body))
	if len(body) != 0 {
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	request.TransferEncoding = nil
}

func Sign(privateKey ed25519.PrivateKey, tenant, node string, request *http.Request, body []byte, now time.Time) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize || !security.ID(tenant) || !security.ID(node) ||
		Machine(request.Method, request.URL) == "" {
		return "", errors.New("invalid hosted capability request")
	}
	nonce, err := security.RandomID()
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(body)
	value := claims{
		Version: 1, Tenant: tenant, Node: node, Method: request.Method, URI: request.URL.RequestURI(),
		Digest: hex.EncodeToString(digest[:]), Nonce: nonce, Expires: now.Add(capabilityLifetime).Unix(),
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	signature := ed25519.Sign(privateKey, payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

type Authorizer struct {
	ClusterKey ed25519.PublicKey
	Node       string
	mu         sync.Mutex
	used       map[string]int64
}

func (a *Authorizer) Authorize(request *http.Request, now time.Time) (string, error) {
	values := request.Header.Values(Header)
	if a == nil || len(a.ClusterKey) != ed25519.PublicKeySize || len(values) != 1 ||
		len(values[0]) > 16<<10 || Machine(request.Method, request.URL) == "" {
		return "", errors.New("invalid hosted capability")
	}
	encoded, encodedSig, ok := strings.Cut(values[0], ".")
	if !ok {
		return "", errors.New("invalid hosted capability")
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("invalid hosted capability")
	}
	signature, err := base64.RawURLEncoding.DecodeString(encodedSig)
	if err != nil || !ed25519.Verify(a.ClusterKey, payload, signature) {
		return "", errors.New("invalid hosted capability")
	}
	var value claims
	if err := json.Unmarshal(payload, &value); err != nil || value.Version != 1 || value.Node != a.Node ||
		!security.ID(value.Tenant) || !security.ID(value.Nonce) || value.Expires <= now.Unix() ||
		value.Expires > now.Add(capabilityLifetime+5*time.Second).Unix() || value.Method != request.Method ||
		value.URI != request.URL.RequestURI() {
		return "", errors.New("hosted capability scope mismatch")
	}
	if !a.consume(value.Nonce, value.Expires, now.Unix()) {
		return "", errors.New("hosted capability exhausted")
	}
	body, err := Body(request)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(body)
	if subtle.ConstantTimeCompare([]byte(value.Digest), []byte(hex.EncodeToString(digest[:]))) != 1 {
		return "", errors.New("hosted request body differs from capability")
	}
	WithBody(request, body)
	return value.Tenant, nil
}

func (a *Authorizer) consume(nonce string, expires, now int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.used == nil {
		a.used = make(map[string]int64)
	}
	for key, expiry := range a.used {
		if expiry <= now {
			delete(a.used, key)
		}
	}
	if a.used[nonce] != 0 || len(a.used) >= 8192 {
		return false
	}
	a.used[nonce] = expires
	return true
}

// HTTPSOrigin accepts an operator-controlled upstream origin without embedded
// credentials, path rewriting, or URL parameters.
func HTTPSOrigin(raw string) (*url.URL, error) {
	address, err := url.Parse(raw)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil ||
		address.RawQuery != "" || address.ForceQuery || address.Fragment != "" || address.RawPath != "" ||
		(address.Path != "" && address.Path != "/") {
		return nil, errors.New("invalid HTTPS origin")
	}
	address.Path = ""
	return address, nil
}
