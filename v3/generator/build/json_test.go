package build

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/exoscale/egoscale/v3/generator/ir"
)

func TestJSONPreservation(t *testing.T) {
	b := newTestBuilder(t, schemasSpec(`    settings:
      type: object
      properties:
        delay:
          type: integer
        filters:
          type: array
          nullable: true
          items:
            type: string
        nested:
          type: object
          properties:
            value:
              type: integer
`))
	b.cfg.PreserveJSON = []string{"Settings"}
	f, err := b.Schemas("v3")
	require.NoError(t, err)
	st := decl(t, f, "Settings").(ir.Struct)
	require.True(t, st.PreserveJSON)
	require.Equal(t, ir.Named("int"), st.Fields[0].Type)
	require.True(t, st.Fields[1].OmitZero)
	require.False(t, st.Fields[1].OmitEmpty)
	require.True(t, decl(t, f, "SettingsNested").(ir.Struct).PreserveJSON)
	require.NoError(t, b.Check())
	b.cfg.PreserveJSON = []string{"Missing"}
	require.EqualError(t, b.Check(), "preserve JSON Missing: no such type in the spec")
}
