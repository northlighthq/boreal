package sftp

import (
	"slices"
	"testing"

	"github.com/northlighthq/windgate/internal/core/sshx"
)

func TestCrumbsLeadToEachFolder(t *testing.T) {
	cases := map[string][]crumb{
		"/":           {{"/", "/"}},
		"/www/assets": {{"/", "/"}, {"www", "/www"}, {"assets", "/www/assets"}},
		"C:/Users":    {{"C:", "C:/"}, {"Users", "C:/Users"}},
	}

	for dir, want := range cases {
		if got := crumbs(dir); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", dir, got, want)
		}
	}
}

func TestLongPathsKeepTheEnd(t *testing.T) {
	widths := []int{20, 50, 50, 50}

	for room, want := range map[int]int{170: 0, 169: 1, 160: 1, 130: 2, 60: 3, 10: 3} {
		if got := firstShown(widths, 10, room); got != want {
			t.Errorf("room %d: got %d, want %d", room, got, want)
		}
	}
}

func TestMenuOnlyOffersWhatWorks(t *testing.T) {
	file, folder := sshx.Entry{Name: "a"}, sshx.Entry{Name: "b", IsDir: true}
	cases := []struct {
		name   string
		picked []sshx.Entry
		want   []int
	}{
		{"file", []sshx.Entry{file}, []int{sftpMenuEdit, sftpMenuDownload, sftpMenuCopyPath, sftpMenuRename, sftpMenuProps, sftpMenuSep, sftpMenuDelete}},
		{"folder", []sshx.Entry{folder}, []int{sftpMenuOpen, sftpMenuDownload, sftpMenuCopyPath, sftpMenuRename, sftpMenuProps, sftpMenuSep, sftpMenuDelete}},
		{"several", []sshx.Entry{file, folder}, []int{sftpMenuDownload, sftpMenuCopyPath, sftpMenuSep, sftpMenuDelete}},
	}

	for _, tc := range cases {
		var got []int

		for _, entry := range entryMenu(tc.picked) {
			got = append(got, entry.action)
		}

		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
