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
//
//nolint:cyclop
func MaybeAddDirectConnection(in string) (bool, string, error) {
	cs, err := connstring.ParseAndValidate(in)

	if err != nil {
		return false, "", fmt.Errorf("parsing connection string %#q: %w", in, err)
	}

	if len(cs.Hosts) == 0 {
		return false, "", fmt.Errorf("connection string has no hosts?? (%#q)", in)
	}

	if len(cs.Hosts) > 1 || cs.ReplicaSet != "" || cs.DirectConnectionSet || cs.LoadBalancedSet {
		return false, in, nil
	}

	if !strings.Contains(in, "?") {
		if cs.Database == "" && !strings.HasSuffix(in, "/") {
			in += "/"
		}
		in += "?"
	}

	_, query, _ := strings.Cut(in, "?")
	if len(query) > 0 && !strings.HasSuffix(query, "&") {
		in += "&"
	}

	return true, in + "directConnection=true", nil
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

	// NB: This check has to precede MaybeAddDirectConnection, which would
	// otherwise do a DNS SRV lookup for mongodb+srv connection strings.
	if parsedURI.Scheme != mdbSchema {
		return "", fmt.Errorf("unsupported scheme %#q, need %#q", parsedURI.Scheme, mdbSchema)
	}

	parsedURI.Host = hostAndPort

	query := parsedURI.Query()

	// The driver spec allows different casings, so we need a bit more work
	// than just calling Del() on these.
	deleteCaseInsensitiveQueryParam(query, "replicaSet")
	deleteCaseInsensitiveQueryParam(query, "directConnection")

	parsedURI.RawQuery = query.Encode()

	if parsedURI.Path == "" {
		parsedURI.Path = "/"
	}

	changed, connstr, err := MaybeAddDirectConnection(parsedURI.String())
	if err != nil {
		return "", fmt.Errorf("adding direct connection to %#q: %w", parsedURI.Host, err)
	}

	if !changed {
		return "", fmt.Errorf(
			"connection string %#q has options that preclude a direct connection",
			parsedURI.Redacted(),
		)
	}

	return connstr, nil
}

func deleteCaseInsensitiveQueryParam(query url.Values, key string) {
	for k := range query {
		if strings.EqualFold(k, key) {
			query.Del(k)
		}
	}
}
