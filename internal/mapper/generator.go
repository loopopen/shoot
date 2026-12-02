package mapper

import (
	_ "embed"
	"flag"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"github.com/loopopen/shoot/internal/shoot"
	"github.com/loopopen/shoot/internal/tools/logx"
	"golang.org/x/tools/go/packages"
)

// SubCmd is the shoot subcommand name.
const SubCmd = "map"

// Usage is the flag summary printed by shoot.
const Usage = "[-path=<path>] [-alias=<alias>] [-to=<DestType>] [-way=<->|<-|<->>] [-comment=<on|off|force>] [-gorm] [-i] [-type=<SrcType> | -file=<GoFile>] [dir] [-sep] [-v]"

const (
	dot  = "."
	star = "*"
	set  = "Set"
)

//go:embed mapper.tmpl
var tmplTxt string

// Generator holds the state of the analysis.
type Generator struct {
	*shoot.GeneratorBase
	flags                *Flags
	data                 *TmplData
	destPkg              *packages.Package
	mapperpkg            *packages.Package
	exportedFields       []*Field
	unexportedFields     []*Field
	destExportedFields   []*Field
	destUnexportedFields []*Field

	getsetMethods     []shoot.Func
	destGetSetMethods []shoot.Func

	srcPtrTypeMap   map[string]string
	destPtrTypeMap  map[string]string
	srcPathsMap     map[string][]string
	destPathsMap    map[string][]string
	mappingFuncList []shoot.Func

	writeSrcSet  shoot.Set[string]
	writeDestSet shoot.Set[string]
	readSrcMap   map[string]string
	writeSrcMap  map[string]string

	srcTagMap  map[string]string
	newShooter types.Type

	srcCtorParams  []*Field
	destCtorParams []*Field
	commentUpdates map[string]map[int]commentEdit
}

func New() *Generator {
	g := &Generator{
		GeneratorBase: shoot.NewGeneratorBase(SubCmd, tmplTxt),
	}
	return g
}

func (g *Generator) qualifier(pkg *types.Package) string {
	if pkg == nil {
		return ""
	}
	if pkg.Path() == g.Pkg().PkgPath {
		return ""
	}
	if pkg.Path() == g.destPkg.PkgPath {
		if g.flags.alias != "" {
			return g.flags.alias
		}
	}
	return pkg.Name()
}

func (g *Generator) ParseFlags() {
	sub := flag.NewFlagSet(SubCmd, flag.ExitOnError)
	path := sub.String("path", "", "destination package path to map to")
	alias := sub.String("alias", "", "destination package alias")
	destTypes := sub.String("to", "", "destination type names to map to (must align to -type)")
	var way Way
	sub.Var(&way, "way", "limit the mapping way(toonly/->, fromonly/<-, both/<->)")
	mark := sub.Bool("mark", true, "generate mark function ShootNew to implement the NewShooter interface")
	ic := sub.Bool("i", false, "enables case-insensitive field name matching")
	var comment Comment
	sub.Var(&comment, "comment", "copy destination field comments to source fields (on, off, force)")
	gorm := sub.Bool("gorm", false, "copy destination field comments to source gorm tags")

	g.ParseCommonFlags(sub)

	if way == "" {
		way = WayBoth
	}
	if comment == "" {
		comment = CommentOn
	}
	if *gorm && comment == CommentOff {
		logx.Fatal("-gorm only works when -comment is enabled")
	}

	typNames := g.CommonFlags().TypeNames
	typMap := make(map[string]string)
	if len(typNames) == 0 {
		if *destTypes != "" {
			logx.Fatal("-to only works when -type used")
		}
	} else {
		destTypNames := strings.Split(*destTypes, ",")
		if *destTypes != "" && len(destTypNames) != len(typNames) {
			logx.Fatal("-to list must align to -type list")
		}
		if *destTypes == "" {
			for i, n := range typNames {
				typMap[n] = typNames[i]
			}
		} else {
			for i, n := range typNames {
				typMap[n] = destTypNames[i]
			}
		}
	}

	destDir := shoot.FixPath(*path)
	_, err := os.Stat(filepath.Join(g.CommonFlags().Dir, destDir))
	if err != nil && !os.IsExist(err) {
		logx.Fatalf("destination dir not exists: %s", destDir)
	}

	g.flags = &Flags{
		destDir:    destDir,
		destTypes:  typMap,
		alias:      *alias,
		way:        way,
		mark:       *mark,
		ignoreCase: *ic,
		comment:    comment,
		gorm:       *gorm,
	}
}

