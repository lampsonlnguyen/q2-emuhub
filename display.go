package main

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
)

// A 5 x 7 font; a rune it lacks is a space.
var glyphs = map[rune][7]uint8{
	'0': {14, 17, 19, 21, 25, 17, 14}, '1': {4, 12, 4, 4, 4, 4, 14}, '2': {14, 17, 1, 2, 4, 8, 31},
	'3': {30, 1, 1, 14, 1, 1, 30}, '4': {2, 6, 10, 18, 31, 2, 2}, '5': {31, 16, 16, 30, 1, 1, 30},
	'6': {14, 16, 16, 30, 17, 17, 14}, '7': {31, 1, 2, 4, 8, 8, 8}, '8': {14, 17, 17, 14, 17, 17, 14},
	'9': {14, 17, 17, 15, 1, 1, 14}, 'A': {14, 17, 17, 31, 17, 17, 17}, 'B': {30, 17, 17, 30, 17, 17, 30},
	'C': {14, 17, 16, 16, 16, 17, 14}, 'D': {30, 17, 17, 17, 17, 17, 30}, 'E': {31, 16, 16, 30, 16, 16, 31},
	'F': {31, 16, 16, 30, 16, 16, 16}, 'G': {14, 17, 16, 23, 17, 17, 14}, 'H': {17, 17, 17, 31, 17, 17, 17},
	'I': {14, 4, 4, 4, 4, 4, 14}, 'J': {7, 2, 2, 2, 18, 18, 12}, 'K': {17, 18, 20, 24, 20, 18, 17},
	'L': {16, 16, 16, 16, 16, 16, 31}, 'M': {17, 27, 21, 21, 17, 17, 17}, 'N': {17, 25, 21, 19, 17, 17, 17},
	'O': {14, 17, 17, 17, 17, 17, 14}, 'P': {30, 17, 17, 30, 16, 16, 16}, 'Q': {14, 17, 17, 17, 21, 18, 13},
	'R': {30, 17, 17, 30, 20, 18, 17}, 'S': {15, 16, 16, 14, 1, 1, 30}, 'T': {31, 4, 4, 4, 4, 4, 4},
	'U': {17, 17, 17, 17, 17, 17, 14}, 'V': {17, 17, 17, 17, 17, 10, 4}, 'W': {17, 17, 17, 21, 21, 21, 10},
	'X': {17, 17, 10, 4, 10, 17, 17}, 'Y': {17, 17, 10, 4, 4, 4, 4}, 'Z': {31, 1, 2, 4, 8, 16, 31},
	'-': {0, 0, 0, 31, 0, 0, 0}, '/': {1, 1, 2, 4, 8, 16, 16}, '.': {0, 0, 0, 0, 0, 12, 12},
	'%': {24, 25, 2, 4, 8, 19, 3}, ':': {0, 12, 12, 0, 12, 12, 0}, '(': {2, 4, 8, 8, 8, 4, 2},
	')': {8, 4, 2, 2, 2, 4, 8}, '?': {14, 17, 1, 2, 4, 0, 4},
}

// label centres s on row y at the given scale, smaller when it would not fit.
func label(im *image.RGBA, s string, y, scale int, c color.RGBA) {
	r := []rune(strings.ToUpper(s))
	w := im.Bounds().Dx()
	for scale > 1 && len(r)*6*scale > w-8 {
		scale--
	}
	if max := (w - 8) / 6; len(r) > max {
		r = r[:max]
	}
	x := (w - len(r)*6*scale) / 2
	for _, ch := range r {
		for j, bits := range glyphs[ch] {
			for i := 0; i < 5; i++ {
				if bits&(1<<uint(4-i)) == 0 {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						im.SetRGBA(x+i*scale+dx, y+j*scale+dy, c)
					}
				}
			}
		}
		x += 6 * scale
	}
}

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
