// SPDX-License-Identifier: MIT
pragma solidity 0.8.9;

// DevnetPriceFeed stands in for Chainlink's ETH/USD feed on the devnet: the
// node and its signer convert USD prices to wei with it. It answers a fixed
// price, observed at the latest block's time, so it is never stale while the
// chain mines, and every amount a test computes from it is exact.
contract DevnetPriceFeed {
    int256 public immutable answer;

    constructor(int256 _answer) {
        answer = _answer;
    }

    function decimals() external pure returns (uint8) {
        return 8;
    }

    // The node checks that its feed quotes ETH / USD, by this description.
    function description() external pure returns (string memory) {
        return "ETH / USD";
    }

    function version() external pure returns (uint256) {
        return 4;
    }

    function latestRoundData()
        external
        view
        returns (uint80 roundId, int256, uint256 startedAt, uint256 updatedAt, uint80 answeredInRound)
    {
        return (1, answer, block.timestamp, block.timestamp, 1);
    }
}
