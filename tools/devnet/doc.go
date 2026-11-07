// Package devnet holds the test of the devnet image (dev/devnet): anvil with
// Livepeer's protocol contracts deployed and a stand-in ETH/USD feed, read
// with the pinned livepeer/node image's own chain commands. It needs Docker
// and runs under the devnet build tag:
//
//	make devnet
//
// which builds the image first. The image is LFM_DEVNET_IMAGE, lfm-devnet:local
// by default.
package devnet
