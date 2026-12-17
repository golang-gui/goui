package mobile

import (
	"unicode"

	"github.com/golang-gui/goui/platform/events"
)

// CharacterKey uses the unmodified character from the active layout. A
// platform may supply an A-Z shortcut fallback only for a non-ASCII letter.
// Dead keys, punctuation and unavailable translations never borrow a letter.
func CharacterKey(base rune, fallback events.Key) events.Key {
	switch {
	case base >= 'a' && base <= 'z':
		return events.KeyA + events.Key(base-'a')
	case base >= 'A' && base <= 'Z':
		return events.KeyA + events.Key(base-'A')
	case base >= '0' && base <= '9':
		return events.Key0 + events.Key(base-'0')
	case base > unicode.MaxASCII && unicode.IsLetter(base):
		return fallback
	}
	return punctuation[base]
}

var punctuation = map[rune]events.Key{
	' ': events.KeySpace, '-': events.KeyMinus, '=': events.KeyEqual,
	'[': events.KeyBracketLeft, ']': events.KeyBracketRight, '\\': events.KeyBackslash,
	';': events.KeySemicolon, '\'': events.KeyQuote, ',': events.KeyComma,
	'.': events.KeyPeriod, '/': events.KeySlash, '`': events.KeyBackquote,
}
