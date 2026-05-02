package vm

import (
	"fmt"
	"path/filepath"
	"strings"
)

// requireFileSandbox returns an error if SandboxRoot is set and hostPath resolves outside that root.
func (vm *VM) requireFileSandbox(hostPath string) error {
	root := strings.TrimSpace(vm.SandboxRoot)
	if root == "" {
		return nil
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("sandbox root: %w", err)
	}
	pAbs, err := filepath.Abs(hostPath)
	if err != nil {
		return fmt.Errorf("sandbox path: %w", err)
	}
	rootAbs = filepath.Clean(rootAbs)
	pAbs = filepath.Clean(pAbs)
	rel, err := filepath.Rel(rootAbs, pAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path %q is outside sandbox root %q", hostPath, root)
	}
	return nil
}
