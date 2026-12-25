// Package hub contains the plugin's view of the hub's request contract. The
// signed context token is verified here rather than trusting the unsigned
// X-Ainsel-Context header: the header is retained only for plugins which have
// not opted into the 1.2 caller-context contract.
package hub

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/golang-jwt/jwt/v5"

	pluginapi "github.com/ainsel-project/ainsel/shared/api/plugin"
)

const (
	// ContextTokenHeader is the header carrying the signed caller context.
	ContextTokenHeader = "X-Ainsel-Context-Token"
	// ContextTokenIssuer is the issuer the hub signs with.
	ContextTokenIssuer = "ainsel-hub"
	// ContextTokenClockSkew is the allowed difference between the hub's and
	// the plugin's clocks when checking exp.
	ContextTokenClockSkew = 5 * time.Second
	// DefaultContextKeyDir is where the chart mounts the key Secret.
	DefaultContextKeyDir = "/etc/ainsel/plugin-key"
)

// Errors returned while verifying a caller-context token. They deliberately do
// not contain token or key material, since either could end up in a log.
var (
	ErrNoKey        = errors.New("no plugin context signing key")
	ErrInvalidToken = errors.New("invalid context token")
)

// Key is one caller-context signing key. ID is the key id (kid), and Secret is
// the raw key material. The file bytes are used directly; they are not hex
// decoded a second time.
type Key struct {
	ID     string
	Secret []byte
}

// NewKey validates key material and derives its kid. The hub and the operator
// use the first 16 bytes of the SHA-256 digest as the kid.
func NewKey(material []byte) (*Key, error) {
	if len(material) < pluginapi.MinKeyBytes {
		return nil, fmt.Errorf("%w: key material is shorter than %d bytes", ErrNoKey, pluginapi.MinKeyBytes)
	}
	sum := sha256.Sum256(material)
	return &Key{
		ID:     hex.EncodeToString(sum[:16]),
		Secret: append([]byte(nil), material...),
	}, nil
}

// ContextVerifier verifies tokens for one plugin using the current and
// previous files in KeyDir. It reads the files for every verification so a
// rotated Secret does not require a pod restart.
type ContextVerifier struct {
	PluginID string
	KeyDir   string

	now func() time.Time
}

// NewContextVerifier builds a verifier for pluginID. keyDir is optional; when
// omitted (or empty), the chart's standard mount path is used.
func NewContextVerifier(pluginID string, keyDir ...string) *ContextVerifier {
	dir := DefaultContextKeyDir
	if len(keyDir) > 0 && keyDir[0] != "" {
		dir = keyDir[0]
	}
	return &ContextVerifier{PluginID: pluginID, KeyDir: dir, now: time.Now}
}

// Verify verifies token for the verifier's plugin and returns its claims.
func (v *ContextVerifier) Verify(token string) (*Caller, error) {
	keys, err := v.keys()
	if err != nil {
		return nil, err
	}
	return verifyContextToken(v.PluginID, token, keys, v.now)
}

// keys reads current and, when present and valid, previous from disk. A bad
// previous key is ignored: it must not take down an otherwise working plugin.
// Current is required because it is the key the hub normally signs with.
func (v *ContextVerifier) keys() ([]*Key, error) {
	currentRaw, err := os.ReadFile(filepath.Join(v.KeyDir, pluginapi.KeySlotCurrent))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoKey, err)
	}
	current, err := NewKey(currentRaw)
	if err != nil {
		return nil, err
	}
	keys := []*Key{current}

	previousRaw, err := os.ReadFile(filepath.Join(v.KeyDir, pluginapi.KeySlotPrevious))
	if err == nil {
		if previous, keyErr := NewKey(previousRaw); keyErr == nil {
			keys = append(keys, previous)
		}
	}
	return keys, nil
}

// VerifyContextToken verifies token against the supplied keys. It is kept
// separate from the file loader so callers with an already-loaded key set can
// use exactly the same contract.
func VerifyContextToken(pluginID, token string, keys []*Key) (*Caller, error) {
	return verifyContextToken(pluginID, token, keys, time.Now)
}

