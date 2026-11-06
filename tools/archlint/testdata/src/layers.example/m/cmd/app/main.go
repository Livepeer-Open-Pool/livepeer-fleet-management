// Commands wire everything together, so they may import any package.
package main

import (
	_ "layers.example/m/internal/providers/clock"
	_ "layers.example/m/internal/servers/runtime"
	_ "layers.example/m/internal/servers/store"
	_ "layers.example/m/internal/usage/service"
)

func main() {}
