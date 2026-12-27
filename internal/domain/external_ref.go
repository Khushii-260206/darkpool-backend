package domain

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxExternalRefLength = 128

var ErrInvalidExternalRef = errors.New("external ref is empty, too long or has invalid characters")

func NormalizeExternalRef(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" || !isStorableText(ref) || utf8.RuneCountInString(ref) > MaxExternalRefLength {
		return "", ErrInvalidExternalRef
	}
	return ref, nil
}
