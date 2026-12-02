package bsontools

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"math/big"
	"slices"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// EqualOption modifies how Equal and EqualValues compare BSON.
type EqualOption interface {
	apply(*equalConfig)
}

type equalConfig struct {
	ignoreFieldOrder     bool
	collapseNumericTypes bool
}

type ignoreFieldOrderOption struct{}

func (ignoreFieldOrderOption) apply(cfg *equalConfig) {
	cfg.ignoreFieldOrder = true
}

// IgnoreFieldOrder makes documents at any depth compare equal regardless of
// field order. Array element order always matters. Duplicate field names are
// compared in their original relative order.
func IgnoreFieldOrder() EqualOption {
	return ignoreFieldOrderOption{}
}

type collapseNumericTypesOption struct{}

func (collapseNumericTypesOption) apply(cfg *equalConfig) {
	cfg.collapseNumericTypes = true
}

// CollapseNumericTypes compares int32, int64, double, and decimal128 values
// by numeric value rather than by type and bytes. Under this option NaN equals
// NaN (of either floating-point type), and 0 equals -0.
func CollapseNumericTypes() EqualOption {
	return collapseNumericTypesOption{}
}

// Equal reports whether two BSON documents are equal per the given options.
// With no options this is byte-for-byte equality.
//
// Code-with-scope values are always compared byte-for-byte. Inputs are only
// validated as far as needed to compare them, so malformed input may yield a
// result rather than an error.
func Equal[D ~[]byte](a, b D, opts ...EqualOption) (bool, error) {
	if bytes.Equal(a, b) {
		return true, nil
	}

	cfg := newEqualConfig(opts)
	if cfg == (equalConfig{}) {
		return false, nil
	}

	return equalDocuments(bson.Raw(a), bson.Raw(b), cfg)
}

// EqualValues is like Equal but compares individual BSON values.
func EqualValues(a, b bson.RawValue, opts ...EqualOption) (bool, error) {
	return equalValues(a, b, newEqualConfig(opts))
}

func newEqualConfig(opts []EqualOption) equalConfig {
	var cfg equalConfig
	for _, opt := range opts {
		opt.apply(&cfg)
	}

	return cfg
}

func equalValues(a, b bson.RawValue, cfg equalConfig) (bool, error) {
	if a.Type == b.Type && bytes.Equal(a.Value, b.Value) {
		return true, nil
	}

	if cfg == (equalConfig{}) {
		return false, nil
	}

	if cfg.collapseNumericTypes && isNumericType(a.Type) && isNumericType(b.Type) {
		return equalNumbers(a, b)
	}

	if a.Type != b.Type {
		return false, nil
	}

	return equalContainers(a, b, cfg)
}

func equalContainers(a, b bson.RawValue, cfg equalConfig) (bool, error) {
	switch a.Type {
	case bson.TypeEmbeddedDocument:
		return equalSubDocuments(a, b, cfg)
	case bson.TypeArray:
		return equalArrays(a, b, cfg)
	default:
		return false, nil
	}
}

func equalSubDocuments(a, b bson.RawValue, cfg equalConfig) (bool, error) {
	aDoc, ok := a.DocumentOK()
	if !ok {
		return false, fmt.Errorf("invalid embedded document: %v", a)
	}

	bDoc, ok := b.DocumentOK()
	if !ok {
		return false, fmt.Errorf("invalid embedded document: %v", b)
	}

	return equalDocuments(aDoc, bDoc, cfg)
}

func equalDocuments(a, b bson.Raw, cfg equalConfig) (bool, error) {
	aFields, err := documentFields(a)
	if err != nil {
		return false, err
	}

	bFields, err := documentFields(b)
	if err != nil {
		return false, err
	}

	if len(aFields) != len(bFields) {
		return false, nil
	}

	if cfg.ignoreFieldOrder {
		sortFieldsByName(aFields)
		sortFieldsByName(bFields)
	}

	for i := range aFields {
		if aFields[i].name != bFields[i].name {
			return false, nil
		}

		eq, err := equalValues(aFields[i].value, bFields[i].value, cfg)
		if err != nil || !eq {
			return false, err
		}
	}

	return true, nil
}

type field struct {
	name  string
	value bson.RawValue
}

func documentFields(doc bson.Raw) ([]field, error) {
	els, err := doc.Elements()
	if err != nil {
		return nil, fmt.Errorf("reading document elements: %w", err)
	}

	fields := make([]field, len(els))
	for i, el := range els {
		fields[i] = field{name: el.Key(), value: el.Value()}
	}

	return fields, nil
}

func sortFieldsByName(fields []field) {
	slices.SortStableFunc(fields, func(a, b field) int {
		return cmp.Compare(a.name, b.name)
	})
}

func equalArrays(a, b bson.RawValue, cfg equalConfig) (bool, error) {
	aVals, err := arrayValues(a)
	if err != nil {
		return false, err
	}

	bVals, err := arrayValues(b)
	if err != nil {
		return false, err
	}

	if len(aVals) != len(bVals) {
		return false, nil
	}

	for i := range aVals {
		eq, err := equalValues(aVals[i], bVals[i], cfg)
		if err != nil || !eq {
			return false, err
		}
	}

	return true, nil
}

