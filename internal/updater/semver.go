package updater

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type parsedVersion struct {
	major int
	minor int
	patch int
	pre   []string
}

// CompareVersions compares two SemVer strings. It returns -1 if a < b, 0 if equal, and 1 if a > b.
func CompareVersions(a, b string) (int, error) {
	left, err := parseSemVer(a)
	if err != nil {
		return 0, fmt.Errorf("versão local inválida: %w", err)
	}
	right, err := parseSemVer(b)
	if err != nil {
		return 0, fmt.Errorf("versão remota inválida: %w", err)
	}
	return compareParsed(left, right), nil
}

func parseSemVer(version string) (parsedVersion, error) {
	version = NormalizeVersion(version)
	if version == "" {
		return parsedVersion{}, fmt.Errorf("versão vazia")
	}
	if IsDevVersion(version) {
		return parsedVersion{}, fmt.Errorf("%q não é SemVer", version)
	}

	core := version
	pre := ""
	if i := strings.IndexAny(version, "-+"); i >= 0 {
		core = version[:i]
		if version[i] == '-' {
			rest := version[i+1:]
			if j := strings.IndexByte(rest, '+'); j >= 0 {
				pre = rest[:j]
			} else {
				pre = rest
			}
		}
	}

	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return parsedVersion{}, fmt.Errorf("%q deve ser MAJOR.MINOR.PATCH", version)
	}

	major, err := parseSemVerNumber(parts[0])
	if err != nil {
		return parsedVersion{}, err
	}
	minor, err := parseSemVerNumber(parts[1])
	if err != nil {
		return parsedVersion{}, err
	}
	patch, err := parseSemVerNumber(parts[2])
	if err != nil {
		return parsedVersion{}, err
	}

	parsed := parsedVersion{major: major, minor: minor, patch: patch}
	if pre != "" {
		parsed.pre = strings.Split(pre, ".")
		for _, ident := range parsed.pre {
			if ident == "" {
				return parsedVersion{}, fmt.Errorf("pré-lançamento inválido em %q", version)
			}
		}
	}
	return parsed, nil
}

func parseSemVerNumber(part string) (int, error) {
	if part == "" {
		return 0, fmt.Errorf("número de versão vazio")
	}
	if len(part) > 1 && part[0] == '0' {
		return 0, fmt.Errorf("número de versão com zero à esquerda: %q", part)
	}
	for _, r := range part {
		if !unicode.IsDigit(r) {
			return 0, fmt.Errorf("número de versão inválido: %q", part)
		}
	}
	n, err := strconv.Atoi(part)
	if err != nil {
		return 0, fmt.Errorf("número de versão inválido: %q", part)
	}
	return n, nil
}

func compareParsed(a, b parsedVersion) int {
	if a.major != b.major {
		return cmpInt(a.major, b.major)
	}
	if a.minor != b.minor {
		return cmpInt(a.minor, b.minor)
	}
	if a.patch != b.patch {
		return cmpInt(a.patch, b.patch)
	}
	return comparePre(a.pre, b.pre)
}

func comparePre(a, b []string) int {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	if len(a) == 0 {
		return 1
	}
	if len(b) == 0 {
		return -1
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if cmp := comparePreIdent(a[i], b[i]); cmp != 0 {
			return cmp
		}
	}
	return cmpInt(len(a), len(b))
}

func comparePreIdent(a, b string) int {
	aNum, aIsNum := preNumber(a)
	bNum, bIsNum := preNumber(b)
	switch {
	case aIsNum && bIsNum:
		return cmpInt(aNum, bNum)
	case aIsNum:
		return -1
	case bIsNum:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

func preNumber(ident string) (int, bool) {
	if ident == "" {
		return 0, false
	}
	for _, r := range ident {
		if !unicode.IsDigit(r) {
			return 0, false
		}
	}
	n, err := strconv.Atoi(ident)
	if err != nil {
		return 0, false
	}
	return n, true
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
