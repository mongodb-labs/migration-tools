package mongotools

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/connstring"
)

func TestMaybeAddDirectConnection(t *testing.T) {
	cases := [][2]string{
		{
			"mongodb://johndoe:password@example.com/?authSource=admin&ssl=true",
			"mongodb://johndoe:password@example.com/?authSource=admin&ssl=true&directConnection=true",
		},
		{
			"mongodb://foo:bar@ip-10-0-0-208.ec2.internal:27019/?authSource=admin",
			"mongodb://foo:bar@ip-10-0-0-208.ec2.internal:27019/?authSource=admin&directConnection=true",
		},
		{
			"mongodb://example.com",
			"mongodb://example.com/?directConnection=true",
		},
		{
			"mongodb://example.com/",
			"mongodb://example.com/?directConnection=true",
		},
		{
			"mongodb://foo:bar@example.com:27019/",
			"mongodb://foo:bar@example.com:27019/?directConnection=true",
		},
		{
			"mongodb://example.com/mydb",
			"mongodb://example.com/mydb?directConnection=true",
		},

		// The rest should be left unchanged.
		{"mongodb://h1,h2/", "mongodb://h1,h2/"},
		{"mongodb://h1/?replicaSet=rs0", "mongodb://h1/?replicaSet=rs0"},
		{"mongodb://h1/?replicaset=rs0", "mongodb://h1/?replicaset=rs0"},
		{"mongodb://h1/?directConnection=false", "mongodb://h1/?directConnection=false"},
		{"mongodb://h1/?DirectConnection=false", "mongodb://h1/?DirectConnection=false"},
		{"mongodb://h1/?loadBalanced=true", "mongodb://h1/?loadBalanced=true"},
		{"mongodb://h1/?loadbalanced=true", "mongodb://h1/?loadbalanced=true"},
	}

	for _, cur := range cases {
		changed, got, err := MaybeAddDirectConnection(cur[0])
		require.NoError(t, err, "in: %#q", cur[0])

		assert.Equal(t, cur[0] != cur[1], changed, "changed-ness")
		assert.Equal(t, cur[1], got, "check expected")
	}
}

func TestMaybeAddDirectConnection_Errors(t *testing.T) {
	for _, in := range []string{
		"",
		"garbage",
		"mongodb://",
		"mongodb:///?authSource=admin",
	} {
		changed, got, err := MaybeAddDirectConnection(in)
		assert.Error(t, err, "in: %#q", in)
		assert.False(t, changed, "in: %#q", in)
		assert.Empty(t, got, "in: %#q", in)
	}
}

func TestSetDirectHostInConnectionString(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		host     string
		expected string
	}{
		{
			name:     "replica set with other options",
			in:       "mongodb://h1:27017,h2:27017,h3:27017/?replicaSet=rs0&authSource=admin",
			host:     "newhost:27018",
			expected: "mongodb://newhost:27018/?authSource=admin&directConnection=true",
		},
		{
			name:     "single host, no path or query",
			in:       "mongodb://h1:27017",
			host:     "newhost:27018",
			expected: "mongodb://newhost:27018/?directConnection=true",
		},
		{
			name:     "replicaSet is the only option",
			in:       "mongodb://h1:27017,h2:27017/?replicaSet=rs0",
			host:     "newhost:27018",
			expected: "mongodb://newhost:27018/?directConnection=true",
		},
		{
			name:     "database in path",
			in:       "mongodb://h1,h2/mydb?replicaSet=rs0&w=majority",
			host:     "newhost:27018",
			expected: "mongodb://newhost:27018/mydb?w=majority&directConnection=true",
		},
		{
			name:     "database in path, replicaSet is the only option",
			in:       "mongodb://h1,h2/mydb?replicaSet=rs0",
			host:     "newhost:27018",
			expected: "mongodb://newhost:27018/mydb?directConnection=true",
		},
		{
			name:     "IPv6 target host",
			in:       "mongodb://h1,h2/?replicaSet=rs0&authSource=admin",
			host:     "[::1]:27019",
			expected: "mongodb://[::1]:27019/?authSource=admin&directConnection=true",
		},
		{
			name:     "directConnection already true",
			in:       "mongodb://h1/?directConnection=true",
			host:     "newhost:27018",
			expected: "mongodb://newhost:27018/?directConnection=true",
		},
		{
			// Connection string option names are case-insensitive.
			name:     "lowercase replicaset",
			in:       "mongodb://h1,h2/?replicaset=rs0&authSource=admin",
			host:     "newhost:27018",
			expected: "mongodb://newhost:27018/?authSource=admin&directConnection=true",
		},
		{
			name:     "differently-cased directConnection=false",
			in:       "mongodb://h1,h2/?replicaSet=rs0&directconnection=false",
			host:     "newhost:27018",
			expected: "mongodb://newhost:27018/?directConnection=true",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := SetDirectHostInConnectionString(c.in, c.host)
			require.NoError(t, err)
			assert.Equal(t, c.expected, got)

			assertDirectConnectionTo(t, got, c.host)
		})
	}
}

