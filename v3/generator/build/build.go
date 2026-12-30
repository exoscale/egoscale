// Package build turns an OpenAPI v3 model into ir declarations.
// All the OpenAPI spec interpretation of the generator lives here.
package build

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/pb33f/libopenapi"
	"github.com/pb33f/libopenapi/datamodel"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"

	"github.com/exoscale/egoscale/v3/generator/config"
	"github.com/exoscale/egoscale/v3/generator/ir"
	"github.com/exoscale/egoscale/v3/generator/naming"
)

// Builder builds the declarations of the generated Go files from an OpenAPI model.
// Use one Builder for all the files of a Go package: they share one type namespace.
type Builder struct {
	model *v3.Document
	cfg   config.Config
	names *naming.Namer

	// declaredTypes maps each type name declared so far, in any file, to its spec origin.
	// It is only used to fail on a type declared twice.
	declaredTypes map[string]string
	// appliedRefOverrides are the config ref overrides used while building.
	appliedRefOverrides map[refOverride]bool
}

// Load parses an OpenAPI spec into a v3 model. The spec is OpenAPI 3.0,
// where properties next to a $ref are ignored: they are neither turned into
// allOf schemas (OpenAPI 3.1 behavior) nor merged into the referenced schema.
func Load(spec []byte) (*v3.Document, error) {
	c := datamodel.NewDocumentConfiguration()
	c.TransformSiblingRefs = false
	c.MergeReferencedProperties = false

	doc, err := libopenapi.NewDocumentWithConfiguration(spec, c)
	if err != nil {
		return nil, fmt.Errorf("load spec: %w", err)
	}
	model, err := doc.BuildV3Model()
	if err != nil {
		return nil, fmt.Errorf("build model: %w", err)
	}

	return &model.Model, nil
}

// New returns a Builder of the model.
func New(model *v3.Document, cfg config.Config) *Builder {
	return &Builder{
		model:         model,
		cfg:           cfg,
		names:         naming.New(cfg.Acronyms),
		declaredTypes: map[string]string{},

		appliedRefOverrides: map[refOverride]bool{},
	}
}

// refOverride is a config ref override: a reference within a Go type.
type refOverride struct {
	typeName, ref string
}

// Check returns an error for every config ref override that didn't apply,
// to keep the config in sync with the spec. Call it once all the files are built.
func (b *Builder) Check() error {
	var errs []error
	for _, typeName := range slices.Sorted(maps.Keys(b.cfg.RefOverrides)) {
		for _, ref := range slices.Sorted(maps.Keys(b.cfg.RefOverrides[typeName])) {
			if !b.appliedRefOverrides[refOverride{typeName, ref}] {
				errs = append(errs, fmt.Errorf("ref override %s %s: no such reference in the spec", typeName, ref))
			}
		}
	}
	for _, name := range b.cfg.PreserveJSON {
		if _, ok := b.declaredTypes[name]; !ok {
			errs = append(errs, fmt.Errorf("preserve JSON %s: no such type in the spec", name))
		}
	}

	return errors.Join(errs...)
}

// emit appends d to decls, the declarations of the file being built.
// It fails if a type d declares is already declared in the package.
func (b *Builder) emit(decls *[]ir.Decl, d ir.Decl, origin string) error {
	for _, name := range typeNames(d) {
		if prev, ok := b.declaredTypes[name]; ok {
			return fmt.Errorf("type %s from %s is already declared from %s", name, origin, prev)
		}
		b.declaredTypes[name] = origin
	}
	*decls = append(*decls, d)

	return nil
}

// typeNames returns the names of the types a declaration declares.
func typeNames(d ir.Decl) []string {
	switch d := d.(type) {
	case ir.TypeDef:
		return []string{d.Name}
	case ir.Enum:
		return []string{d.Name}
	case ir.Struct:
		return []string{d.Name}
	case ir.QueryOpts:
		return []string{d.Type}
	case ir.Constants:
		// Declared by render/constants.tmpl.
		return []string{"Endpoint"}
	case ir.Aliases:
		names := make([]string, 0, len(d.Aliases))
		for _, a := range d.Aliases {
			names = append(names, a.Name)
		}
		return names
	}

	return nil
}

// anonymous reports whether the spec marks op as available without
// credentials: an empty security requirement opts the operation out of the
// global security requirements. It is distinct from no security requirement
// at all, which inherits the global ones.
func anonymous(op *v3.Operation) bool {
	return op.Security != nil && len(op.Security) == 0
}
