package vault

import "testing"

func TestHostDecidesWhetherSFTPOpens(t *testing.T) {
	cases := []struct {
		mode      string
		byDefault bool
		want      bool
	}{
		{SFTPDefault, false, false},
		{SFTPDefault, true, true},
		{SFTPAlways, false, true},
		{SFTPNever, true, false},
	}

	for _, tc := range cases {
		if got := (Host{SFTP: tc.mode}).OpensSFTP(tc.byDefault); got != tc.want {
			t.Errorf("mode %q, default %v: got %v, want %v", tc.mode, tc.byDefault, got, tc.want)
		}
	}
}