// TestSetDirectHostInConnectionString_PreservesOptions verifies that options
// whose values need URL escaping, as well as credentials, survive the
// connection string’s round trip through net/url.
func TestSetDirectHostInConnectionString_PreservesOptions(t *testing.T) {
	in := "mongodb://u%40x:p%2Fw%3Ass@h1,h2/mydb?replicaSet=rs0" +
		"&readPreferenceTags=dc:ny,rack:1&readPreferenceTags=" +
		"&authMechanismProperties=SERVICE_NAME:foo&authSource=admin"

	got, err := SetDirectHostInConnectionString(in, "newhost:27018")
	require.NoError(t, err)

	cs := assertDirectConnectionTo(t, got, "newhost:27018")

	assert.Equal(t, "u@x", cs.Username, "username")
	assert.Equal(t, "p/w:ss", cs.Password, "password")
	assert.Equal(t, "mydb", cs.Database, "database")
	assert.Equal(t, "admin", cs.AuthSource, "authSource")
	assert.Equal(
		t,
		[]map[string]string{{"dc": "ny", "rack": "1"}, {}},
		cs.ReadPreferenceTagSets,
		"readPreferenceTags (incl. order)",
	)
	assert.Equal(
		t,
		map[string]string{"SERVICE_NAME": "foo"},
		cs.AuthMechanismProperties,
		"authMechanismProperties",
	)
}

func TestSetDirectHostInConnectionString_OverridesDirectConnectionFalse(t *testing.T) {
	got, err := SetDirectHostInConnectionString(
		"mongodb://h1,h2/?replicaSet=rs0&directConnection=false",
		"newhost:27018",
	)
	require.NoError(t, err)

	assertDirectConnectionTo(t, got, "newhost:27018")
}

func TestSetDirectHostInConnectionString_Errors(t *testing.T) {
	cases := []struct {
		name string
		in   string
		host string
	}{
		{name: "empty connection string", in: "", host: "newhost:27018"},
		{name: "unparsable connection string", in: "not a uri", host: "newhost:27018"},
		{name: "empty host", in: "mongodb://h1,h2/?replicaSet=rs0", host: ""},
		{
			// A load-balanced connection can’t also be direct.
			name: "loadBalanced=true",
			in:   "mongodb://h1/?loadBalanced=true",
			host: "newhost:27018",
		},
		{
			name: "loadBalanced=false",
			in:   "mongodb://h1/?loadBalanced=false",
			host: "newhost:27018",
		},
		{
			// SRV URIs may not have a port, nor may they set directConnection.
			name: "SRV connection string",
			in:   "mongodb+srv://cluster0.example.com/?retryWrites=true",
			host: "newhost:27018",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := SetDirectHostInConnectionString(c.in, c.host)
			assert.Error(t, err)
			assert.Empty(t, got)
		})
	}
}

// assertDirectConnectionTo parses the given connection string as the driver
// would and asserts that it describes a direct connection to the given host.
func assertDirectConnectionTo(t *testing.T, connStr, host string) *connstring.ConnString {
	t.Helper()

	cs, err := connstring.ParseAndValidate(connStr)
	require.NoError(t, err, "driver should parse %#q", connStr)

	assert.Equal(t, []string{host}, cs.Hosts, "hosts")
	assert.Empty(t, cs.ReplicaSet, "replicaSet")
	assert.True(t, cs.DirectConnectionSet, "directConnection should be set")
	assert.True(t, cs.DirectConnection, "directConnection should be true")
	assert.NotContains(t, cs.Database, "/", "database")

	return cs
}
