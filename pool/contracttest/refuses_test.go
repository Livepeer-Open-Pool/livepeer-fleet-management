//go:build contract

package contracttest

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// refuses says whether image, given env, refuses to start and says so,
// naming says: its container exits with an error having said it. A site that
// starts instead is told by what it says when it starts, serving, not by how
// long it has run, so a machine too busy to start a container quickly does
// not make a slow refusal look like a start. It answers what the container
// said, for a failure to show.
func refuses(t *testing.T, image string, env []string, says, serving string) (bool, string) {
	t.Helper()
	name := image + "-refusing-" + randomName(t)
	args := []string{"run", "--detach", "--name", name}
	for _, e := range env {
		args = append(args, "--env", e)
	}
	if out, err := exec.Command("docker", append(args, image)...).CombinedOutput(); err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	defer func() { _ = exec.Command("docker", "rm", "--force", name).Run() }()
	for deadline := time.Now().Add(2 * time.Minute); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
		if strings.Contains(string(logs), serving) {
			return false, string(logs)
		}
		state, err := exec.Command("docker", "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}}", name).Output()
		if err != nil {
			continue
		}
		if status, code, _ := strings.Cut(strings.TrimSpace(string(state)), " "); status == "exited" {
			logs, _ = exec.Command("docker", "logs", name).CombinedOutput()
			return code != "0" && strings.Contains(string(logs), says), string(logs)
		}
	}
	logs, _ := exec.Command("docker", "logs", name).CombinedOutput()
	return false, fmt.Sprintf("after two minutes it had neither started nor stopped:\n%s", logs)
}
