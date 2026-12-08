package secure

import (
	"crypto/rand"
	"strings"
)

const (
	passphraseGroups    = 5
	passphraseGroupSize = 5
)

func Passphrase() string {
	text := rand.Text()
	groups := make([]string, passphraseGroups)

	for i := range groups {
		groups[i] = text[i*passphraseGroupSize : (i+1)*passphraseGroupSize]
	}

	return strings.Join(groups, "-")
}
