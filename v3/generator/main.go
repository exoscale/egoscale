package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/exoscale/egoscale/v3/generator/build"
	"github.com/exoscale/egoscale/v3/generator/config"
	"github.com/exoscale/egoscale/v3/generator/ir"
	"github.com/exoscale/egoscale/v3/generator/render"
)

//go:generate go run . ./source.yaml ../ v3

// configFile is relative to the working directory: go generate and the tests run in this one.
const configFile = "config.yaml"

func main() {
	if len(os.Args) <= 3 {
		fmt.Printf("%s <openAPI-spec.json|yaml> <path generation> <package name>\n", os.Args[0])
		return
	}
	openAPISpec := os.Args[1]
	genPathDir := os.Args[2]
	packageName := os.Args[3]

	if err := run(openAPISpec, genPathDir, packageName); err != nil {
		log.Fatal(err)
	}
}

func run(openAPISpec, genPathDir, packageName string) error {
	configYAML, err := os.ReadFile(configFile)
	if err != nil {
		return err
	}
	cfg, err := config.Parse(configYAML)
	if err != nil {
		return err
	}
	buf, err := os.ReadFile(openAPISpec)
	if err != nil {
		return err
	}

	model, err := build.Load(buf)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(genPathDir, os.ModePerm); err != nil {
		return err
	}

	// Render every file before writing any, not to leave a partially generated package.
	b := build.New(model, cfg)
	outputs := []struct {
		name  string
		build func(string) (ir.File, error)
		src   []byte
	}{
		{name: "schemas.go", build: b.Schemas},
		{name: "constants.go", build: b.Constants},
		{name: "operations.go", build: b.Operations},
		{name: "problems.go", build: b.Problems},
	}
	for i, o := range outputs {
		decls, err := o.build(packageName)
		if err != nil {
			return fmt.Errorf("%s: %w", o.name, err)
		}
		if outputs[i].src, err = source(o.name, decls); err != nil {
			return fmt.Errorf("%s: %w", o.name, err)
		}
	}

	if err := b.Check(); err != nil {
		return fmt.Errorf("config: %w", err)
	}

	for _, o := range outputs {
		if err := os.WriteFile(filepath.Join(genPathDir, o.name), o.src, 0o644); err != nil {
			return err
		}
	}

	return nil
}

// source renders the Go source of a file, also printing it unformatted
// when GENERATOR_DEBUG is its name without extension (e.g. GENERATOR_DEBUG=schemas).
func source(name string, decls ir.File) ([]byte, error) {
	if os.Getenv("GENERATOR_DEBUG") == strings.TrimSuffix(name, ".go") {
		src, err := render.Unformatted(decls)
		if err != nil {
			return nil, err
		}
		fmt.Println(string(src))
	}

	return render.Source(decls)
}
