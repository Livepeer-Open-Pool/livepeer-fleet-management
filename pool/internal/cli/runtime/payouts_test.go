package runtime_test

import (
	"reflect"
	"strings"
	"testing"
)

func TestChangesTheSettingsAndReadsTheAuditLog(t *testing.T) {
	srv, asked := answering(t, map[string]string{
		"GET /v1/settings":       example(t, "settings"),
		"PUT /v1/settings":       `{"commission":"0.2","batches_need_approval":true}`,
		"GET /v1/audit":          example(t, "audit-page"),
		"GET /v1/audit?before=7": example(t, "audit-page.last"),
	})
	_, out, _ := run(t, srv, "operator-pool-token", "settings")
	mustSay(t, out, "Commission 0.15\n", "Batches need approval yes\n")
	if code, _, errs := run(t, srv, "operator-pool-token", "set-commission", "0.2"); code != 0 || errs != "" {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if code, _, errs := run(t, srv, "operator-pool-token", "set-approval", "off"); code != 0 || errs != "" {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if code, _, errs := run(t, srv, "operator-pool-token", "set-approval", "maybe"); code != 2 || !strings.Contains(errs, "usage") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	_, out, _ = run(t, srv, "operator-pool-token", "audit")
	mustSay(t, out, "SEQ WHEN WHO ACTION SUBJECT DETAIL\n", "7 2026-11-08 09:30 UTC api token settings.change settings commission 0.15 to 0.2\n",
		"older: openpool audit 7")
	run(t, srv, "operator-pool-token", "audit", "7")
	want := []request{
		{"GET", "/v1/settings", ""},
		{"GET", "/v1/settings", ""}, {"PUT", "/v1/settings", `{"commission":"0.2","batches_need_approval":true}`},
		{"GET", "/v1/settings", ""}, {"PUT", "/v1/settings", `{"commission":"0.15","batches_need_approval":false}`},
		{"GET", "/v1/audit", ""}, {"GET", "/v1/audit?before=7", ""},
	}
	if !reflect.DeepEqual(*asked, want) {
		t.Fatalf("asked %+v", *asked)
	}
}

func TestApprovesAndRetriesPayouts(t *testing.T) {
	waiting, approved := example(t, "payout"), example(t, "payout.approved")
	srv, asked := answering(t, map[string]string{
		"GET /v1/payouts":                                      `{"payouts":[` + waiting + `]}`,
		"GET /v1/payouts/2026-11-02":                           waiting,
		"PUT /v1/payouts/2026-11-02/lines/member:5b0e7d2a91c4": waiting,
		"POST /v1/payouts/2026-11-02/approve":                  approved,
		"POST /v1/payouts/2026-11-02/retry":                    approved,
		"GET /v1/payout-wallet":                                example(t, "payout-wallet"),
	})
	_, out, _ := run(t, srv, "operator-pool-token", "payouts")
	mustSay(t, out, "WEEK STATUS PAYING (ETH) LINES APPROVED PAID\n", "2026-11-02 waiting 0.085 1 \n")
	_, out, _ = run(t, srv, "operator-pool-token", "payout", "2026-11-02")
	mustSay(t, out, "The week of 2026-11-02: waiting, paying 0.085 of 0.425 ETH", "OWNER NAME ADDRESS AMOUNT (ETH) LINE PAYMENT TX\n",
		"member:5b0e7d2a91c4 Alice 0x8ba1f109551bD432803012645Ac136ddd64DBA72 0.085 included none \n")
	run(t, srv, "operator-pool-token", "exclude", "2026-11-02", "member:5b0e7d2a91c4")
	run(t, srv, "operator-pool-token", "include", "2026-11-02", "member:5b0e7d2a91c4")
	_, out, _ = run(t, srv, "operator-pool-token", "approve-payout", "2026-11-02")
	mustSay(t, out, "approved 2026-11-09 09:00 UTC by ops@open-pool.com")
	run(t, srv, "operator-pool-token", "retry", "2026-11-02")
	_, out, _ = run(t, srv, "operator-pool-token", "wallet")
	mustSay(t, out, "Address 0x2222222222222222222222222222222222222222\n", "Chain 42161\n", "Balance 0.5 ETH\n", "Owed 0.085 ETH\n")
	want := []request{
		{"GET", "/v1/payouts", ""}, {"GET", "/v1/payouts/2026-11-02", ""},
		{"PUT", "/v1/payouts/2026-11-02/lines/member:5b0e7d2a91c4", `{"included":false}`},
		{"PUT", "/v1/payouts/2026-11-02/lines/member:5b0e7d2a91c4", `{"included":true}`},
		{"POST", "/v1/payouts/2026-11-02/approve", ""}, {"POST", "/v1/payouts/2026-11-02/retry", ""}, {"GET", "/v1/payout-wallet", ""},
	}
	if !reflect.DeepEqual(*asked, want) {
		t.Fatalf("asked %+v", *asked)
	}
	for _, args := range [][]string{{"payout", "next"}, {"include", "2026-11-02"}, {"retry"}} {
		if code, _, errs := run(t, srv, "operator-pool-token", args...); code != 2 || !strings.Contains(errs, "usage") {
			t.Errorf("%v: exit %d: %s", args, code, errs)
		}
	}
}
