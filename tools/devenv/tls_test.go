package devenv_test

import (
	"bytes"
	"crypto/tls"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/devenv"
)

func TestTheRelaysCertificateIsMadeOnceForTheNameRelay(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := devenv.EnsureRelayTLS(dir); err != nil {
		t.Fatal(err)
	}
	certPEM, _ := os.ReadFile(filepath.Join(dir, devenv.RelayCertFile))
	keyPEM, _ := os.ReadFile(filepath.Join(dir, devenv.RelayKeyFile))
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("the certificate and key do not load: %v", err)
	}
	if !slices.Contains(pair.Leaf.DNSNames, "relay") || time.Now().After(pair.Leaf.NotAfter) {
		t.Fatalf("want a current certificate for relay, got %v until %v", pair.Leaf.DNSNames, pair.Leaf.NotAfter)
	}
	// Compose mounts the key into the relay's container with the file's own
	// mode, and the relay does not run as its owner, so the key is readable;
	// its directory is what keeps it private on the host.
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("the directory has mode %o; want 700", info.Mode().Perm())
	}
	if err := devenv.EnsureRelayTLS(dir); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(dir, devenv.RelayCertFile))
	if !bytes.Equal(again, certPEM) {
		t.Fatal("a second run replaced the certificate")
	}
}
