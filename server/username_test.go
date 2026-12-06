package server

import "testing"

func TestValidateUsername(t *testing.T) {
	valid := map[string]string{
		"alice":                          "alice",
		"  bob  ":                        "bob",
		"a.b-c_d":                        "a.b-c_d",
		"_chef_":                         "_chef_",
		"snake__case":                    "snake__case",
		"Ian23":                          "Ian23",
		"abc":                            "abc",
		"a23456789012345678901234567890": "a23456789012345678901234567890",
	}
	for in, want := range valid {
		got, msg := validateUsername(in)
		if msg != "" || got != want {
			t.Errorf("validateUsername(%q) = (%q, %q), want (%q, \"\")", in, got, msg, want)
		}
	}

	const (
		msgLen      = "username must be 3–30 characters"
		msgChars    = "username may only contain letters, numbers and underscores, with single . or - between them"
		msgReserved = "that username is reserved"
	)
	invalid := []struct{ in, want string }{
		{"", msgLen}, {"ab", msgLen}, {"  ab  ", msgLen}, {"a234567890123456789012345678901", msgLen},
		{"has space", msgChars}, {"tab\there", msgChars}, {"a@b.com", msgChars},
		{"emoji😀", msgChars}, {"josé", msgChars}, {"аdmin", msgChars}, // Cyrillic а
		{"zero\u200bwidth", msgChars}, {"rtl\u202eoverride", msgChars},
		{".alice", msgChars}, {"alice.", msgChars}, {"-alice", msgChars}, {"alice-", msgChars},
		{"a..b", msgChars}, {"a.-b", msgChars}, {"a--b", msgChars},
		{"admin", msgReserved}, {"Admin", msgReserved}, {"TheMealDB", msgReserved}, {"you", msgReserved},
		{"the-mealdb", msgReserved}, {"themeal_db", msgReserved}, {"admin_", msgReserved},
		{"_admin_", msgReserved}, {"ad.min", msgReserved},
	}
	for _, tc := range invalid {
		if _, msg := validateUsername(tc.in); msg != tc.want {
			t.Errorf("validateUsername(%q) message = %q, want %q", tc.in, msg, tc.want)
		}
	}
}
