package bsontools

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type equalCase struct {
	name string
	a, b bson.D

	// Expected results for: no options, IgnoreFieldOrder, CollapseNumericTypes, and both.
	expect [4]bool
}

var equalOptionCombos = [4][]EqualOption{
	nil,
	{IgnoreFieldOrder()},
	{CollapseNumericTypes()},
	{IgnoreFieldOrder(), CollapseNumericTypes()},
}

var equalOptionComboNames = [4]string{
	"no options",
	"IgnoreFieldOrder",
	"CollapseNumericTypes",
	"IgnoreFieldOrder and CollapseNumericTypes",
}

func TestEqual(t *testing.T) {
	for _, c := range equalStructureCases() {
		runEqualCase(t, c)
	}

	for _, c := range equalNumericCases() {
		runEqualCase(t, c)
	}
}

func runEqualCase(t *testing.T, c equalCase) {
	t.Helper()

	aRaw, err := bson.Marshal(c.a)
	require.NoError(t, err, "marshal a for %#q", c.name)

	bRaw, err := bson.Marshal(c.b)
	require.NoError(t, err, "marshal b for %#q", c.name)

	for i, opts := range equalOptionCombos {
		optsName := equalOptionComboNames[i]

		eq, err := Equal(aRaw, bRaw, opts...)
		require.NoError(t, err, "%#q with %s", c.name, optsName)
		assert.Equal(t, c.expect[i], eq, "%#q with %s", c.name, optsName)

		eq, err = Equal(bRaw, aRaw, opts...)
		require.NoError(t, err, "%#q (reversed) with %s", c.name, optsName)
		assert.Equal(t, c.expect[i], eq, "%#q (reversed) with %s is symmetric", c.name, optsName)
	}
}

func equalStructureCases() []equalCase {
	nested := bson.D{{"x", 1}, {"y", bson.A{bson.D{{"p", 1}, {"q", 2}}, "s"}}}
	nestedReordered := bson.D{{"y", bson.A{bson.D{{"q", 2}, {"p", 1}}, "s"}}, {"x", 1}}

	return []equalCase{
		{"identical", bson.D{{"a", 1}, {"b", "x"}}, bson.D{{"a", 1}, {"b", "x"}}, all(true)},
		{"empty", bson.D{}, bson.D{}, all(true)},
		{"different value", bson.D{{"a", 1}}, bson.D{{"a", 2}}, all(false)},
		{"different key", bson.D{{"a", 1}}, bson.D{{"b", 1}}, all(false)},
		{"extra field", bson.D{{"a", 1}}, bson.D{{"a", 1}, {"b", 1}}, all(false)},
		{"string vs int", bson.D{{"a", "1"}}, bson.D{{"a", 1}}, all(false)},
		{
			"top-level order",
			bson.D{{"a", 1}, {"b", 2}},
			bson.D{{"b", 2}, {"a", 1}},
			[4]bool{false, true, false, true},
		},
		{
			"nested order, including in array elements",
			bson.D{{"n", nested}},
			bson.D{{"n", nestedReordered}},
			[4]bool{false, true, false, true},
		},
		{"array order", bson.D{{"a", bson.A{1, 2}}}, bson.D{{"a", bson.A{2, 1}}}, all(false)},
		{"array length", bson.D{{"a", bson.A{1}}}, bson.D{{"a", bson.A{1, 1}}}, all(false)},
		{
			"duplicate keys collapsed",
			bson.D{{"a", 1}, {"a", 2}},
			bson.D{{"a", 2}},
			all(false),
		},
		{
			"duplicate keys in different relative order",
			bson.D{{"a", 1}, {"a", 2}},
			bson.D{{"a", 2}, {"a", 1}},
			all(false),
		},
		{
			"order and numeric type both differ",
			bson.D{{"a", int32(1)}, {"b", bson.D{{"c", 2.0}, {"d", 3}}}},
			bson.D{{"b", bson.D{{"d", int64(3)}, {"c", 2}}}, {"a", 1.0}},
			[4]bool{false, false, false, true},
		},
	}
}

