package render

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/exoscale/egoscale/v3/generator/ir"
)

func TestJSONPreservation(t *testing.T) {
	got := renderSource(t, ir.Struct{
		Name: "Settings", PreserveJSON: true,
		Fields: []ir.Field{{Name: "Filter", Type: ir.Slice{Elem: ir.Named("string")}, JSON: "filter", OmitZero: true}},
	})
	require.Contains(t, got, "jsonFields *jsonFields `json:\"-\"`")
	require.Contains(t, got, "`json:\"filter,omitzero\"`")
	require.Contains(t, got, "func (v Settings) MarshalJSON() ([]byte, error)")
	require.Contains(t, got, "return marshalJSONFields(plain(v), v.jsonFields)")
	require.Contains(t, got, "return unmarshalJSONFields(data, (*plain)(v), &v.jsonFields)")
}
