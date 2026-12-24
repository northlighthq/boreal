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

	for index := range groups {
		groups[index] = text[index*passphraseGroupSize : (index+1)*passphraseGroupSize]
	}

	return strings.Join(groups, "-")
}
