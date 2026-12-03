package build

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/exoscale/egoscale/v3/generator/ir"
)

const operationsSpec = `openapi: 3.1.0
info:
  title: test
  version: 1.0.0
paths:
  /foo:
    get:
      operationId: get-foo
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                type: object
                properties:
                  name:
                    type: string
        "400":
          description: Bad Request
          content:
            application/json:
              schema:
                type: object
                properties:
                  reason:
                    type: string
        "429":
          description: Rate limited
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/rate-limited'
        default:
          description: Unexpected
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/rate-limited'
    post:
      operationId: create-foo
      responses:
        "201":
          description: Created
          content:
            application/json:
              schema:
                type: object
                properties:
                  id:
                    type: string
  /foo/{id}:
    delete:
      operationId: delete-foo
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
            format: uuid
      responses:
        "204":
          description: No Content
  /zones:
    get:
      operationId: list-zones
      security: []
      parameters:
        - name: state
          in: query
          schema:
            type: string
            enum: [up, down]
        - name: limit
          in: query
          schema:
            type: integer
        - name: labels
          in: query
          style: deepObject
          schema:
            type: object
            additionalProperties:
              type: string
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                type: object
                properties:
                  zones:
                    type: array
                    items:
                      $ref: '#/components/schemas/zone'
components:
  schemas:
    rate-limited:
      type: object
      properties:
        retry_after:
          type: number
    zone:
      type: object
      properties:
        name:
          type: string
`

func buildOperations(t *testing.T) ir.File {
	t.Helper()

	b := newTestBuilder(t, operationsSpec)
	f, err := b.Operations("v3")
	require.NoError(t, err)

	return f
}

func TestOperationsResponseSchemas(t *testing.T) {
	names := declNames(buildOperations(t))
	require.Contains(t, names, "GetFooResponse")
	require.Contains(t, names, "GetFooResponse400")
	require.Contains(t, names, "CreateFooResponse201")
	require.NotContains(t, names, "GetFooResponse429")
	require.NotContains(t, names, "GetFooResponsedefault")
}

func TestOperationReturnAndErrors(t *testing.T) {
	f := buildOperations(t)

	get := decl(t, f, "GetFoo").(ir.Operation)
	require.Equal(t, ir.Pointer{Elem: ir.Named("GetFooResponse")}, get.Return)
	require.Equal(t, []ir.ErrorResponse{
		{Code: 400, Type: ir.Named("GetFooResponse400")},
		{Code: 429, Type: ir.Named("RateLimited")},
	}, get.ErrorResponses)

	create := decl(t, f, "CreateFoo").(ir.Operation)
	require.Equal(t, ir.Pointer{Elem: ir.Named("CreateFooResponse201")}, create.Return)

	del := decl(t, f, "DeleteFoo").(ir.Operation)
	require.Nil(t, del.Return)
	require.Nil(t, del.ErrorResponses)
	require.Equal(t, []ir.Param{{Name: "id", Type: ir.Named("UUID")}}, del.Params)
	require.Equal(t, "/foo/%v", del.Path)
	require.Equal(t, []string{"id"}, del.PathArgs)
	require.Equal(t, "DELETE", del.Method)
}

func TestOperationQueryOptsAndFindable(t *testing.T) {
	f := buildOperations(t)

	list := decl(t, f, "ListZones").(ir.Operation)
	require.True(t, list.Anonymous)
	require.False(t, decl(t, f, "GetFoo").(ir.Operation).Anonymous)
	require.Equal(t, "ListZonesOpt", list.QueryOpts)
	require.Equal(t, "/zones", list.Path)
	require.Nil(t, list.PathArgs)

	require.Equal(t, ir.QueryOpts{
		Type: "ListZonesOpt",
		Funcs: []ir.QueryOpt{
			{Func: "ListZonesWithState", Arg: "state", ArgType: ir.Named("ListZonesState"), Param: "state"},
			{Func: "ListZonesWithLimit", Arg: "limit", ArgType: ir.Named("int"), Param: "limit"},
			{Func: "ListZonesWithLabels", Arg: "labels", ArgType: ir.Named("ListZonesLabels"), Param: "labels", Style: "deepObject"},
		},
	}, decl(t, f, "ListZonesOpt"))

	var findable *ir.Findable
	for _, d := range f.Decls {
		if fd, ok := d.(ir.Findable); ok {
			findable = &fd
		}
	}
	require.Equal(t, &ir.Findable{
		ListType:  "ListZonesResponse",
		ListField: "Zones",
		ItemType:  "Zone",
		Param:     "name",
		Fields:    []string{"Name"},
	}, findable)
}

