//go:build !unix

package tex

import "os/exec"

func killGroup(*exec.Cmd) {}
