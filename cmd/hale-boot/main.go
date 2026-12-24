// Command hale-boot makes the pictures of the boot screen and the boot menu from the tokens of brand.
//
//	hale-boot build DIR		writes DIR/plymouth and DIR/grub
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Hale-Linux/boot/internal/menu"
	"github.com/Hale-Linux/boot/internal/splash"
)

func main() {
	if len(os.Args) != 3 || os.Args[1] != "build" {
		fmt.Fprintln(os.Stderr, "usage: hale-boot build DIR")
		os.Exit(64)
	}
	if err := build(os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "hale-boot:", err)
		os.Exit(1)
	}
}

func build(dir string) error {
	for name, files := range map[string]func() (map[string][]byte, error){"plymouth": splash.Files, "grub": menu.Files} {
		f, err := files()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := write(filepath.Join(dir, name), f); err != nil {
			return err
		}
	}
	return nil
}

// write replaces a directory with these files.
func write(dir string, files map[string][]byte) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	for name, data := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
