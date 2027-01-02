//go:build ignore

package main

import (
	"debug/pe"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 3 || len(os.Args) > 4 {
		fmt.Fprintln(os.Stderr, "usage: go run scripts/verify_windows_exe.go <exe> <386|amd64|arm64> [--headless]")
		os.Exit(2)
	}
	headless := false
	if len(os.Args) == 4 {
		if os.Args[3] != "--headless" {
			fmt.Fprintln(os.Stderr, "usage: go run scripts/verify_windows_exe.go <exe> <386|amd64|arm64> [--headless]")
			os.Exit(2)
		}
		headless = true
	}
	machines := map[string]uint16{
		"386":   pe.IMAGE_FILE_MACHINE_I386,
		"amd64": pe.IMAGE_FILE_MACHINE_AMD64,
		"arm64": pe.IMAGE_FILE_MACHINE_ARM64,
	}
	want, ok := machines[os.Args[2]]
	if !ok {
		fmt.Fprintf(os.Stderr, "unsupported Windows architecture: %s\n", os.Args[2])
		os.Exit(2)
	}
	file, err := pe.Open(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "opening %s as PE: %v\n", os.Args[1], err)
		os.Exit(1)
	}
	defer file.Close()
	if file.FileHeader.Machine != want {
		fmt.Fprintf(os.Stderr, "%s machine = %#x, want %#x\n", os.Args[1], file.FileHeader.Machine, want)
		os.Exit(1)
	}
	hasResource := false
	for _, section := range file.Sections {
		if section.Name == ".rsrc" && section.Size > 0 {
			hasResource = true
			break
		}
	}
	if !hasResource && !headless {
		fmt.Fprintf(os.Stderr, "%s is missing a non-empty .rsrc section (icon resources were not embedded)\n", os.Args[1])
		os.Exit(1)
	}
	if headless {
		fmt.Printf("%s: PE %s headless binary\n", os.Args[1], os.Args[2])
		return
	}
	fmt.Printf("%s: PE %s with .rsrc resource section\n", os.Args[1], os.Args[2])
}
