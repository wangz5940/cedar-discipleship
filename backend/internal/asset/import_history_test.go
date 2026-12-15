package asset

import "testing"

func TestEscapeSQLLike(t *testing.T) {
	t.Parallel()

	cases := []struct {
		input string
		want  string
	}{
		{input: "谦卑内在生活", want: "%谦卑内在生活%"},
		{input: "  M3-0G101_谦卑  ", want: "%m3-0g101!_谦卑%"},
		{input: "100%!_test", want: "%100!%!!!_test%"},
	}
	for _, tc := range cases {
		if got := escapeSQLLike(tc.input); got != tc.want {
			t.Fatalf("escapeSQLLike(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
