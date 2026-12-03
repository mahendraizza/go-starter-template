package explain

import (
	"strings"
	"unicode"
)

// hasSeqScanAllowAnnotation melaporkan apakah anotasi muncul di dalam komentar
// SQL (`--` atau `/* */`), bukan di dalam string literal atau identifier.
func hasSeqScanAllowAnnotation(sqlText string) bool {
	for i := 0; i < len(sqlText); {
		switch {
		case strings.HasPrefix(sqlText[i:], "--"):
			end := strings.IndexByte(sqlText[i+2:], '\n')
			comment := sqlText[i+2:]
			if end >= 0 {
				comment = sqlText[i+2 : i+2+end]
				i += 2 + end + 1
			} else {
				i = len(sqlText)
			}
			if strings.Contains(comment, SeqScanAllowAnnotation) {
				return true
			}
		case strings.HasPrefix(sqlText[i:], "/*"):
			content, next, ok := scanBlockComment(sqlText, i)
			if !ok {
				return false
			}
			if strings.Contains(content, SeqScanAllowAnnotation) {
				return true
			}
			i = next
		case sqlText[i] == '\'':
			next, ok := scanSingleQuoted(sqlText, i)
			if !ok {
				return false
			}
			i = next
		case sqlText[i] == '"':
			next, ok := scanDoubleQuoted(sqlText, i)
			if !ok {
				return false
			}
			i = next
		case sqlText[i] == '$':
			next, ok := scanDollarQuoted(sqlText, i)
			if ok {
				i = next
				continue
			}
			i++
		default:
			i++
		}
	}
	return false
}

// scanBlockComment menangani komentar blok bersarang PostgreSQL.
func scanBlockComment(source string, start int) (content string, next int, ok bool) {
	depth := 0
	contentStart := start + 2
	for i := start; i < len(source); {
		switch {
		case strings.HasPrefix(source[i:], "/*"):
			depth++
			i += 2
		case strings.HasPrefix(source[i:], "*/"):
			depth--
			i += 2
			if depth == 0 {
				return source[contentStart : i-2], i, true
			}
		default:
			i++
		}
	}
	return "", len(source), false
}

func scanSingleQuoted(source string, start int) (int, bool) {
	escapes := isEscapeStringPrefix(source, start)
	for i := start + 1; i < len(source); {
		switch {
		case escapes && source[i] == '\\':
			i += 2
		case source[i] == '\'':
			if i+1 < len(source) && source[i+1] == '\'' {
				i += 2
				continue
			}
			return i + 1, true
		default:
			i++
		}
	}
	return len(source), false
}

func isEscapeStringPrefix(source string, quotePos int) bool {
	if quotePos == 0 {
		return false
	}
	switch source[quotePos-1] {
	case 'E', 'e':
	default:
		return false
	}
	return quotePos == 1 || !isIdentifierByte(source[quotePos-2])
}

func isIdentifierByte(b byte) bool {
	return b == '_' || b == '$' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func scanDoubleQuoted(source string, start int) (int, bool) {
	for i := start + 1; i < len(source); {
		if source[i] == '"' {
			if i+1 < len(source) && source[i+1] == '"' {
				i += 2
				continue
			}
			return i + 1, true
		}
		i++
	}
	return len(source), false
}

// scanDollarQuoted melewati string `$tag$...$tag$`; `$1` dan placeholder lain
// bukan dollar-quoted string sehingga dikembalikan sebagai tidak cocok.
func scanDollarQuoted(source string, start int) (int, bool) {
	end := strings.IndexByte(source[start+1:], '$')
	if end < 0 {
		return 0, false
	}
	tag := source[start+1 : start+1+end]
	if !validDollarTag(tag) {
		return 0, false
	}
	delimiter := source[start : start+1+end+1]
	bodyStart := start + len(delimiter)
	closeOffset := strings.Index(source[bodyStart:], delimiter)
	if closeOffset < 0 {
		return len(source), false
	}
	return bodyStart + closeOffset + len(delimiter), true
}

func validDollarTag(tag string) bool {
	for i, r := range tag {
		if i == 0 && !(r == '_' || unicode.IsLetter(r)) {
			return false
		}
		if !(r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}
