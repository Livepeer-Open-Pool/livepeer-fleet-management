package service

import (
	_ "layers.example/m/internal/providers/clock"
	_ "layers.example/m/internal/servers/config"
	_ "layers.example/m/internal/servers/store"
	_ "layers.example/m/internal/usage/service" // want `layers: servers/service imports usage/service; across domains only the other domain's types may be imported`
	_ "layers.example/m/internal/usage/types"
)
