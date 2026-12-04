package swagfix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/loopopen/shoot/internal/transfer"
)

func TestCollectSkipsUnknowAndGeneratedFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "model", "enums")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := `package enums

type Action int32

const (
	ActionUnknow Action = iota // 未知
	ActionCreate               // 新增
	ActionUpdate               // 修改
)

type DimStatus int32

const (
	DimStatusEnabled  DimStatus = iota // 启用中
	DimStatusDisabled                  // 已停用
)
`
	if err := os.WriteFile(filepath.Join(dir, "enums.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	generated := `package enums

const _action_max = ActionUnknow | ActionCreate | ActionUpdate
`
	if err := os.WriteFile(filepath.Join(dir, "enums.shootenum.go"), []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}

	defs, err := collect(root, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, item := range defs {
		for _, value := range item.values {
			got[item.schema] = append(got[item.schema], value.value)
		}
	}
	if strings.Join(got["enums.Action"], ",") != "Create,Update" {
		t.Fatalf("Action = %v", got["enums.Action"])
	}
	if strings.Join(got["enums.DimStatus"], ",") != "Enabled,Disabled" {
		t.Fatalf("DimStatus = %v", got["enums.DimStatus"])
	}
}

func TestCollectAppliesCase(t *testing.T) {
	root := t.TempDir()
	src := `package enums

type MetricStatus int32

const (
	MetricStatusEnabled MetricStatus = iota
	MetricStatusDisabled
)
`
	if err := os.WriteFile(filepath.Join(root, "status.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	defs, err := collect(root, transfer.CaseSnake)
	if err != nil {
		t.Fatal(err)
	}
	if len(defs) != 1 || defs[0].values[0].value != "enabled" || defs[0].values[1].value != "disabled" {
		t.Fatalf("values = %+v", defs)
	}
}

func TestRunRewritesDocs(t *testing.T) {
	root := t.TempDir()
	src := `package enums

type Action int32

const (
	ActionUnknow Action = iota // 未知
	ActionCreate               // 新增
	ActionDelete               // 删除
)
`
	if err := os.WriteFile(filepath.Join(root, "enums.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := "definitions:\n  enums.Action:\n    enum:\n    - 3\n    - 0\n    format: int32\n    type: integer\n  example.Kept:\n    type: object\n"
	if err := os.WriteFile(filepath.Join(docs, "swagger.yaml"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{root}); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(docs, "swagger.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "int32") || !strings.Contains(string(text), "    - Create\n") {
		t.Fatalf("yaml = %s", text)
	}
	if !strings.Contains(string(text), "  example.Kept:\n") {
		t.Fatalf("following schema lost: %s", text)
	}
	if err := Run([]string{root}); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(filepath.Join(docs, "swagger.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(text) != string(again) {
		t.Fatal("rewrite is not stable")
	}
}
