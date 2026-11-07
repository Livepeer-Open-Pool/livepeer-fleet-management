// What the devnet adds to the protocol's own deployment (tag Contracts): the
// stand-in ETH/USD feed, at 2,000 USD an ether, and an unpaused Controller.
import {HardhatRuntimeEnvironment} from "hardhat/types"
import {DeployFunction} from "hardhat-deploy/types"

const func: DeployFunction = async function(hre: HardhatRuntimeEnvironment) {
    const {deployments, getNamedAccounts, ethers} = hre
    const {deployer} = await getNamedAccounts()

    await deployments.deploy("DevnetPriceFeed", {
        from: deployer,
        args: [200000000000], // 2,000.00000000 USD, at the feed's 8 decimals
        log: true
    })

    const controller = await ethers.getContractAt("Controller", (await deployments.get("Controller")).address)
    if (await controller.paused()) {
        await (await controller.unpause()).wait()
    }
}

// Run once the protocol's own deployment (tag Contracts) is done.
func.tags = ["Devnet"]
export default func
