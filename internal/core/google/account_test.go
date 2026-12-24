package google

import "testing"

func TestSizedReplacesExistingSize(t *testing.T) {
	cases := map[string]string{
		"https://lh3.googleusercontent.com/a/ACg8abc=s96-c": "https://lh3.googleusercontent.com/a/ACg8abc=s192-c",
		"https://lh3.googleusercontent.com/a/ACg8abc":       "https://lh3.googleusercontent.com/a/ACg8abc=s192-c",
	}

	for input, want := range cases {
		if got := sized(input); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}
