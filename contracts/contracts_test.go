package contracts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// decoders map an example's file prefix to its contract. The web package's
// tests read the same examples with the Zod schemas.
var decoders = map[string]func([]byte) (any, error){
	"agent":                    decode[Agent],
	"agent-list":               decode[AgentList],
	"deployment":               decode[Deployment],
	"deployment-list":          decode[DeploymentList],
	"deployment-test":          decode[DeploymentTest],
	"desired-state":            decode[DesiredState],
	"env-var":                  decode[EnvVar],
	"error":                    decode[Error],
	"instance":                 decode[Instance],
	"instance-hold":            decode[InstanceHold],
	"instance-capacity":        decode[InstanceCapacity],
	"instance-status":          decode[InstanceStatus],
	"new-server":               decode[NewServer],
	"new-operator":             decode[NewOperator],
	"operator-account":         decode[OperatorAccount],
	"operator-account-list":    decode[OperatorAccountList],
	"operator-token":           decode[OperatorToken],
	"signed-in":                decode[SignedIn],
	"server":                   decode[Server],
	"server-credential":        decode[ServerCredential],
	"server-deployments":       decode[ServerDeployments],
	"server-list":              decode[ServerList],
	"server-status":            decode[ServerStatus],
	"signing-key":              decode[SigningKey],
	"redemption":               decode[Redemption],
	"relay-config":             decode[RelayConfig],
	"relay-deployment":         decode[RelayDeployment],
	"relay-server":             decode[RelayServer],
	"relay-capacity":           decode[RelayCapacity],
	"relay-status":             decode[RelayStatus],
	"relay-test":               decode[RelayTest],
	"rollout":                  decode[Rollout],
	"rollout-instance":         decode[RolloutInstance],
	"rollout-list":             decode[RolloutList],
	"stream-check":             decode[StreamCheck],
	"test-header":              decode[TestHeader],
	"test-result":              decode[TestResult],
	"test-result-list":         decode[TestResultList],
	"usage-feed-entry":         decode[UsageFeedEntry],
	"usage-feed-page":          decode[UsageFeedPage],
	"usage-record":             decode[UsageRecord],
	"usage-report":             decode[UsageReport],
	"redemption-report":        decode[RedemptionReport],
	"owner-usage":              decode[OwnerUsage],
	"window":                   decode[Window],
	"window-list":              decode[WindowList],
	"batch-line":               decode[BatchLine],
	"batch":                    decode[Batch],
	"usage-summary":            decode[UsageSummary],
	"usage-summary-row":        decode[UsageSummaryRow],
	"value-check":              decode[ValueCheck],
	"wallet-nonce":             decode[WalletNonce],
	"wallet-sign-in":           decode[WalletSignIn],
	"operator-code-request":    decode[OperatorCodeRequest],
	"operator-sign-in":         decode[OperatorSignIn],
	"session":                  decode[Session],
	"terms":                    decode[Terms],
	"terms-in-force":           decode[TermsInForce],
	"new-terms":                decode[NewTerms],
	"client-error":             decode[ClientError],
	"declared-gpu":             decode[DeclaredGpu],
	"declared-server":          decode[DeclaredServer],
	"application-draft":        decode[ApplicationDraft],
	"application-message":      decode[ApplicationMessage],
	"new-application":          decode[NewApplication],
	"signed-terms":             decode[SignedTerms],
	"application":              decode[Application],
	"application-list":         decode[ApplicationList],
	"rejection":                decode[Rejection],
	"approval":                 decode[Approval],
	"member-server":            decode[MemberServer],
	"member-server-assignment": decode[MemberServerAssignment],
	"deployment-cap":           decode[DeploymentCap],
	"member":                   decode[Member],
	"member-server-state":      decode[MemberServerState],
	"member-server-state-list": decode[MemberServerStateList],
	"member-credential":        decode[MemberCredential],
	"server-request":           decode[ServerRequest],
	"server-request-list":      decode[ServerRequestList],
	"settings":                 decode[Settings],
	"audit-entry":              decode[AuditEntry],
	"audit-page":               decode[AuditPage],
	"member-list":              decode[MemberList],
	"ban":                      decode[Ban],
	"payout-line":              decode[PayoutLine],
	"payout":                   decode[Payout],
	"payout-list":              decode[PayoutList],
	"line-decision":            decode[LineDecision],
	"payout-wallet":            decode[PayoutWallet],
	"member-week":              decode[MemberWeek],
	"member-week-list":         decode[MemberWeekList],
	"test-part":                decode[TestPart],
	"test-file":                decode[TestFile],
	"test-file-list":           decode[TestFileList],
	"public-pool":              decode[PublicPool],
	"public-deployment":        decode[PublicDeployment],
	"public-deployment-list":   decode[PublicDeploymentList],
	"leader":                   decode[Leader],
	"leaderboard":              decode[Leaderboard],
}

func decode[T any](data []byte) (any, error) {
	var v T
	err := json.Unmarshal(data, &v)
	return v, err
}

// TestValidExamplesRoundTrip decodes each valid example and encodes it again,
// which must give back the same document.
func TestValidExamplesRoundTrip(t *testing.T) {
	seen := map[string]bool{}
	for _, path := range examples(t, "valid") {
		prefix, data := read(t, path)
		seen[prefix] = true
		t.Run(filepath.Base(path), func(t *testing.T) {
			value, err := decoders[prefix](data)
			if err != nil {
				t.Fatalf("a valid example must decode: %v", err)
			}
			again, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var want, got any
			_ = json.Unmarshal(data, &want)
			_ = json.Unmarshal(again, &got)
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("round trip changed the document:\nwant %s\ngot  %s", data, again)
			}
		})
	}
	for prefix := range decoders {
		if !seen[prefix] {
			t.Errorf("contract %s has no valid example in examples/valid", prefix)
		}
	}
}

func TestInvalidExamplesAreRefused(t *testing.T) {
	for _, path := range examples(t, "invalid") {
		prefix, data := read(t, path)
		t.Run(filepath.Base(path), func(t *testing.T) {
			_, err := decoders[prefix](data)
			if err == nil {
				t.Fatal("an invalid example must not decode")
			}
			t.Logf("refused: %v", err)
		})
	}
}

func examples(t *testing.T, kind string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("examples", kind, "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no %s examples: %v", kind, err)
	}
	return paths
}

// read returns the example's contract prefix (the name up to its first dot)
// and its content.
func read(t *testing.T, path string) (string, []byte) {
	t.Helper()
	prefix, _, _ := strings.Cut(filepath.Base(path), ".")
	if decoders[prefix] == nil {
		t.Fatalf("%s names no known contract; name examples <contract>[.<case>].json", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return prefix, data
}
