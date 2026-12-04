package restclient

import (
	_ "embed"
	"flag"
	"go/ast"
	"go/types"

	"github.com/loopopen/shoot/internal/shoot"
)

// SubCmd is the shoot subcommand name.
const SubCmd = "rest"

// Usage is the flag summary printed by shoot.
const Usage = "[-sign=<prefix>] [-type=<Type> | -file=<GoFile>] [dir] [-sep] [-v]"

//go:embed restclient.tmpl
var tmplTxt string

type Generator struct {
	*shoot.GeneratorBase
	flags *Flags
	data  *TmplData
}

func New() *Generator {
	g := &Generator{
		GeneratorBase: shoot.NewGeneratorBase(SubCmd, tmplTxt),
	}
	return g
}

func (g *Generator) ParseFlags() {
	sub := flag.NewFlagSet(SubCmd, flag.ExitOnError)
	sign := sub.String("sign", shoot.Sign, "instruction sign")

	g.ParseCommonFlags(sub)
	g.flags = &Flags{sign: *sign}
}

func (g *Generator) MakeData(typeName string) (any, bool) {
	g.data = NewTmplData(
		g.CommonFlags().CmdLine,
		g.CommonFlags().Version,
	)
	g.cookClient(typeName)
	g.data.SetTypeName(typeName)
	g.data.SetPackageName(g.Pkg().Name)
	return g.data, false
}

func (g *Generator) ListTypes() []string {
	var typeNames []string
	for _, f := range g.Pkg().Syntax {
		if !g.TestFile(f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if !g.testNode("", n) {
				return true
			}

			ts, _ := n.(*ast.TypeSpec)
			typeNames = append(typeNames, ts.Name.Name)
			return false
		})
	}
	return typeNames
}

func (g *Generator) testNode(typeName string, node ast.Node) bool {
	ts, ok := node.(*ast.TypeSpec)
	if !ok {
		return false
	}

	if typeName != "" && ts.Name.Name != typeName {
		return false
	}

	iface, ok := ts.Type.(*ast.InterfaceType)
	if !ok {
		return false
	}

	for _, field := range iface.Methods.List {
		if len(field.Names) > 0 {
			continue
		}

		typ := g.Pkg().TypesInfo.Types[field.Type].Type
		named, ok := typ.(*types.Named)
		if !ok {
			continue
		}
		obj := named.Obj()
		if obj == nil || obj.Pkg() == nil {
			continue
		}
		if obj.Pkg().Path() == shoot.SelfPkgPath+"/rest" && obj.Name() == "Client" {
			return true
		}
	}
	return false
}