func verifyContextToken(pluginID, token string, keys []*Key, now func() time.Time) (*Caller, error) {
	if pluginID == "" || token == "" || len(keys) == 0 {
		return nil, fmt.Errorf("%w: missing token, plugin id, or key", ErrInvalidToken)
	}
	if now == nil {
		now = time.Now
	}

	byKid := make(map[string]*Key, len(keys))
	for _, key := range keys {
		if key != nil {
			byKid[key.ID] = key
		}
	}

	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(ContextTokenIssuer),
		jwt.WithAudience(pluginID),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(ContextTokenClockSkew),
		jwt.WithTimeFunc(now),
	)
	parsed, err := parser.Parse(token, func(token *jwt.Token) (any, error) {
		kid, _ := token.Header["kid"].(string)
		key, ok := byKid[kid]
		if !ok || key == nil {
			return nil, fmt.Errorf("%w: unknown kid", ErrInvalidToken)
		}
		return key.Secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("%w: unexpected claims type", ErrInvalidToken)
	}

	pluginIDClaim, _ := claims["pluginId"].(string)
	if pluginIDClaim != pluginID {
		return nil, fmt.Errorf("%w: pluginId does not match", ErrInvalidToken)
	}
	kind, _ := claims["kind"].(string)
	if !knownCallerKind(kind) {
		return nil, fmt.Errorf("%w: unknown kind", ErrInvalidToken)
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		return nil, fmt.Errorf("%w: empty subject", ErrInvalidToken)
	}

	caller := &Caller{PluginID: pluginIDClaim, Kind: kind, Sub: sub}
	if username, exists := claims["username"]; exists {
		value, ok := username.(string)
		if !ok {
			return nil, fmt.Errorf("%w: invalid username", ErrInvalidToken)
		}
		caller.Username = value
	}
	if raw, exists := claims["isAdmin"]; exists {
		value, ok := raw.(bool)
		if !ok {
			return nil, fmt.Errorf("%w: invalid isAdmin", ErrInvalidToken)
		}
		caller.IsAdmin = value
	}
	// Only a user can be an administrator. An agent or plugin token cannot
	// acquire admin privileges by setting this claim.
	if caller.Kind != "user" {
		caller.IsAdmin = false
	}
	if raw, exists := claims["invocationId"]; exists {
		value, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("%w: invalid invocationId", ErrInvalidToken)
		}
		caller.InvocationID = value
	}
	if raw, exists := claims["permissions"]; exists {
		items, ok := raw.([]any)
		if !ok {
			return nil, fmt.Errorf("%w: invalid permissions", ErrInvalidToken)
		}
		for _, item := range items {
			permission, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%w: invalid permission", ErrInvalidToken)
			}
			caller.Permissions = append(caller.Permissions, permission)
		}
	}
	if raw, exists := claims["groups"]; exists {
		items, ok := raw.([]any)
		if !ok {
			return nil, fmt.Errorf("%w: invalid groups", ErrInvalidToken)
		}
		for _, item := range items {
			group, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%w: invalid group", ErrInvalidToken)
			}
			var parsedGroup Group
			for field, destination := range map[string]*string{
				"id": &parsedGroup.ID, "name": &parsedGroup.Name, "role": &parsedGroup.Role,
			} {
				if value, exists := group[field]; exists {
					text, ok := value.(string)
					if !ok {
						return nil, fmt.Errorf("%w: invalid group", ErrInvalidToken)
					}
					*destination = text
				}
			}
			caller.Groups = append(caller.Groups, parsedGroup)
		}
	}
	return caller, nil
}

func knownCallerKind(kind string) bool {
	return kind == "user" || kind == "agent" || kind == "plugin"
}

// Wrap authenticates one protected HTTP handler. On success the verified
// caller and invocation are staged on the request context and the unsigned
// identity headers are removed. On failure it returns 401 without calling the
// handler, so there is no fallback to X-Ainsel-Context.
func (v *ContextVerifier) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, err := v.Verify(r.Header.Get(ContextTokenHeader))
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("{\"error\":\"invalid caller context\"}\n"))
			return
		}

		ctx := WithCaller(r.Context(), *caller)
		if invocationIDPattern.MatchString(caller.InvocationID) {
			ctx = WithInvocationID(ctx, caller.InvocationID)
		} else {
			ctx = WithInvocationID(ctx, "")
		}
		clone := r.Clone(ctx)
		clone.Header = r.Header.Clone()
		clone.Header.Del(contextHeader)
		clone.Header.Del(invocationHeader)
		clone.Header.Del(ContextTokenHeader)
		next.ServeHTTP(w, clone)
	})
}
