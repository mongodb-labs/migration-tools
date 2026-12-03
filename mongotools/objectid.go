package mongotools

import (
	"math/big"

	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// ObjectIDMidpoint returns the ObjectID halfway between low and high (rounded
// down). low must not exceed high.
func ObjectIDMidpoint(low, high bson.ObjectID) bson.ObjectID {
	dist := objectIDDistance(low, high)

	lo.Assertf(
		dist.Sign() >= 0,
		"objectIDMidpoint: lo (%v) must not exceed hi (%v)",
		low,
		high,
	)

	dist.Rsh(dist, 1)

	return bigToObjectID(dist.Add(dist, objectIDToBig(low)))
}

// objectIDToBig interprets an ObjectID as a 96-bit big-endian unsigned
// integer. This preserves the server’s ordering of ObjectIDs, which compares
// them bytewise.
func objectIDToBig(oid bson.ObjectID) *big.Int {
	return new(big.Int).SetBytes(oid[:])
}

// bigToObjectID is objectIDToBig’s inverse. It panics if the value doesn’t
// fit in 96 bits, which would indicate a bug in the caller’s arithmetic.
func bigToObjectID(n *big.Int) bson.ObjectID {
	lo.Assertf(
		n.Sign() >= 0 && n.BitLen() <= 8*len(bson.ObjectID{}),
		"value (%v) must fit in the ObjectID range",
		n,
	)

	var oid bson.ObjectID
	n.FillBytes(oid[:])

	return oid
}

// objectIDDistance returns hi − lo as an integer. It is negative if
// hi < lo.
func objectIDDistance(lo, hi bson.ObjectID) *big.Int {
	return new(big.Int).Sub(objectIDToBig(hi), objectIDToBig(lo))
}
