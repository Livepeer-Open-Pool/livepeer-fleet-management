// Package types holds what signing in reads: the "Sign-In with Ethereum"
// message a member's wallet signs, and the signer a signature recovers to.
package types

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

// ErrRefused means a sign-in was refused. It says no more, on purpose.
var ErrRefused = errors.New("the sign-in was refused")

// Message is a "Sign-In with Ethereum" message (EIP-4361): the fields the
// pool checks, and the statement and URI it keeps but does not check.
type Message struct {
	Domain    string
	Address   string
	Statement string
	URI       string
	Version   string
	ChainID   int
	Nonce     string
	IssuedAt  time.Time
	ExpiresAt time.Time // zero when the message sets no expiration time
}

const header = " wants you to sign in with your Ethereum account:"

// ParseMessage reads an EIP-4361 message. It is strict about the fields the
// pool checks and passes over the optional ones it does not use.
func ParseMessage(text string) (Message, error) {
	lines := strings.Split(text, "\n")
	if len(lines) < 7 || !strings.HasSuffix(lines[0], header) {
		return Message{}, errors.New("not a sign-in message")
	}
	m := Message{Domain: strings.TrimSuffix(lines[0], header), Address: lines[1]}
	if m.Domain == "" || strings.Contains(m.Domain, "://") {
		return Message{}, errors.New("the sign-in message names no plain domain")
	}
	if !common.IsHexAddress(m.Address) || lines[2] != "" {
		return Message{}, errors.New("the sign-in message names no address")
	}
	rest := lines[3:]
	if rest[0] != "" {
		// A statement, and the blank line that ends it.
		if len(rest) < 2 || rest[1] != "" {
			return Message{}, errors.New("the sign-in message's statement is not followed by a blank line")
		}
		m.Statement, rest = rest[0], rest[2:]
	} else {
		rest = rest[1:]
	}
	fields := map[string]string{}
	for _, line := range rest {
		if strings.HasPrefix(line, "- ") || line == "Resources:" {
			continue
		}
		key, value, ok := strings.Cut(line, ": ")
		if !ok {
			return Message{}, fmt.Errorf("the sign-in message's line %q is not a field", line)
		}
		if _, repeated := fields[key]; repeated {
			return Message{}, fmt.Errorf("the sign-in message repeats %q", key)
		}
		fields[key] = value
	}
	m.URI, m.Version, m.Nonce = fields["URI"], fields["Version"], fields["Nonce"]
	if m.URI == "" || m.Nonce == "" {
		return Message{}, errors.New("the sign-in message has no URI or no nonce")
	}
	var err error
	if m.ChainID, err = strconv.Atoi(fields["Chain ID"]); err != nil {
		return Message{}, errors.New("the sign-in message has no chain id")
	}
	if m.IssuedAt, err = time.Parse(time.RFC3339, fields["Issued At"]); err != nil {
		return Message{}, errors.New("the sign-in message has no time it was issued")
	}
	if value, ok := fields["Expiration Time"]; ok {
		if m.ExpiresAt, err = time.Parse(time.RFC3339, value); err != nil {
			return Message{}, errors.New("the sign-in message's expiration time is not a time")
		}
	}
	return m, nil
}

// RecoverSigner answers the address, in checksum form, whose key signed
// message with personal_sign (EIP-191).
func RecoverSigner(message, signature string) (string, error) {
	sig, err := hexutil.Decode(signature)
	if err != nil || len(sig) != crypto.SignatureLength {
		return "", errors.New("a signature is 65 bytes of hex")
	}
	sig = append([]byte(nil), sig...)
	// Wallets write 27 or 28 in the recovery byte; the library wants 0 or 1.
	if sig[crypto.RecoveryIDOffset] >= 27 {
		sig[crypto.RecoveryIDOffset] -= 27
	}
	if sig[crypto.RecoveryIDOffset] > 1 {
		return "", errors.New("the signature's recovery byte is not 27 or 28")
	}
	pub, err := crypto.SigToPub(accounts.TextHash([]byte(message)), sig)
	if err != nil {
		return "", errors.New("the signature recovers to no key")
	}
	return crypto.PubkeyToAddress(*pub).Hex(), nil
}