func equalNumericCases() []equalCase {
	collapsed := [4]bool{false, false, true, true}

	return []equalCase{
		numCase("int32 vs int64", int32(1), int64(1), collapsed),
		numCase("int vs integral double", int32(1), 1.0, collapsed),
		numCase("int vs fractional double", int64(1), 1.5, all(false)),
		numCase("int64 above 2^53 vs nearest double", int64(1<<53+1), float64(1<<53), all(false)),
		numCase("max int64 vs 2^63 double", int64(math.MaxInt64), math.Pow(2, 63), all(false)),
		numCase("min int64 vs -2^63 double", int64(math.MinInt64), -math.Pow(2, 63), collapsed),
		numCase("int vs NaN", int64(0), math.NaN(), all(false)),
		numCase("NaN vs NaN", math.NaN(), math.NaN(), all(true)),
		numCase("NaN vs other NaN bits", math.NaN(), math.Float64frombits(0x7ff8000000000000),
			collapsed),
		numCase("0 vs -0", 0.0, math.Copysign(0, -1), collapsed),
		numCase("int vs decimal", int32(100), mustDecimal("1E+2"), collapsed),
		numCase("int vs decimal with trailing zero", int64(1), mustDecimal("1.0"), collapsed),
		numCase("decimal vs decimal", mustDecimal("1.50"), mustDecimal("1.5"), collapsed),
		numCase("double vs exact decimal", 0.5, mustDecimal("0.5"), collapsed),
		numCase("double vs inexact decimal", 0.1, mustDecimal("0.1"), all(false)),
		numCase("decimal NaN vs double NaN", mustDecimal("NaN"), math.NaN(), collapsed),
		numCase("decimal Inf vs double Inf", mustDecimal("Infinity"), math.Inf(1), collapsed),
		numCase("decimal -Inf vs double Inf", mustDecimal("-Infinity"), math.Inf(1), all(false)),
		numCase("decimal NaN vs Inf", mustDecimal("NaN"), mustDecimal("Infinity"), all(false)),
		numCase("decimal -0 vs int 0", mustDecimal("-0"), int32(0), collapsed),
		numCase("int64 above 2^53 vs decimal", int64(1<<53+1), mustDecimal("9007199254740993"),
			collapsed),
		numCase("int64 above 2^53 vs off-by-one decimal", int64(1<<53+1),
			mustDecimal("9007199254740992"), all(false)),
		numCase("huge decimal vs double", mustDecimal("1E+6111"), math.Inf(1), all(false)),
		numCase("Inf vs Inf", math.Inf(1), math.Inf(1), all(true)),
		numCase("Inf vs -Inf", math.Inf(1), math.Inf(-1), all(false)),
		numCase("negative int32 vs int64", int32(-5), int64(-5), collapsed),
		numCase("numbers in array", bson.A{int32(1), 2.0}, bson.A{1.0, int64(2)}, collapsed),
		numCase("decimal vs string", mustDecimal("1"), "1", all(false)),
	}
}

func numCase(name string, a, b any, expect [4]bool) equalCase {
	return equalCase{name: name, a: bson.D{{"n", a}}, b: bson.D{{"n", b}}, expect: expect}
}

func all(v bool) [4]bool {
	return [4]bool{v, v, v, v}
}

func mustDecimal(s string) bson.Decimal128 {
	d, err := bson.ParseDecimal128(s)
	if err != nil {
		panic(err)
	}

	return d
}

func TestEqualValues(t *testing.T) {
	eq, err := EqualValues(ToRawValue(int32(7)), ToRawValue(7.0))
	require.NoError(t, err)
	assert.False(t, eq, "int32 and double differ without CollapseNumericTypes")

	eq, err = EqualValues(
		ToRawValue(int32(7)),
		ToRawValue(7.0),
		CollapseNumericTypes(),
	)
	require.NoError(t, err)
	assert.True(t, eq, "int32 and double are equal with CollapseNumericTypes")
}

func TestEqualInvalidDocument(t *testing.T) {
	valid, err := bson.Marshal(bson.D{{"a", 1}})
	require.NoError(t, err)

	invalid := bson.Raw{0x05, 0x00, 0x00}

	_, err = Equal(valid, invalid, IgnoreFieldOrder())
	assert.Error(t, err, "invalid document is reported as an error")
}
