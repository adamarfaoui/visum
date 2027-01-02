package wire

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"mime"
	"mime/quotedprintable"
	"strings"
	"unicode/utf16"
)

// An unknown one is read as UTF-8; what is not valid is replaced.
func DecodeCharset(raw []byte, charset string) string {
	cs := strings.TrimSpace(charset)
	if len(cs) >= 2 && (cs[0] == '"' || cs[0] == '\'') && cs[len(cs)-1] == cs[0] {
		cs = strings.TrimSpace(cs[1 : len(cs)-1])
	}
	cs = strings.ReplaceAll(strings.ToLower(cs), "_", "-")
	switch cs {
	case "utf-16", "utf16":
		if bytes.HasPrefix(raw, []byte{0xff, 0xfe}) {
			return decodeUTF16(raw, binary.LittleEndian)
		}
		return decodeUTF16(raw, binary.BigEndian)
	case "utf-16le", "utf16le":
		return decodeUTF16(raw, binary.LittleEndian)
	case "utf-16be", "utf16be":
		return decodeUTF16(raw, binary.BigEndian)
	}
	if canonical, ok := charsetAliases[cs]; ok {
		cs = canonical
	}
	table, ok := charsetTables[cs]
	if !ok {
		return strings.ToValidUTF8(string(raw), "\uFFFD")
	}
	var b strings.Builder
	b.Grow(len(raw))
	for _, ch := range raw {
		if ch < 0x80 {
			b.WriteByte(ch)
		} else {
			b.WriteRune(table[ch-0x80])
		}
	}
	return b.String()
}

func decodeUTF16(raw []byte, order binary.ByteOrder) string {
	if len(raw) >= 2 && order.Uint16(raw) == 0xfeff {
		raw = raw[2:]
	}
	units := make([]uint16, 0, (len(raw)+1)/2)
	for len(raw) >= 2 {
		units = append(units, order.Uint16(raw))
		raw = raw[2:]
	}
	if len(raw) != 0 {
		units = append(units, '\uFFFD')
	}
	return string(utf16.Decode(units))
}

var HeaderWords = mime.WordDecoder{
	CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
		raw, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		return strings.NewReader(DecodeCharset(raw, charset)), nil
	},
}

// An encoded word that cannot be decoded is kept as it is.
func DecodeHeader(raw string) string {
	if raw == "" {
		return ""
	}
	decoded, err := HeaderWords.DecodeHeader(raw)
	if err != nil {
		return raw
	}
	return decoded
}

// What cannot be decoded is given as it is.
func DecodeTransfer(raw []byte, encoding string) []byte {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		cleaned := strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, string(raw))
		if decoded, err := base64.StdEncoding.DecodeString(cleaned); err == nil {
			return decoded
		}
		if decoded, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(cleaned, "=")); err == nil {
			return decoded
		}
		return raw
	case "quoted-printable":
		decoded, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw)))
		if err == nil {
			return decoded
		}
		return raw
	default:
		return raw
	}
}

func PartFileName(dispName, paramName string) string {
	if name := strings.TrimSpace(DecodeHeader(dispName)); name != "" {
		return name
	}
	return strings.TrimSpace(DecodeHeader(paramName))
}
