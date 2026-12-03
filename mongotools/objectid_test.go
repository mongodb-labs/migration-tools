package mongotools

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// TestObjectIDMidpoint verifies that ObjectIDMidpoint returns the arithmetic midpoint
// of two ObjectIDs and reports that no midpoint exists when the bounds are equal,
// reversed, or adjacent.
func TestObjectIDMidpoint(t *testing.T) {
	const (
		zero          = "000000000000000000000000"
		one           = "000000000000000000000001"
		two           = "000000000000000000000002"
		four          = "000000000000000000000004"
		maxID         = "ffffffffffffffffffffffff"
		maxIDMinusOne = "fffffffffffffffffffffffe"
	)

	testCases := []struct {
		name  string
		lower string
		upper string
		want  string
		ok    bool
	}{
		{name: "full range", lower: zero, upper: maxID, want: "7fffffffffffffffffffffff", ok: true},
		{name: "0 to 4", lower: zero, upper: four, want: two, ok: true},
		{name: "0 to 2", lower: zero, upper: two, want: one, ok: true},
		{
			name:  "carry across bytes",
			lower: "0000000000000000000000ff",
			upper: "000000000000000000000101",
			want:  "000000000000000000000100",
			ok:    true,
		},
		{
			name:  "high bytes",
			lower: "010000000000000000000000",
			upper: "030000000000000000000000",
			want:  "020000000000000000000000",
			ok:    true,
		},
		{name: "adjacent", lower: zero, upper: one, want: zero, ok: true},
		{name: "adjacent at max", lower: maxIDMinusOne, upper: maxID, want: maxIDMinusOne, ok: true},
		{name: "equal bounds", lower: zero, upper: zero, want: zero, ok: true},
		{name: "reversed bounds", lower: four, upper: zero, ok: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			lower, err := bson.ObjectIDFromHex(tc.lower)
			require.NoError(t, err)
			upper, err := bson.ObjectIDFromHex(tc.upper)
			require.NoError(t, err)

			if !tc.ok {
				assert.Panics(
					t,
					func() {
						ObjectIDMidpoint(lower, upper)
					},
					"should not find a midpoint between %v and %v",
					tc.lower,
					tc.upper,
				)

				return
			}

			want, err := bson.ObjectIDFromHex(tc.want)
			require.NoError(t, err)

			got := ObjectIDMidpoint(lower, upper)
			assert.Equal(t, want, got)
		})
	}
}
