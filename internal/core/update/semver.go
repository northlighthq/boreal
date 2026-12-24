package update

import (
	"strconv"
	"strings"
)

type semver struct {
	core [3]int
	pre  []string
}

func parse(value string) (semver, bool) {
	value, _, _ = strings.Cut(value, "+")
	main, pre, hasPre := strings.Cut(value, "-")
	parts := strings.Split(main, ".")

	if len(parts) != 3 {
		return semver{}, false
	}

	var version semver

	for index, part := range parts {
		number, err := strconv.Atoi(part)

		if err != nil || number < 0 {
			return semver{}, false
		}

		version.core[index] = number
	}

	if hasPre {
		if pre == "" {
			return semver{}, false
		}

		version.pre = strings.Split(pre, ".")
	}

	return version, true
}

func valid(value string) bool {
	_, ok := parse(value)
	return ok
}

func Dev(value string) bool {
	semver, ok := parse(value)
	return !ok || (len(semver.pre) > 0 && semver.pre[0] == "dev")
}

func Newer(first, second string) bool {
	semver, okA := parse(first)
	version, okB := parse(second)

	if !okA || !okB {
		return false
	}

	return compare(semver, version) > 0
}

func compare(semver, version semver) int {
	for index := range semver.core {
		if semver.core[index] != version.core[index] {
			return sign(semver.core[index] - version.core[index])
		}
	}

	switch {
	case len(semver.pre) == 0 && len(version.pre) == 0:
		return 0
	case len(semver.pre) == 0:
		return 1
	case len(version.pre) == 0:
		return -1
	}

	for index := 0; index < min(len(semver.pre), len(version.pre)); index++ {
		if column := comparePart(semver.pre[index], version.pre[index]); column != 0 {
			return column
		}
	}

	return sign(len(semver.pre) - len(version.pre))
}

func comparePart(first, second string) int {
	na, errA := strconv.Atoi(first)
	nb, errB := strconv.Atoi(second)

	switch {
	case errA == nil && errB == nil:
		return sign(na - nb)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	}

	return strings.Compare(first, second)
}

func sign(count int) int {
	switch {
	case count > 0:
		return 1
	case count < 0:
		return -1
	}

	return 0
}