func (g *Generator) LoadPackage(patterns ...string) map[string]*packages.Package {
	dest := g.flags.destDir
	patterns = append(patterns, dest)
	pkgs := g.GeneratorBase.LoadPackage(patterns...)
	g.destPkg = pkgs[dest]
	return pkgs
}

func (g *Generator) loadMorePkgs(srcTypeName string) {
	g.mappingFuncList = nil
	mapperTypeName := g.loadTypeMapperPkg(srcTypeName)
	if mapperTypeName != "" {
		g.parseMapper(mapperTypeName)
	}
}

func (g *Generator) MakeData(srcTypeName string) (any, bool) {
	//will reload and reset all pkgs, call as early as possible
	g.loadMorePkgs(srcTypeName)

	g.data = NewTmplData(
		g.CommonFlags().CmdLine,
		g.CommonFlags().Version,
	)

	var destTypeName string
	if g.flags.destTypes != nil {
		if name, ok := g.flags.destTypes[srcTypeName]; ok {
			destTypeName = name
		}
	}
	if destTypeName == "" {
		destTypeName = srcTypeName
	}
	g.data.DestTypeName = destTypeName

	srcTyp := g.parseSrcFields(srcTypeName)
	if srcTyp == nil {
		logx.Fatalf("src type not exists: %s", srcTypeName)
	}
	destTyp := g.parseDestFields(destTypeName)
	if destTyp == nil {
		if g.IsTypeSpecified() {
			logx.Fatalf("dest type not exists: %s", destTypeName)
		} else {
			return nil, false
		}
	}

	g.parseCtors(srcTyp, destTyp, srcTypeName, destTypeName)
	g.parseMethods(srcTyp, destTyp, srcTypeName, destTypeName)
	g.parseManual(srcTyp, destTyp)

	g.makeCompatible()
	g.makeCtorMatch()
	g.makeTypeMismatch() //priority: mismatch > match
	g.makeTypeMatch()
	g.collectCommentUpdates()

	g.data.DestPkgName = g.destPkg.Name
	g.data.DestPkgPath = g.destPkg.PkgPath
	g.data.DestPkgAlias = g.flags.alias
	g.data.QualifiedDestTypeName = types.TypeString(destTyp, g.qualifier)
	g.data.IsToOnly = g.flags.way == WayToOnly
	g.data.IsFromOnly = g.flags.way == WayFromOnly
	g.data.Mark = g.flags.mark
	g.data.SetTypeName(srcTypeName)
	g.data.SetPackageName(g.Pkg().Name)

	g.makeReadWriteCheck()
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

func (g *Generator) testNode(srcType string, node ast.Node) bool {
	ts, ok := node.(*ast.TypeSpec)
	if !ok {
		return false
	}

	if srcType != "" && ts.Name.Name != srcType {
		return false
	}

	_, ok = ts.Type.(*ast.StructType) //empty struct is ok
	if !ok {
		return false
	}

	if srcType == "" && !ast.IsExported(ts.Name.Name) {
		return false
	}

	return true
}

func (g *Generator) readDestMap() map[string]string {
	return g.writeSrcMap
}

func (g *Generator) writeDestMap() map[string]string {
	return g.readSrcMap
}

func (g *Generator) newShooterIface() types.Type {
	if g.newShooter == nil {
		g.newShooter = makeNewShooterIface()
	}
	return g.newShooter
}

func makeNewShooterIface() types.Type {
	iface := types.NewInterfaceType(
		[]*types.Func{
			types.NewFunc(
				token.NoPos,
				nil,
				"ShootNew",
				types.NewSignatureType(nil, nil, nil, nil, nil, false),
			),
		},
		nil,
	).Complete()
	return iface
}