func arrayValues(rv bson.RawValue) ([]bson.RawValue, error) {
	arr, ok := rv.ArrayOK()
	if !ok {
		return nil, fmt.Errorf("invalid array: %v", rv)
	}

	vals, err := arr.Values()
	if err != nil {
		return nil, fmt.Errorf("reading array values: %w", err)
	}

	return vals, nil
}

func isNumericType(t bson.Type) bool {
	switch t {
	case bson.TypeInt32, bson.TypeInt64, bson.TypeDouble, bson.TypeDecimal128:
		return true
	default:
		return false
	}
}

func equalNumbers(a, b bson.RawValue) (bool, error) {
	if a.Type == bson.TypeDecimal128 || b.Type == bson.TypeDecimal128 {
		return equalNumbersExactly(a, b)
	}

	aIsDouble := a.Type == bson.TypeDouble
	bIsDouble := b.Type == bson.TypeDouble

	if !aIsDouble && !bIsDouble {
		return equalIntegers(a, b)
	}

	if aIsDouble && bIsDouble {
		return equalDoubles(a, b)
	}

	if aIsDouble {
		a, b = b, a
	}

	return equalIntegerAndDouble(a, b)
}

func equalIntegers(a, b bson.RawValue) (bool, error) {
	aInt, ok := a.AsInt64OK()
	if !ok {
		return false, fmt.Errorf("invalid %s value: %v", a.Type, a)
	}

	bInt, ok := b.AsInt64OK()
	if !ok {
		return false, fmt.Errorf("invalid %s value: %v", b.Type, b)
	}

	return aInt == bInt, nil
}

func equalDoubles(a, b bson.RawValue) (bool, error) {
	aF, ok := a.DoubleOK()
	if !ok {
		return false, fmt.Errorf("invalid double value: %v", a)
	}

	bF, ok := b.DoubleOK()
	if !ok {
		return false, fmt.Errorf("invalid double value: %v", b)
	}

	return aF == bF || (math.IsNaN(aF) && math.IsNaN(bF)), nil
}

// Converting the int64 to float64 would lose precision above 2^53, so this
// instead checks whether the double is an integer that fits in an int64.
func equalIntegerAndDouble(i, d bson.RawValue) (bool, error) {
	iVal, ok := i.AsInt64OK()
	if !ok {
		return false, fmt.Errorf("invalid %s value: %v", i.Type, i)
	}

	dVal, ok := d.DoubleOK()
	if !ok {
		return false, fmt.Errorf("invalid double value: %v", d)
	}

	// -2^63 and 2^63 are exactly representable as doubles.
	if dVal != math.Trunc(dVal) || dVal < math.MinInt64 || dVal >= -math.MinInt64 {
		return false, nil
	}

	return int64(dVal) == iVal, nil
}

type numberClass int

const (
	numberFinite numberClass = iota
	numberNaN
	numberPosInf
	numberNegInf
)

func equalNumbersExactly(a, b bson.RawValue) (bool, error) {
	aClass, aRat, err := toRat(a)
	if err != nil {
		return false, err
	}

	bClass, bRat, err := toRat(b)
	if err != nil {
		return false, err
	}

	if aClass != numberFinite || bClass != numberFinite {
		return aClass == bClass, nil
	}

	return aRat.Cmp(bRat) == 0, nil
}

// toRat returns the number's class and, for finite numbers, its exact value.
func toRat(rv bson.RawValue) (numberClass, *big.Rat, error) {
	switch rv.Type {
	case bson.TypeDecimal128:
		return decimalToRat(rv)
	case bson.TypeDouble:
		return doubleToRat(rv)
	default:
		i, ok := rv.AsInt64OK()
		if !ok {
			return 0, nil, fmt.Errorf("invalid %s value: %v", rv.Type, rv)
		}

		return numberFinite, new(big.Rat).SetInt64(i), nil
	}
}

func decimalToRat(rv bson.RawValue) (numberClass, *big.Rat, error) {
	d, ok := rv.Decimal128OK()
	if !ok {
		return 0, nil, fmt.Errorf("invalid decimal128 value: %v", rv)
	}

	if d.IsNaN() {
		return numberNaN, nil, nil
	}

	switch d.IsInf() {
	case 1:
		return numberPosInf, nil, nil
	case -1:
		return numberNegInf, nil, nil
	}

	coefficient, exp, err := d.BigInt()
	if err != nil {
		return 0, nil, fmt.Errorf("converting decimal128 %s to big.Int: %w", d, err)
	}

	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(exp))), nil)
	if exp >= 0 {
		return numberFinite, new(big.Rat).SetInt(coefficient.Mul(coefficient, scale)), nil
	}

	return numberFinite, new(big.Rat).SetFrac(coefficient, scale), nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}

	return n
}

func doubleToRat(rv bson.RawValue) (numberClass, *big.Rat, error) {
	f, ok := rv.DoubleOK()
	if !ok {
		return 0, nil, fmt.Errorf("invalid double value: %v", rv)
	}

	switch {
	case math.IsNaN(f):
		return numberNaN, nil, nil
	case math.IsInf(f, 1):
		return numberPosInf, nil, nil
	case math.IsInf(f, -1):
		return numberNegInf, nil, nil
	}

	return numberFinite, new(big.Rat).SetFloat64(f), nil
}
