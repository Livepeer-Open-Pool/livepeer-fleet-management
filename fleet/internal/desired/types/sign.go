package types

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Signed is what a server's agent is handed: the Compose file and fleet
// control's signature over it, the server it is for and when it was issued.
type Signed struct {
	ServerID string
	IssuedAt int64 // Unix seconds
	// Generation identifies the file: it changes when the file does.
	Generation string
	Compose    string
	// Signature is the base64 Ed25519 signature over the server, the time and
	// the file, in a string no other signature of the operator's key covers.
	Signature string
}

func signedBytes(serverID string, issuedAt int64, file string) []byte {
	return []byte("lfm-desired-state-v1\n" + serverID + "\n" + strconv.FormatInt(issuedAt, 10) + "\n" + file)
}

// Generation identifies a Compose file by its content.
func Generation(file []byte) string {
	sum := sha256.Sum256(file)
	return hex.EncodeToString(sum[:16])
}

// Sign signs file for the server.
func Sign(key ed25519.PrivateKey, serverID string, issuedAt time.Time, file []byte) Signed {
	signed := Signed{ServerID: serverID, IssuedAt: issuedAt.Unix(), Generation: Generation(file), Compose: string(file)}
	signed.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, signedBytes(serverID, signed.IssuedAt, signed.Compose)))
	return signed
}

// Verify checks that the holder of key issued signed, and returns the Compose
// file checked against what an agent accepts.
func Verify(key ed25519.PublicKey, signed Signed) (*File, error) {
	signature, err := base64.StdEncoding.DecodeString(signed.Signature)
	if err != nil || !ed25519.Verify(key, signedBytes(signed.ServerID, signed.IssuedAt, signed.Compose), signature) {
		return nil, errors.New("the compose file is not signed by the operator's key")
	}
	if signed.Generation != Generation([]byte(signed.Compose)) {
		return nil, errors.New("the compose file's generation does not match its content")
	}
	return Parse([]byte(signed.Compose))
}

// EncodePublicKey writes a public key the way an agent's config takes it.
func EncodePublicKey(key ed25519.PublicKey) string {
	return base64.RawURLEncoding.EncodeToString(key)
}

// ParsePublicKey reads a key written by EncodePublicKey.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, errors.New("the operator's key must be the 43 characters fleet control shows")
	}
	return ed25519.PublicKey(key), nil
}
