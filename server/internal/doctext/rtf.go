package doctext

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf16"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// rtfDestinations are groups of an RTF file that hold data and not text
// of the document, such as the list of fonts.
var rtfDestinations = map[string]bool{}

func init() {
	for _, word := range strings.Fields(`
		fonttbl colortbl stylesheet info pict object objdata objclass header headerl headerr headerf
		footer footerl footerr footerf footnote annotation atnid atnauthor atndate atnref generator
		themedata colorschememapping latentstyles datastore listtable listoverridetable rsidtbl xmlnstbl
		filetbl revtbl fldinst pgdsctbl operator author company manager category keywords comment doccomm
		subject title creatim revtim printim buptim bkmkstart bkmkend sp sn sv nonshppict blipuid panose
		falt wgrffmtfilter pnseclvl pntext template userprops xe tc rxe txe datafield formfield mmathPr
		passwordhash protusertbl`) {
		rtfDestinations[word] = true
	}
}

// rtfSymbols are control words that stand for a character.
var rtfSymbols = map[string]string{
	"par": "\n", "sect": "\n", "page": "\n", "line": "\n", "row": "\n", "tab": "\t", "cell": "\t", "nestcell": "\t",
	"emdash": "—", "endash": "–", "emspace": " ", "enspace": " ", "qmspace": " ", "bullet": "•",
	"lquote": "‘", "rquote": "’", "ldblquote": "“", "rdblquote": "”",
}

// rtfCodePages are the code pages that an RTF file can name with \ansicpg.
var rtfCodePages = map[int]encoding.Encoding{
	437: charmap.CodePage437, 850: charmap.CodePage850, 852: charmap.CodePage852, 855: charmap.CodePage855,
	866: charmap.CodePage866, 874: charmap.Windows874, 932: japanese.ShiftJIS, 936: simplifiedchinese.GBK,
	949: korean.EUCKR, 950: traditionalchinese.Big5, 1250: charmap.Windows1250, 1251: charmap.Windows1251,
	1252: charmap.Windows1252, 1253: charmap.Windows1253, 1254: charmap.Windows1254, 1255: charmap.Windows1255,
	1256: charmap.Windows1256, 1257: charmap.Windows1257, 1258: charmap.Windows1258, 10000: charmap.Macintosh,
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }

func unhex(c byte) (byte, bool) {
	switch {
	case isDigit(c):
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// rtf gives the text of an RTF document.
func rtf(data []byte) (string, error) {
	data = bytes.TrimLeft(data, "\xef\xbb\xbf \t\r\n")
	if !bytes.HasPrefix(data, []byte(`{\rtf`)) {
		return "", ErrUnreadable
	}
	type group struct {
		// skip is true inside a group that has no text of the document.
		skip bool
		// uc is the number of characters after \uN that repeat it for old readers.
		uc int
	}
	var (
		out     strings.Builder
		stack   []group
		cur     = group{uc: 1}
		page    = encoding.Encoding(charmap.Windows1252)
		pending []byte // bytes in the code page of the file
		high    rune   // the first half of a character that \u gives in two halves
		ucSkip  int
	)
	flush := func() {
		if len(pending) == 0 {
			return
		}
		if text, err := page.NewDecoder().Bytes(pending); err == nil {
			out.Write(text)
		}
		pending = pending[:0]
	}
	write := func(s string) {
		if !cur.skip {
			flush()
			out.WriteString(s)
		}
	}
	for i := 0; i < len(data) && out.Len() < MaxTextBytes*2; {
		c := data[i]
		switch {
		case c == '{':
			flush()
			if len(stack) > 10000 {
				return "", ErrUnreadable
			}
			stack = append(stack, cur)
			ucSkip = 0
			i++
		case c == '}':
			flush()
			if len(stack) > 0 {
				cur, stack = stack[len(stack)-1], stack[:len(stack)-1]
			}
			ucSkip = 0
			i++
		case c == '\\' && i+1 >= len(data):
			i++
		case c == '\\' && isLetter(data[i+1]):
			j := i + 1
			for j < len(data) && isLetter(data[j]) && j-i <= 32 {
				j++
			}
			word := string(data[i+1 : j])
			k := j
			if k < len(data) && data[k] == '-' {
				k++
			}
			d := k
			for d < len(data) && isDigit(data[d]) && d-k < 10 {
				d++
			}
			param, hasParam := 0, d > k
			if hasParam {
				param, _ = strconv.Atoi(string(data[j:d]))
				j = d
			}
			if j < len(data) && data[j] == ' ' {
				j++
			}
			i = j
			if word == "bin" && hasParam && param > 0 {
				// Binary data follows. It is not text.
				i = min(len(data), i+param)
				continue
			}
			if ucSkip > 0 {
				// A control word is one of the characters that repeat \uN.
				ucSkip--
				continue
			}
			switch {
			case word == "u" && hasParam:
				r := rune(param)
				if r < 0 {
					r += 65536
				}
				switch {
				case utf16.IsSurrogate(r) && high == 0:
					high = r
				case high != 0:
					write(string(utf16.DecodeRune(high, r)))
					high = 0
				default:
					write(string(r))
				}
				ucSkip = cur.uc
			case word == "uc" && hasParam && param >= 0 && param < 100:
				cur.uc = param
			case word == "ansicpg" && hasParam:
				if enc, ok := rtfCodePages[param]; ok {
					flush()
					page = enc
				}
			case rtfDestinations[word]:
				flush()
				cur.skip = true
			default:
				if s, ok := rtfSymbols[word]; ok {
					write(s)
				}
			}
		case c == '\\' && data[i+1] == '\'':
			// \'hh is a byte in the code page of the file.
			if i+3 < len(data) {
				hi, ok1 := unhex(data[i+2])
				lo, ok2 := unhex(data[i+3])
				i += 4
				if !ok1 || !ok2 {
					continue
				}
				if ucSkip > 0 {
					ucSkip--
				} else if !cur.skip {
					pending = append(pending, hi<<4|lo)
				}
			} else {
				i = len(data)
			}
		case c == '\\':
			sym := data[i+1]
			i += 2
			if ucSkip > 0 {
				ucSkip--
				continue
			}
			switch sym {
			case '*':
				// The group is for readers that know its control word.
				flush()
				cur.skip = true
			case '~':
				write(" ")
			case '_':
				write("-")
			case '\\', '{', '}':
				write(string(sym))
			case '\n', '\r':
				write("\n")
			}
		case c == '\r' || c == '\n':
			i++
		default:
			i++
			if ucSkip > 0 {
				ucSkip--
				continue
			}
			if cur.skip {
				continue
			}
			if c < 0x80 {
				flush()
				out.WriteByte(c)
			} else {
				pending = append(pending, c)
			}
		}
	}
	flush()
	return out.String(), nil
}
