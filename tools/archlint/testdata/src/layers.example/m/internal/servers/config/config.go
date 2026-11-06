package config

import (
	_ "layers.example/m/internal/servers/store" // want `layers: servers/config imports servers/store; a config package may import only types of its own domain`
	_ "layers.example/m/internal/servers/types"
)
