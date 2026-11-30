package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// Like the firmware shelf, remove the entire hidden card-app directory.
func uninstallGame(ctx context.Context, root string, g game) error {
	if !idRE.MatchString(g.ID) || g.ID == hubID {
		return fmt.Errorf("invalid emulator id")
	}
	switch g.ID {
	case "coverflow", "downpic", "photos", "q2", "sldp", "tidal", "spotify", "rockbox", "themes":
		return fmt.Errorf("reserved id")
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	src := filepath.Join(root, "."+g.ID)
	st, e := os.Lstat(src)
	if e != nil {
		return e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || !installed(root, g) {
		return fmt.Errorf("not an installed emulator")
	}
	if e = os.RemoveAll(src); e != nil {
		return e
	}
	if e = os.Remove(versionPath(root, g)); e != nil && !os.IsNotExist(e) {
		return e
	}
	return nil
}
