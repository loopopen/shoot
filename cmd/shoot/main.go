package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/loopopen/shoot/internal/constructor"
	"github.com/loopopen/shoot/internal/enumer"
	"github.com/loopopen/shoot/internal/mapper"
	"github.com/loopopen/shoot/internal/restclient"
	"github.com/loopopen/shoot/internal/shoot"
	"github.com/loopopen/shoot/internal/swagfix"
	"github.com/loopopen/shoot/internal/tools/logx"
)

var subCmdMap = map[string]string{
	constructor.SubCmd: "[-opt] [-getset] [-json] [-exp] [-tagcase=<pascal|camel|snake|lower|upper>] [-sign=<prefix>] [-type=<Type> | -file=<GoFile>] [dir] [-sep] [-v]",
	enumer.SubCmd:      "[-bit] [-json] [-text] [-sql] [-gorm] [-case=<pascal|camel|snake|lower|upper>] [-type=<Type> | -file=<GoFile>] [dir] [-sep] [-v]",
	restclient.SubCmd:  "[-sign=<prefix>] [-type=<Type> | -file=<GoFile>] [dir] [-sep] [-v]",
	mapper.SubCmd:      "[-path=<path>] [-alias=<alias>] [-to=<DestType>] [-way=<->|<-|<->>] [-comment=<on|off|force>] [-gorm] [-i] [-type=<SrcType> | -file=<GoFile>] [dir] [-sep] [-v]",
	swagfix.SubCmd:     swagfix.Usage,
}

func main() {
	log.SetFlags(0)
	flag.Usage = func() {
		log.Println(`Usage: shoot <subcommand> [options]`)
		log.Println()
		log.Println(`These are all the sub commands supported as of now:`)
		log.Println()

		for _, sc := range []string{
			constructor.SubCmd,
			enumer.SubCmd,
			restclient.SubCmd,
			mapper.SubCmd,
			swagfix.SubCmd,
		} {
			log.Printf("%s %s\n", sc, subCmdMap[sc])
			log.Println()
		}

		flag.PrintDefaults()
	}
	flag.Parse()

	if len(flag.Args()) == 0 {
		flag.Usage()
		os.Exit(2)
	}

	subCmd := flag.Args()[0]

	if subCmd == "version" {
		fmt.Println(shoot.Version)
		os.Exit(0)
	}
	if subCmd == swagfix.SubCmd {
		if err := swagfix.Run(flag.Args()[1:]); err != nil {
			logx.Fatal(err)
		}
		return
	}
	g, ok := generatorFor(subCmd)
	if !ok {
		flag.Usage()
		os.Exit(2)
	}

	g.ParseFlags()
	g.LoadPackage()
	srcMap := g.Generate(g)
	dir := outputDir(g)
	var fileNames []string
	for fname, src := range srcMap {
		outPath := filepath.Join(dir, fname)
		notedownSrc(dir, outPath, src)
		fileNames = append(fileNames, outPath)
	}
	if updater, ok := g.(interface{ ApplySourceChanges() error }); ok {
		if err := updater.ApplySourceChanges(); err != nil {
			logx.Fatal(err)
		}
	}

	if len(srcMap) == 0 {
		logx.Warnf("nothing generated: [%s]", strings.Join(flag.Args(), " "))
		return
	}

	log.Printf("🎉 go generate successfully: [%s]\n", strings.Join(flag.Args(), " "))
	for _, fn := range fileNames {
		log.Printf("\t%s\n", fn)
	}

	err := g.Clean()
	if err != nil {
		logx.Fatal(err)
	}
}

func generatorFor(subCmd string) (shoot.Generator, bool) {
	switch subCmd {
	case constructor.SubCmd:
		return constructor.New(), true
	case enumer.SubCmd:
		return enumer.New(), true
	case restclient.SubCmd:
		return restclient.New(), true
	case mapper.SubCmd:
		return mapper.New(), true
	default:
		return nil, false
	}
}

func outputDir(g shoot.Generator) string {
	withDir, ok := g.(interface{ CommonFlags() *shoot.CommonFlags })
	if !ok || withDir.CommonFlags() == nil || withDir.CommonFlags().Dir == "" {
		return "."
	}
	return withDir.CommonFlags().Dir
}

func notedownSrc(dir, fileName string, src []byte) {
	// write to tmpfile first, in the same directory as the output
	tmpFile, err := os.CreateTemp(dir, fmt.Sprintf(".%s_", filepath.Base(fileName)))
	defer func() {
		if tmpFile != nil {
			_ = tmpFile.Close()
		}
	}()
	if err != nil {
		logx.Fatalf("creating temporary file for output: %s", err)
	}
	_, err = tmpFile.Write(src)
	if err != nil {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
		logx.Fatalf("writing output: %s", err)
	}
	tmpFile.Close()

	// rename tmpfile to output file
	err = os.Rename(tmpFile.Name(), fileName)
	if err != nil {
		logx.Fatalf("moving tempfile to output file: %s", err)
	}
}
