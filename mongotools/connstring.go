package mongotools

import (
	"fmt"
	"net/url"
	"strings"

	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/connstring"
)

const (
	mdbSchema = "mongodb"
)

// MaybeAddDirectConnection adds the `directConnection` parameter
// to the connection string if:
//   - There is only 1 host.
//   - The connection string lacks parameters that contraindicate a
//     direct connection.
//
// This mimics mongosh’s behavior. See:
// https://github.com/mongodb-js/mongosh/blob/fea739edfa86edc2a60756d9a9d478f87d94ddda/packages/arg-parser/src/uri-generator.ts#L308
func MaybeAddDirectConnection(in string) (bool, string, error) {
	cs, err := connstring.Parse(in)
	if err != nil {
		return false, "", fmt.Errorf("parsing connection string %#q: %w", in, err)
	}

	switch {
	case len(cs.Hosts) != 1:
	case cs.DirectConnectionSet:
	case cs.LoadBalanced:
	case cs.ReplicaSet != "":
	default:
		parsedURI, err := url.ParseRequestURI(in)
		if err != nil {
			return false, "", fmt.Errorf("parsing connection string as URL %#q: %w", in, err)
		}

		if parsedURI.Scheme != mdbSchema {
			return false, "", fmt.Errorf("unsupported scheme %#q, need %#q", parsedURI.Scheme, mdbSchema)
		}

		query := parsedURI.Query()
		query.Set("directConnection", "true")

		parsedURI.RawQuery = query.Encode()

		if parsedURI.Path == "" {
			parsedURI.Path = "/"
		}

		return true, parsedURI.String(), nil
	}

	return false, in, nil
}

// SetDirectHostInConnectionString alters the given connection string to be
// a direct connection to the given host.
func SetDirectHostInConnectionString(connstr, hostAndPort string) (string, error) {
	if hostAndPort == "" {
		return "", fmt.Errorf("need host and port")
	}

	parsedURI, err := url.ParseRequestURI(connstr)
	if err != nil {
		return "", fmt.Errorf("parse connection string: %w", err)
	}

	if parsedURI.Scheme != mdbSchema {
		return "", fmt.Errorf("unsupported scheme %#q, need %#q", parsedURI.Scheme, mdbSchema)
	}

	parsedURI.Host = hostAndPort

	query := parsedURI.Query()

	// The driver spec allows different casings, so we need a bit more work
	// than just calling Del() on these.
	deleteCaseInsensitiveQueryParam(query, "replicaSet")
	deleteCaseInsensitiveQueryParam(query, "directConnection")

	query.Set("directConnection", "true")

	parsedURI.RawQuery = query.Encode()

	if parsedURI.Path == "" {
		parsedURI.Path = "/"
	}

	return parsedURI.String(), nil
}

func deleteCaseInsensitiveQueryParam(query url.Values, key string) {
	for k := range query {
		if strings.EqualFold(k, key) {
			query.Del(k)
		}
	}
}
