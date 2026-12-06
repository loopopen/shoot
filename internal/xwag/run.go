// Package xwag rewrites swag output so integer enums become string constants.
package xwag

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SubCmd is the shoot subcommand name.
const SubCmd = "xswag"

// Usage is the flag summary printed by shoot.
const Usage = "[-strict] [swagger-dir]"

// Run scans enums under the current directory and rewrites Swagger files in
// swagger-dir. The default swagger-dir is ./docs.
func Run(args []string) error {
	fs := flag.NewFlagSet(SubCmd, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	strict := fs.Bool("strict", false, "fail when an integer enum has no generated string map")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("xswag accepts at most one directory")
	}
	docsDir := "./docs"
	if fs.NArg() == 1 {
		docsDir = fs.Arg(0)
	}
	return run(".", docsDir, *strict)
}

func run(sourceRoot, docsDir string, strict bool) error {
	defs, err := collect(sourceRoot, strict)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(docsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no swagger docs under %s", docsDir)
		}
		return err
	}
	found := false
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".go", ".json", ".yaml":
		default:
			continue
		}
		found = true
		path := filepath.Join(docsDir, entry.Name())
		if err := rewriteFile(path, defs); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("no swagger docs under %s", docsDir)
	}
	return nil
}
