package wire

import "testing"

func TestDecodeCharset(t *testing.T) {
	for _, tc := range []struct {
		labels    []string
		raw, want string
	}{
		{[]string{"", "utf-8", "utf8", "utf_8", "unknown"}, "café\xff", "café\uFFFD"},
		{[]string{"ascii", "us-ascii", "ansi_x3.4-1968"}, "hello", "hello"},
		{[]string{"utf-16", "utf16", "utf-16be", "utf16be"}, "\x00A\x00\xe9\x4e\x2d", "Aé中"},
		{[]string{"utf-16", "utf-16be"}, "\xfe\xff\xd8\x3d\xde\x00", "😀"},
		{[]string{"utf16", "utf-16le"}, "\xff\xfe\x63\x00\x61\x00\x66\x00\xe9\x00", "café"},
		{[]string{"utf16le", " 'UTF_16LE' "}, "\x3d\xd8\x00\xde", "😀"},
		{[]string{"utf-16be"}, "\xd8\x00\x00A\xdc\x00\x00B\x01", "\uFFFDA\uFFFDB\uFFFD"},
		{[]string{"utf-16le"}, "\x00", "\uFFFD"},
		{[]string{"utf-16"}, "", ""},
		{
			[]string{"iso-8859-1", "iso8859-1", "iso_8859-1", "iso88591", "latin1", "latin-1", "latin_1", "  \"ISO-8859-1\"  ", "'Latin1'"},
			"\xe9\xe0\xe7\xfc\xa4", "éàçü¤",
		},
		{
			[]string{"iso-8859-15", "iso8859-15", "iso_8859-15", "iso885915", "latin9", "latin-9", "latin_9"},
			"\xa4\xa6\xa8\xb4\xb8\xbc\xbd\xbe", "€ŠšŽžŒœŸ",
		},
		{
			[]string{"windows-1252", "cp1252", "cp-1252", "win-1252", "windows1252", " \"CP-1252\" "},
			"\x80\x91\x92\x93\x94\xfc", "€‘’“”ü",
		},
		{[]string{"windows-1250", "cp1250"}, "\xa3\xf3d\x9f", "Łódź"},
		{[]string{"windows-1251", "cp1251", "win-1251", " 'CP_1251' "}, "\xcf\xf0\xe8\xe2\xe5\xf2", "Привет"},
		{[]string{"windows-1253", "win1253"}, "\xea\xfc\xf3\xec\xef\xf2", "κόσμος"},
		{[]string{"windows-1254", "windows1254"}, "\xfe\xfd\xf0", "şığ"},
		{[]string{"windows-1257", "cp-1257"}, "R\xeega", "Rīga"},
		{[]string{"iso-8859-2", "iso88592", "latin2", "latin-2"}, "\xb3\xf3\xbf", "łóż"},
		{[]string{"iso-8859-5", "iso8859-5"}, "\xbf\xe0\xd8\xd2\xd5\xe2", "Привет"},
		{[]string{"iso-8859-7", "iso_8859_7"}, "\xec\xde\xeb\xef", "μήλο"},
		{[]string{"iso-8859-9", "latin5", "latin-5"}, "\xfd\xfe\xfdk", "ışık"},
		{[]string{"koi8-r", "koi8r"}, "\xf0\xd2\xc9\xd7\xc5\xd4", "Привет"},
		{[]string{"koi8-u", "koi8_u"}, "\xeb\xc9\xa7\xd7", "Київ"},
		{[]string{"windows-1251"}, "\x98\x98", "\uFFFD\uFFFD"},
		{[]string{"latin1'", "\"latin1'", "iso-8859-10"}, "\xe9", "\uFFFD"},
	} {
		for _, label := range tc.labels {
			if got := DecodeCharset([]byte(tc.raw), label); got != tc.want {
				t.Errorf("DecodeCharset(%q, %q) = %q, want %q", tc.raw, label, got, tc.want)
			}
		}
	}
}

func TestCharsetTables(t *testing.T) {
	ascii := make([]byte, 128)
	for i := range ascii {
		ascii[i] = byte(i)
	}
	for name, table := range charsetTables {
		if len(table) != 128 {
			t.Errorf("%s has %d high bytes, want 128", name, len(table))
		}
		if got := DecodeCharset(ascii, name); got != string(ascii) {
			t.Errorf("%s changed ASCII bytes", name)
		}
	}
	for alias, name := range charsetAliases {
		if _, ok := charsetTables[name]; !ok {
			t.Errorf("%s refers to missing table %s", alias, name)
		}
	}
}

func TestWindows1252ExtraCharacters(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = 0x80 + byte(i)
	}
	const want = "€\uFFFD‚ƒ„…†‡ˆ‰Š‹Œ\uFFFDŽ\uFFFD\uFFFD‘’“”•–—˜™š›œ\uFFFDžŸ"
	if got := DecodeCharset(raw, "windows-1252"); got != want {
		t.Errorf("Windows-1252 bytes 0x80–0x9F = %q, want %q", got, want)
	}
}

func TestDecodeHeader(t *testing.T) {
	for raw, want := range map[string]string{
		"plain":                       "plain",
		"=?UTF-8?B?Y2Fmw6k=?=":        "café",
		"=?iso-8859-1?Q?caf=E9?=":     "café",
		"=?iso88591?B?6Q==?=":         "é",
		"=?windows-1252?Q?=93hi=94?=": "“hi”",
		"=?cp-1252?Q?=80?=":           "€",
		"=?windows-1251?B?z/Do4uXy?=": "Привет",
		"=?UTF-16BE?B?AEMAaABhAHQ=?=": "Chat",
		"=?UTF-16LE?B?YwBhAGYA6QA=?=": "café",
		"=?UTF-8?B?!!!?=":             "=?UTF-8?B?!!!?=",
	} {
		if got := DecodeHeader(raw); got != want {
			t.Errorf("DecodeHeader(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestDecodeTransfer(t *testing.T) {
	for _, tc := range []struct{ enc, raw, want string }{
		{" Base64 ", "Y2 Fm\r\nw6k=\t", "café"},
		{"base64", "Y2Fmw6k", "café"},
		{"quoted-printable", "caf=\r\n=C3=A9", "café"},
		{"7bit", "abc", "abc"},
		{"8bit", "\xe9", "\xe9"},
		{"base64", "not!valid", "not!valid"},
	} {
		if got := string(DecodeTransfer([]byte(tc.raw), tc.enc)); got != tc.want {
			t.Errorf("DecodeTransfer(%q, %q) = %q, want %q", tc.raw, tc.enc, got, tc.want)
		}
	}
}

func TestPartFileName(t *testing.T) {
	if got := PartFileName(" =?latin_1?Q?caf=E9.txt?= ", "other.txt"); got != "café.txt" {
		t.Errorf("disposition filename = %q", got)
	}
	if got := PartFileName("  ", " =?cp-1252?Q?=80.txt?= "); got != "€.txt" {
		t.Errorf("parameter filename = %q", got)
	}
}
