//go:build !unix

package cmd

import "os/exec"

func prepareBoundCommand(c *exec.Cmd) {}
