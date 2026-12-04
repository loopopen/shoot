// Package swagfix rewrites swag output so integer enums become string constants.
package swagfix

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/loopopen/shoot/internal/transfer"
)

// SubCmd is the shoot subcommand name.
const SubCmd = "swagger-enum"

// Usage is the flag summary printed by shoot.
const Usage = "[-case=<pascal|camel|snake|lower|upper>] [dir]"

// Run rewrites docs/swagger.yaml, docs/swagger.json and docs/docs.go under dir.
func Run(args []string) error {
	fs := flag.NewFlagSet(SubCmd, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var enumCase transfer.Case
	fs.Var(&enumCase, "case", "case style for enum strings, same as enum -case")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("swagger-enum accepts at most one directory")
	}
	root := "."
	if fs.NArg() == 1 {
		root = fs.Arg(0)
	}

	defs, err := collect(root, enumCase)
	if err != nil {
		return err
	}
	found := false
	for _, name := range []string{"docs/swagger.yaml", "docs/swagger.json", "docs/docs.go"} {
		path := filepath.Join(root, name)
		if _, err := os.Stat(path); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		found = true
		if err := rewriteFile(path, defs); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("no swagger docs under %s", root)
	}
	return nil
}