// deepObjectSpec returns a spec with one deepObject query param "filter"
// holding the given schema, plus a "labels" map component schema to reference.
func deepObjectSpec(paramSchema string) string {
	pad := strings.Repeat(" ", 12)
	indented := pad + strings.ReplaceAll(strings.TrimRight(paramSchema, "\n"), "\n", "\n"+pad)
	return `openapi: 3.1.0
info:
  title: test
  version: 1.0.0
paths:
  /foos:
    get:
      operationId: list-foos
      parameters:
        - name: filter
          in: query
          style: deepObject
          schema:
` + indented + `
      responses:
        "204":
          description: No Content
components:
  schemas:
    labels:
      type: object
      additionalProperties:
        type: string
`
}

func TestOperationDeepObjectQueryParamRequiresMapSchema(t *testing.T) {
	wantOpt := ir.QueryOpts{
		Type: "ListFoosOpt",
		Funcs: []ir.QueryOpt{
			{Func: "ListFoosWithFilter", Arg: "filter", ArgType: ir.Named("ListFoosFilter"), Param: "filter", Style: "deepObject"},
		},
	}

	t.Run("map schema is accepted", func(t *testing.T) {
		b := newTestBuilder(t, deepObjectSpec(`type: object
additionalProperties:
  type: string`))
		f, err := b.Operations("v3")
		require.NoError(t, err)
		require.Equal(t, wantOpt, decl(t, f, "ListFoosOpt"))
	})

	t.Run("referenced map schema is accepted", func(t *testing.T) {
		b := newTestBuilder(t, deepObjectSpec(`$ref: '#/components/schemas/labels'`))
		f, err := b.Operations("v3")
		require.NoError(t, err)
		require.Equal(t, wantOpt, decl(t, f, "ListFoosOpt"))
	})

	// Each of these shapes generates a non-map Go type, over which the
	// deepObject range of the queryopts template would not compile.
	for _, tc := range []struct {
		name   string
		schema string
		kind   string
	}{
		{"object with named properties generates a struct", "type: object\nproperties:\n  name:\n    type: string", "object"},
		{"oneOf union generates any", "oneOf:\n  - type: string\n  - type: object\n    additionalProperties:\n      type: string", ""},
		{"array", "type: array\nitems:\n  type: string", "array"},
		{"scalar", "type: string", "string"},
		{"enum", "type: string\nenum: [a, b]", "string"},
	} {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			b := newTestBuilder(t, deepObjectSpec(tc.schema))
			_, err := b.Operations("v3")
			require.ErrorContains(t, err, `query param filter: style deepObject requires a map schema (object with additionalProperties), got kind "`+tc.kind+`"`)
		})
	}
}

func TestOperationArrayOfReferencesBody(t *testing.T) {
	b := newTestBuilder(t, `openapi: 3.1.0
info:
  title: test
  version: 1.0.0
paths:
  /foo:
    post:
      operationId: create-foos
      requestBody:
        content:
          application/json:
            schema:
              type: array
              items:
                $ref: '#/components/schemas/foo'
      responses:
        "204":
          description: No Content
components:
  schemas:
    foo:
      type: string
`)
	_, err := b.Schemas("v3")
	require.NoError(t, err)
	f, err := b.Operations("v3")
	require.NoError(t, err)

	require.Equal(t, ir.Slice{Elem: ir.Named("Foo")}, decl(t, f, "CreateFoos").(ir.Operation).Body)
}

func TestFindableOnReferencedResponse(t *testing.T) {
	b := newTestBuilder(t, `openapi: 3.1.0
info:
  title: test
  version: 1.0.0
paths:
  /foo:
    get:
      operationId: list-foos
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/foo-list-response'
components:
  schemas:
    foo-list-response:
      type: object
      properties:
        foos:
          type: array
          items:
            type: object
            properties:
              name:
                type: string
`)
	_, err := b.Schemas("v3")
	require.NoError(t, err)
	f, err := b.Operations("v3")
	require.NoError(t, err)

	var findable *ir.Findable
	for _, d := range f.Decls {
		if fd, ok := d.(ir.Findable); ok {
			findable = &fd
		}
	}
	require.Equal(t, &ir.Findable{
		ListType:  "FooListResponse",
		ListField: "Foos",
		ItemType:  "FooListResponseFoos",
		Param:     "name",
		Fields:    []string{"Name"},
	}, findable)
}
