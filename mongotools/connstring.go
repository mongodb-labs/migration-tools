package mongotools

import (
	"fmt"
	"net/url"
	"strings"

	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/connstring"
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
		if cs.Database == "" {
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
	parsedURI, err := url.ParseRequestURI(connstr)
	if err != nil {
		return "", fmt.Errorf("parse connection string: %w", err)
	}

	parsedURI.Host = hostAndPort

	query := parsedURI.Query()
	query.Del("replicaSet")
	parsedURI.RawQuery = query.Encode()

	_, connstr, err = MaybeAddDirectConnection(parsedURI.String())
	if err != nil {
		return "", fmt.Errorf("tweaking connection string to ensure direct connection to %#q: %w", parsedURI.Host, err)
	}

	return connstr, nil
}
