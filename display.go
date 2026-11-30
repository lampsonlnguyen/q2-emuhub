package main

import (
	"os"
	"path/filepath"
	"strings"
)

func loadSelection(root string, gs []game) int {
	b, _ := os.ReadFile(filepath.Join(root, "q2-emuhub", "selected"))
	for i, g := range gs {
		if g.ID == strings.TrimSpace(string(b)) {
			return i
		}
	}
	return 0
}

func saveSelection(root, id string) {
	_ = os.WriteFile(filepath.Join(root, "q2-emuhub", "selected"), []byte(id), 0644)
}
