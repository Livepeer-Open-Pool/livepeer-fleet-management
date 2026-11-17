// Package types holds what the redemption reader reads from the node's
// payments database.
package types

import (
	"math/big"
	"time"
)

// Migration is one migration the node applied to its payments database.
type Migration struct {
	Version  int
	Filename string
	SHA256   string
}

// Redemption is a winning ticket whose redemption the node counts as final.
type Redemption struct {
	// Sig is the ticket's signature, 0x-prefixed hex: it names the ticket.
	Sig          string
	FaceValueWei *big.Int
	Sender       string // the payer's address, as the node wrote it
	Recipient    string // the orchestrator address the ticket credited
	TxHash       string // the redemption's transaction; empty when the node found the ticket already used
	SettledAt    time.Time
}

// TestedMigrations are the migrations of the pinned node's payments database,
// the only set the reader was tested against.
var TestedMigrations = []Migration{
	{Version: 1, Filename: "001_initial.sql", SHA256: "02186f908213b9c9b41432e724691d72d721744b3feff9e8dc7c677921e4d0c6"},
	{Version: 2, Filename: "002_redemption_transactions.sql", SHA256: "2de819942e22a697c12b6a21b67a44f9ef2b6518f80f8bc65708dba6b109cfdd"},
	{Version: 3, Filename: "003_ticket_enqueue_time.sql", SHA256: "2151a98edb09677d3c66dee4b9346bc1eb6fa4b0ff4e288b37e7f557d2dba85b"},
	{Version: 4, Filename: "004_collateral_watermark.sql", SHA256: "36b1ec44e2edd3f290c96464d5fe098e5e56cd992a0914fc9a9b4f120b004642"},
	{Version: 5, Filename: "005_delivery_state.sql", SHA256: "fe4b087067b268333a09669866e92a9fa1497da989698f401de2547c02c218b9"},
}
