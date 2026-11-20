package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Parse decodes a Compose file and checks it against what an agent accepts.
// It refuses anything that could reach outside the app's containers:
// privileged mode, the host's network or process space, added capabilities,
// devices, published ports and mounts of host paths are not keys this
// package knows, and unknown keys are refused; images must be pinned by
// digest; volumes and networks must be plain ones declared in the file; and
// every container must name its deployment and port, so the agent can route
// to it.
func Parse(data []byte) (*File, error) {
	var file File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("not an accepted compose file: %w", err)
	}
	if dec.More() {
		return nil, fmt.Errorf("not an accepted compose file: content after the document")
	}
	if file.Name != Project {
		return nil, fmt.Errorf("the project must be named %q, not %q", Project, file.Name)
	}
	if _, _, err := SplitNodeAddress(file.NodeAddress); file.NodeAddress != "" && err != nil {
		return nil, err
	}
	if file.AgentImage != "" && !agentImage.MatchString(file.AgentImage) {
		return nil, fmt.Errorf("%q is not an image for the agent", file.AgentImage)
	}
	for name := range file.Networks {
		if !identifier.MatchString(name) {
			return nil, fmt.Errorf("network %q is not a plain name", name)
		}
	}
	for name := range file.Volumes {
		if !identifier.MatchString(name) {
			return nil, fmt.Errorf("volume %q is not a plain name", name)
		}
	}
	deployments := map[string]bool{}
	for name, service := range file.Services {
		if err := checkService(&file, name, service); err != nil {
			return nil, err
		}
		d := service.Labels[DeploymentLabel]
		if deployments[d] {
			return nil, fmt.Errorf("two services serve deployment %q", d)
		}
		deployments[d] = true
	}
	return &file, nil
}

func checkService(file *File, name string, service Service) error {
	if !identifier.MatchString(name) {
		return fmt.Errorf("service %q is not a plain name", name)
	}
	if !pinnedImage.MatchString(service.Image) {
		return fmt.Errorf("service %s: image %q is not pinned by digest", name, service.Image)
	}
	if service.Restart != "unless-stopped" && service.Restart != "no" && service.Restart != "on-failure" {
		return fmt.Errorf("service %s: restart policy %q is not accepted", name, service.Restart)
	}
	if service.ShmSize != "" && !shmSize.MatchString(service.ShmSize) {
		return fmt.Errorf("service %s: shared memory size %q is not accepted", name, service.ShmSize)
	}
	if !identifier.MatchString(service.Labels[DeploymentLabel]) {
		return fmt.Errorf("service %s: label %s must name its deployment", name, DeploymentLabel)
	}
	if port, err := strconv.Atoi(service.Labels[PortLabel]); err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("service %s: label %s must be a port from 1 to 65535", name, PortLabel)
	}
	if len(service.Networks) == 0 {
		return fmt.Errorf("service %s: is on no network of this file", name)
	}
	for _, network := range service.Networks {
		if _, declared := file.Networks[network]; !declared {
			return fmt.Errorf("service %s: network %q is not declared in the file", name, network)
		}
	}
	for _, mount := range service.Volumes {
		volume, path, ok := strings.Cut(mount, ":")
		if _, declared := file.Volumes[volume]; !ok || !declared {
			return fmt.Errorf("service %s: %q does not mount a volume declared in the file", name, mount)
		}
		if !strings.HasPrefix(path, "/") || strings.Contains(path, ":") {
			return fmt.Errorf("service %s: %q must mount at an absolute path, with no options", name, mount)
		}
	}
	if service.Deploy != nil {
		for _, device := range service.Deploy.Resources.Reservations.Devices {
			if device.Driver != "nvidia" || len(device.Capabilities) != 1 || device.Capabilities[0] != "gpu" {
				return fmt.Errorf("service %s: only NVIDIA GPUs may be reserved", name)
			}
			switch count := device.Count.(type) {
			case string:
				if count != "all" {
					return fmt.Errorf("service %s: GPU count %q is not accepted", name, count)
				}
			case float64:
				if count < 1 || count != float64(int(count)) {
					return fmt.Errorf("service %s: GPU count %v is not accepted", name, count)
				}
			default:
				return fmt.Errorf("service %s: GPU count is missing", name)
			}
		}
	}
	return nil
}
