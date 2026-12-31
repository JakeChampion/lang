package main

import (
	_ "embed"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/jakechampion/lang/internal/syntax/fmtsource"
)

const bias = 1 << 23

type fullCase struct {
	from rune
	to   [3]rune
}

var fullUpper = []fullCase{
	{0x00DF, [3]rune{0x0053, 0x0053, 0x0000}},
	{0x0149, [3]rune{0x02BC, 0x004E, 0x0000}},
	{0x01F0, [3]rune{0x004A, 0x030C, 0x0000}},
	{0x0390, [3]rune{0x0399, 0x0308, 0x0301}},
	{0x03B0, [3]rune{0x03A5, 0x0308, 0x0301}},
	{0x0587, [3]rune{0x0535, 0x0552, 0x0000}},
	{0x1E96, [3]rune{0x0048, 0x0331, 0x0000}},
	{0x1E97, [3]rune{0x0054, 0x0308, 0x0000}},
	{0x1E98, [3]rune{0x0057, 0x030A, 0x0000}},
	{0x1E99, [3]rune{0x0059, 0x030A, 0x0000}},
	{0x1E9A, [3]rune{0x0041, 0x02BE, 0x0000}},
	{0x1F50, [3]rune{0x03A5, 0x0313, 0x0000}},
	{0x1F52, [3]rune{0x03A5, 0x0313, 0x0300}},
	{0x1F54, [3]rune{0x03A5, 0x0313, 0x0301}},
	{0x1F56, [3]rune{0x03A5, 0x0313, 0x0342}},
	{0x1F80, [3]rune{0x1F08, 0x0399, 0x0000}},
	{0x1F81, [3]rune{0x1F09, 0x0399, 0x0000}},
	{0x1F82, [3]rune{0x1F0A, 0x0399, 0x0000}},
	{0x1F83, [3]rune{0x1F0B, 0x0399, 0x0000}},
	{0x1F84, [3]rune{0x1F0C, 0x0399, 0x0000}},
	{0x1F85, [3]rune{0x1F0D, 0x0399, 0x0000}},
	{0x1F86, [3]rune{0x1F0E, 0x0399, 0x0000}},
	{0x1F87, [3]rune{0x1F0F, 0x0399, 0x0000}},
	{0x1F88, [3]rune{0x1F08, 0x0399, 0x0000}},
	{0x1F89, [3]rune{0x1F09, 0x0399, 0x0000}},
	{0x1F8A, [3]rune{0x1F0A, 0x0399, 0x0000}},
	{0x1F8B, [3]rune{0x1F0B, 0x0399, 0x0000}},
	{0x1F8C, [3]rune{0x1F0C, 0x0399, 0x0000}},
	{0x1F8D, [3]rune{0x1F0D, 0x0399, 0x0000}},
	{0x1F8E, [3]rune{0x1F0E, 0x0399, 0x0000}},
	{0x1F8F, [3]rune{0x1F0F, 0x0399, 0x0000}},
	{0x1F90, [3]rune{0x1F28, 0x0399, 0x0000}},
	{0x1F91, [3]rune{0x1F29, 0x0399, 0x0000}},
	{0x1F92, [3]rune{0x1F2A, 0x0399, 0x0000}},
	{0x1F93, [3]rune{0x1F2B, 0x0399, 0x0000}},
	{0x1F94, [3]rune{0x1F2C, 0x0399, 0x0000}},
	{0x1F95, [3]rune{0x1F2D, 0x0399, 0x0000}},
	{0x1F96, [3]rune{0x1F2E, 0x0399, 0x0000}},
	{0x1F97, [3]rune{0x1F2F, 0x0399, 0x0000}},
	{0x1F98, [3]rune{0x1F28, 0x0399, 0x0000}},
	{0x1F99, [3]rune{0x1F29, 0x0399, 0x0000}},
	{0x1F9A, [3]rune{0x1F2A, 0x0399, 0x0000}},
	{0x1F9B, [3]rune{0x1F2B, 0x0399, 0x0000}},
	{0x1F9C, [3]rune{0x1F2C, 0x0399, 0x0000}},
	{0x1F9D, [3]rune{0x1F2D, 0x0399, 0x0000}},
	{0x1F9E, [3]rune{0x1F2E, 0x0399, 0x0000}},
	{0x1F9F, [3]rune{0x1F2F, 0x0399, 0x0000}},
	{0x1FA0, [3]rune{0x1F68, 0x0399, 0x0000}},
	{0x1FA1, [3]rune{0x1F69, 0x0399, 0x0000}},
	{0x1FA2, [3]rune{0x1F6A, 0x0399, 0x0000}},
	{0x1FA3, [3]rune{0x1F6B, 0x0399, 0x0000}},
	{0x1FA4, [3]rune{0x1F6C, 0x0399, 0x0000}},
	{0x1FA5, [3]rune{0x1F6D, 0x0399, 0x0000}},
	{0x1FA6, [3]rune{0x1F6E, 0x0399, 0x0000}},
	{0x1FA7, [3]rune{0x1F6F, 0x0399, 0x0000}},
	{0x1FA8, [3]rune{0x1F68, 0x0399, 0x0000}},
	{0x1FA9, [3]rune{0x1F69, 0x0399, 0x0000}},
	{0x1FAA, [3]rune{0x1F6A, 0x0399, 0x0000}},
	{0x1FAB, [3]rune{0x1F6B, 0x0399, 0x0000}},
	{0x1FAC, [3]rune{0x1F6C, 0x0399, 0x0000}},
	{0x1FAD, [3]rune{0x1F6D, 0x0399, 0x0000}},
	{0x1FAE, [3]rune{0x1F6E, 0x0399, 0x0000}},
	{0x1FAF, [3]rune{0x1F6F, 0x0399, 0x0000}},
	{0x1FB2, [3]rune{0x1FBA, 0x0399, 0x0000}},
	{0x1FB3, [3]rune{0x0391, 0x0399, 0x0000}},
	{0x1FB4, [3]rune{0x0386, 0x0399, 0x0000}},
	{0x1FB6, [3]rune{0x0391, 0x0342, 0x0000}},
	{0x1FB7, [3]rune{0x0391, 0x0342, 0x0399}},
	{0x1FBC, [3]rune{0x0391, 0x0399, 0x0000}},
	{0x1FC2, [3]rune{0x1FCA, 0x0399, 0x0000}},
	{0x1FC3, [3]rune{0x0397, 0x0399, 0x0000}},
	{0x1FC4, [3]rune{0x0389, 0x0399, 0x0000}},
	{0x1FC6, [3]rune{0x0397, 0x0342, 0x0000}},
	{0x1FC7, [3]rune{0x0397, 0x0342, 0x0399}},
	{0x1FCC, [3]rune{0x0397, 0x0399, 0x0000}},
	{0x1FD2, [3]rune{0x0399, 0x0308, 0x0300}},
	{0x1FD3, [3]rune{0x0399, 0x0308, 0x0301}},
	{0x1FD6, [3]rune{0x0399, 0x0342, 0x0000}},
	{0x1FD7, [3]rune{0x0399, 0x0308, 0x0342}},
	{0x1FE2, [3]rune{0x03A5, 0x0308, 0x0300}},
	{0x1FE3, [3]rune{0x03A5, 0x0308, 0x0301}},
	{0x1FE4, [3]rune{0x03A1, 0x0313, 0x0000}},
	{0x1FE6, [3]rune{0x03A5, 0x0342, 0x0000}},
	{0x1FE7, [3]rune{0x03A5, 0x0308, 0x0342}},
	{0x1FF2, [3]rune{0x1FFA, 0x0399, 0x0000}},
	{0x1FF3, [3]rune{0x03A9, 0x0399, 0x0000}},
	{0x1FF4, [3]rune{0x038F, 0x0399, 0x0000}},
	{0x1FF6, [3]rune{0x03A9, 0x0342, 0x0000}},
	{0x1FF7, [3]rune{0x03A9, 0x0342, 0x0399}},
	{0x1FFC, [3]rune{0x03A9, 0x0399, 0x0000}},
	{0xFB00, [3]rune{0x0046, 0x0046, 0x0000}},
	{0xFB01, [3]rune{0x0046, 0x0049, 0x0000}},
	{0xFB02, [3]rune{0x0046, 0x004C, 0x0000}},
	{0xFB03, [3]rune{0x0046, 0x0046, 0x0049}},
	{0xFB04, [3]rune{0x0046, 0x0046, 0x004C}},
	{0xFB05, [3]rune{0x0053, 0x0054, 0x0000}},
	{0xFB06, [3]rune{0x0053, 0x0054, 0x0000}},
	{0xFB13, [3]rune{0x0544, 0x0546, 0x0000}},
	{0xFB14, [3]rune{0x0544, 0x0535, 0x0000}},
	{0xFB15, [3]rune{0x0544, 0x053B, 0x0000}},
	{0xFB16, [3]rune{0x054E, 0x0546, 0x0000}},
	{0xFB17, [3]rune{0x0544, 0x053D, 0x0000}},
}

var fullLower = []fullCase{
	{0x0130, [3]rune{0x0069, 0x0307, 0x0000}},
}

var foldExceptions = []fullCase{
	{0x00B5, [3]rune{0x03BC, 0x0000, 0x0000}},
	{0x00DF, [3]rune{0x0073, 0x0073, 0x0000}},
	{0x0130, [3]rune{0x0069, 0x0307, 0x0000}},
	{0x0149, [3]rune{0x02BC, 0x006E, 0x0000}},
	{0x017F, [3]rune{0x0073, 0x0000, 0x0000}},
	{0x01F0, [3]rune{0x006A, 0x030C, 0x0000}},
	{0x0345, [3]rune{0x03B9, 0x0000, 0x0000}},
	{0x0390, [3]rune{0x03B9, 0x0308, 0x0301}},
	{0x03B0, [3]rune{0x03C5, 0x0308, 0x0301}},
	{0x03C2, [3]rune{0x03C3, 0x0000, 0x0000}},
	{0x03D0, [3]rune{0x03B2, 0x0000, 0x0000}},
	{0x03D1, [3]rune{0x03B8, 0x0000, 0x0000}},
	{0x03D5, [3]rune{0x03C6, 0x0000, 0x0000}},
	{0x03D6, [3]rune{0x03C0, 0x0000, 0x0000}},
	{0x03F0, [3]rune{0x03BA, 0x0000, 0x0000}},
	{0x03F1, [3]rune{0x03C1, 0x0000, 0x0000}},
	{0x03F5, [3]rune{0x03B5, 0x0000, 0x0000}},
	{0x0587, [3]rune{0x0565, 0x0582, 0x0000}},
	{0x13A0, [3]rune{0x13A0, 0x0000, 0x0000}},
	{0x13A1, [3]rune{0x13A1, 0x0000, 0x0000}},
	{0x13A2, [3]rune{0x13A2, 0x0000, 0x0000}},
	{0x13A3, [3]rune{0x13A3, 0x0000, 0x0000}},
	{0x13A4, [3]rune{0x13A4, 0x0000, 0x0000}},
	{0x13A5, [3]rune{0x13A5, 0x0000, 0x0000}},
	{0x13A6, [3]rune{0x13A6, 0x0000, 0x0000}},
	{0x13A7, [3]rune{0x13A7, 0x0000, 0x0000}},
	{0x13A8, [3]rune{0x13A8, 0x0000, 0x0000}},
	{0x13A9, [3]rune{0x13A9, 0x0000, 0x0000}},
	{0x13AA, [3]rune{0x13AA, 0x0000, 0x0000}},
	{0x13AB, [3]rune{0x13AB, 0x0000, 0x0000}},
	{0x13AC, [3]rune{0x13AC, 0x0000, 0x0000}},
	{0x13AD, [3]rune{0x13AD, 0x0000, 0x0000}},
	{0x13AE, [3]rune{0x13AE, 0x0000, 0x0000}},
	{0x13AF, [3]rune{0x13AF, 0x0000, 0x0000}},
	{0x13B0, [3]rune{0x13B0, 0x0000, 0x0000}},
	{0x13B1, [3]rune{0x13B1, 0x0000, 0x0000}},
	{0x13B2, [3]rune{0x13B2, 0x0000, 0x0000}},
	{0x13B3, [3]rune{0x13B3, 0x0000, 0x0000}},
	{0x13B4, [3]rune{0x13B4, 0x0000, 0x0000}},
	{0x13B5, [3]rune{0x13B5, 0x0000, 0x0000}},
	{0x13B6, [3]rune{0x13B6, 0x0000, 0x0000}},
	{0x13B7, [3]rune{0x13B7, 0x0000, 0x0000}},
	{0x13B8, [3]rune{0x13B8, 0x0000, 0x0000}},
	{0x13B9, [3]rune{0x13B9, 0x0000, 0x0000}},
	{0x13BA, [3]rune{0x13BA, 0x0000, 0x0000}},
	{0x13BB, [3]rune{0x13BB, 0x0000, 0x0000}},
	{0x13BC, [3]rune{0x13BC, 0x0000, 0x0000}},
	{0x13BD, [3]rune{0x13BD, 0x0000, 0x0000}},
	{0x13BE, [3]rune{0x13BE, 0x0000, 0x0000}},
	{0x13BF, [3]rune{0x13BF, 0x0000, 0x0000}},
	{0x13C0, [3]rune{0x13C0, 0x0000, 0x0000}},
	{0x13C1, [3]rune{0x13C1, 0x0000, 0x0000}},
	{0x13C2, [3]rune{0x13C2, 0x0000, 0x0000}},
	{0x13C3, [3]rune{0x13C3, 0x0000, 0x0000}},
	{0x13C4, [3]rune{0x13C4, 0x0000, 0x0000}},
	{0x13C5, [3]rune{0x13C5, 0x0000, 0x0000}},
	{0x13C6, [3]rune{0x13C6, 0x0000, 0x0000}},
	{0x13C7, [3]rune{0x13C7, 0x0000, 0x0000}},
	{0x13C8, [3]rune{0x13C8, 0x0000, 0x0000}},
	{0x13C9, [3]rune{0x13C9, 0x0000, 0x0000}},
	{0x13CA, [3]rune{0x13CA, 0x0000, 0x0000}},
	{0x13CB, [3]rune{0x13CB, 0x0000, 0x0000}},
	{0x13CC, [3]rune{0x13CC, 0x0000, 0x0000}},
	{0x13CD, [3]rune{0x13CD, 0x0000, 0x0000}},
	{0x13CE, [3]rune{0x13CE, 0x0000, 0x0000}},
	{0x13CF, [3]rune{0x13CF, 0x0000, 0x0000}},
	{0x13D0, [3]rune{0x13D0, 0x0000, 0x0000}},
	{0x13D1, [3]rune{0x13D1, 0x0000, 0x0000}},
	{0x13D2, [3]rune{0x13D2, 0x0000, 0x0000}},
	{0x13D3, [3]rune{0x13D3, 0x0000, 0x0000}},
	{0x13D4, [3]rune{0x13D4, 0x0000, 0x0000}},
	{0x13D5, [3]rune{0x13D5, 0x0000, 0x0000}},
	{0x13D6, [3]rune{0x13D6, 0x0000, 0x0000}},
	{0x13D7, [3]rune{0x13D7, 0x0000, 0x0000}},
	{0x13D8, [3]rune{0x13D8, 0x0000, 0x0000}},
	{0x13D9, [3]rune{0x13D9, 0x0000, 0x0000}},
	{0x13DA, [3]rune{0x13DA, 0x0000, 0x0000}},
	{0x13DB, [3]rune{0x13DB, 0x0000, 0x0000}},
	{0x13DC, [3]rune{0x13DC, 0x0000, 0x0000}},
	{0x13DD, [3]rune{0x13DD, 0x0000, 0x0000}},
	{0x13DE, [3]rune{0x13DE, 0x0000, 0x0000}},
	{0x13DF, [3]rune{0x13DF, 0x0000, 0x0000}},
	{0x13E0, [3]rune{0x13E0, 0x0000, 0x0000}},
	{0x13E1, [3]rune{0x13E1, 0x0000, 0x0000}},
	{0x13E2, [3]rune{0x13E2, 0x0000, 0x0000}},
	{0x13E3, [3]rune{0x13E3, 0x0000, 0x0000}},
	{0x13E4, [3]rune{0x13E4, 0x0000, 0x0000}},
	{0x13E5, [3]rune{0x13E5, 0x0000, 0x0000}},
	{0x13E6, [3]rune{0x13E6, 0x0000, 0x0000}},
	{0x13E7, [3]rune{0x13E7, 0x0000, 0x0000}},
	{0x13E8, [3]rune{0x13E8, 0x0000, 0x0000}},
	{0x13E9, [3]rune{0x13E9, 0x0000, 0x0000}},
	{0x13EA, [3]rune{0x13EA, 0x0000, 0x0000}},
	{0x13EB, [3]rune{0x13EB, 0x0000, 0x0000}},
	{0x13EC, [3]rune{0x13EC, 0x0000, 0x0000}},
	{0x13ED, [3]rune{0x13ED, 0x0000, 0x0000}},
	{0x13EE, [3]rune{0x13EE, 0x0000, 0x0000}},
	{0x13EF, [3]rune{0x13EF, 0x0000, 0x0000}},
	{0x13F0, [3]rune{0x13F0, 0x0000, 0x0000}},
	{0x13F1, [3]rune{0x13F1, 0x0000, 0x0000}},
	{0x13F2, [3]rune{0x13F2, 0x0000, 0x0000}},
	{0x13F3, [3]rune{0x13F3, 0x0000, 0x0000}},
	{0x13F4, [3]rune{0x13F4, 0x0000, 0x0000}},
	{0x13F5, [3]rune{0x13F5, 0x0000, 0x0000}},
	{0x13F8, [3]rune{0x13F0, 0x0000, 0x0000}},
	{0x13F9, [3]rune{0x13F1, 0x0000, 0x0000}},
	{0x13FA, [3]rune{0x13F2, 0x0000, 0x0000}},
	{0x13FB, [3]rune{0x13F3, 0x0000, 0x0000}},
	{0x13FC, [3]rune{0x13F4, 0x0000, 0x0000}},
	{0x13FD, [3]rune{0x13F5, 0x0000, 0x0000}},
	{0x1C80, [3]rune{0x0432, 0x0000, 0x0000}},
	{0x1C81, [3]rune{0x0434, 0x0000, 0x0000}},
	{0x1C82, [3]rune{0x043E, 0x0000, 0x0000}},
	{0x1C83, [3]rune{0x0441, 0x0000, 0x0000}},
	{0x1C84, [3]rune{0x0442, 0x0000, 0x0000}},
	{0x1C85, [3]rune{0x0442, 0x0000, 0x0000}},
	{0x1C86, [3]rune{0x044A, 0x0000, 0x0000}},
	{0x1C87, [3]rune{0x0463, 0x0000, 0x0000}},
	{0x1C88, [3]rune{0xA64B, 0x0000, 0x0000}},
	{0x1E96, [3]rune{0x0068, 0x0331, 0x0000}},
	{0x1E97, [3]rune{0x0074, 0x0308, 0x0000}},
	{0x1E98, [3]rune{0x0077, 0x030A, 0x0000}},
	{0x1E99, [3]rune{0x0079, 0x030A, 0x0000}},
	{0x1E9A, [3]rune{0x0061, 0x02BE, 0x0000}},
	{0x1E9B, [3]rune{0x1E61, 0x0000, 0x0000}},
	{0x1E9E, [3]rune{0x0073, 0x0073, 0x0000}},
	{0x1F50, [3]rune{0x03C5, 0x0313, 0x0000}},
	{0x1F52, [3]rune{0x03C5, 0x0313, 0x0300}},
	{0x1F54, [3]rune{0x03C5, 0x0313, 0x0301}},
	{0x1F56, [3]rune{0x03C5, 0x0313, 0x0342}},
	{0x1F80, [3]rune{0x1F00, 0x03B9, 0x0000}},
	{0x1F81, [3]rune{0x1F01, 0x03B9, 0x0000}},
	{0x1F82, [3]rune{0x1F02, 0x03B9, 0x0000}},
	{0x1F83, [3]rune{0x1F03, 0x03B9, 0x0000}},
	{0x1F84, [3]rune{0x1F04, 0x03B9, 0x0000}},
	{0x1F85, [3]rune{0x1F05, 0x03B9, 0x0000}},
	{0x1F86, [3]rune{0x1F06, 0x03B9, 0x0000}},
	{0x1F87, [3]rune{0x1F07, 0x03B9, 0x0000}},
	{0x1F88, [3]rune{0x1F00, 0x03B9, 0x0000}},
	{0x1F89, [3]rune{0x1F01, 0x03B9, 0x0000}},
	{0x1F8A, [3]rune{0x1F02, 0x03B9, 0x0000}},
	{0x1F8B, [3]rune{0x1F03, 0x03B9, 0x0000}},
	{0x1F8C, [3]rune{0x1F04, 0x03B9, 0x0000}},
	{0x1F8D, [3]rune{0x1F05, 0x03B9, 0x0000}},
	{0x1F8E, [3]rune{0x1F06, 0x03B9, 0x0000}},
	{0x1F8F, [3]rune{0x1F07, 0x03B9, 0x0000}},
	{0x1F90, [3]rune{0x1F20, 0x03B9, 0x0000}},
	{0x1F91, [3]rune{0x1F21, 0x03B9, 0x0000}},
	{0x1F92, [3]rune{0x1F22, 0x03B9, 0x0000}},
	{0x1F93, [3]rune{0x1F23, 0x03B9, 0x0000}},
	{0x1F94, [3]rune{0x1F24, 0x03B9, 0x0000}},
	{0x1F95, [3]rune{0x1F25, 0x03B9, 0x0000}},
	{0x1F96, [3]rune{0x1F26, 0x03B9, 0x0000}},
	{0x1F97, [3]rune{0x1F27, 0x03B9, 0x0000}},
	{0x1F98, [3]rune{0x1F20, 0x03B9, 0x0000}},
	{0x1F99, [3]rune{0x1F21, 0x03B9, 0x0000}},
	{0x1F9A, [3]rune{0x1F22, 0x03B9, 0x0000}},
	{0x1F9B, [3]rune{0x1F23, 0x03B9, 0x0000}},
	{0x1F9C, [3]rune{0x1F24, 0x03B9, 0x0000}},
	{0x1F9D, [3]rune{0x1F25, 0x03B9, 0x0000}},
	{0x1F9E, [3]rune{0x1F26, 0x03B9, 0x0000}},
	{0x1F9F, [3]rune{0x1F27, 0x03B9, 0x0000}},
	{0x1FA0, [3]rune{0x1F60, 0x03B9, 0x0000}},
	{0x1FA1, [3]rune{0x1F61, 0x03B9, 0x0000}},
	{0x1FA2, [3]rune{0x1F62, 0x03B9, 0x0000}},
	{0x1FA3, [3]rune{0x1F63, 0x03B9, 0x0000}},
	{0x1FA4, [3]rune{0x1F64, 0x03B9, 0x0000}},
	{0x1FA5, [3]rune{0x1F65, 0x03B9, 0x0000}},
	{0x1FA6, [3]rune{0x1F66, 0x03B9, 0x0000}},
	{0x1FA7, [3]rune{0x1F67, 0x03B9, 0x0000}},
	{0x1FA8, [3]rune{0x1F60, 0x03B9, 0x0000}},
	{0x1FA9, [3]rune{0x1F61, 0x03B9, 0x0000}},
	{0x1FAA, [3]rune{0x1F62, 0x03B9, 0x0000}},
	{0x1FAB, [3]rune{0x1F63, 0x03B9, 0x0000}},
	{0x1FAC, [3]rune{0x1F64, 0x03B9, 0x0000}},
	{0x1FAD, [3]rune{0x1F65, 0x03B9, 0x0000}},
	{0x1FAE, [3]rune{0x1F66, 0x03B9, 0x0000}},
	{0x1FAF, [3]rune{0x1F67, 0x03B9, 0x0000}},
	{0x1FB2, [3]rune{0x1F70, 0x03B9, 0x0000}},
	{0x1FB3, [3]rune{0x03B1, 0x03B9, 0x0000}},
	{0x1FB4, [3]rune{0x03AC, 0x03B9, 0x0000}},
	{0x1FB6, [3]rune{0x03B1, 0x0342, 0x0000}},
	{0x1FB7, [3]rune{0x03B1, 0x0342, 0x03B9}},
	{0x1FBC, [3]rune{0x03B1, 0x03B9, 0x0000}},
	{0x1FBE, [3]rune{0x03B9, 0x0000, 0x0000}},
	{0x1FC2, [3]rune{0x1F74, 0x03B9, 0x0000}},
	{0x1FC3, [3]rune{0x03B7, 0x03B9, 0x0000}},
	{0x1FC4, [3]rune{0x03AE, 0x03B9, 0x0000}},
	{0x1FC6, [3]rune{0x03B7, 0x0342, 0x0000}},
	{0x1FC7, [3]rune{0x03B7, 0x0342, 0x03B9}},
	{0x1FCC, [3]rune{0x03B7, 0x03B9, 0x0000}},
	{0x1FD2, [3]rune{0x03B9, 0x0308, 0x0300}},
	{0x1FD3, [3]rune{0x03B9, 0x0308, 0x0301}},
	{0x1FD6, [3]rune{0x03B9, 0x0342, 0x0000}},
	{0x1FD7, [3]rune{0x03B9, 0x0308, 0x0342}},
	{0x1FE2, [3]rune{0x03C5, 0x0308, 0x0300}},
	{0x1FE3, [3]rune{0x03C5, 0x0308, 0x0301}},
	{0x1FE4, [3]rune{0x03C1, 0x0313, 0x0000}},
	{0x1FE6, [3]rune{0x03C5, 0x0342, 0x0000}},
	{0x1FE7, [3]rune{0x03C5, 0x0308, 0x0342}},
	{0x1FF2, [3]rune{0x1F7C, 0x03B9, 0x0000}},
	{0x1FF3, [3]rune{0x03C9, 0x03B9, 0x0000}},
	{0x1FF4, [3]rune{0x03CE, 0x03B9, 0x0000}},
	{0x1FF6, [3]rune{0x03C9, 0x0342, 0x0000}},
	{0x1FF7, [3]rune{0x03C9, 0x0342, 0x03B9}},
	{0x1FFC, [3]rune{0x03C9, 0x03B9, 0x0000}},
	{0xAB70, [3]rune{0x13A0, 0x0000, 0x0000}},
	{0xAB71, [3]rune{0x13A1, 0x0000, 0x0000}},
	{0xAB72, [3]rune{0x13A2, 0x0000, 0x0000}},
	{0xAB73, [3]rune{0x13A3, 0x0000, 0x0000}},
	{0xAB74, [3]rune{0x13A4, 0x0000, 0x0000}},
	{0xAB75, [3]rune{0x13A5, 0x0000, 0x0000}},
	{0xAB76, [3]rune{0x13A6, 0x0000, 0x0000}},
	{0xAB77, [3]rune{0x13A7, 0x0000, 0x0000}},
	{0xAB78, [3]rune{0x13A8, 0x0000, 0x0000}},
	{0xAB79, [3]rune{0x13A9, 0x0000, 0x0000}},
	{0xAB7A, [3]rune{0x13AA, 0x0000, 0x0000}},
	{0xAB7B, [3]rune{0x13AB, 0x0000, 0x0000}},
	{0xAB7C, [3]rune{0x13AC, 0x0000, 0x0000}},
	{0xAB7D, [3]rune{0x13AD, 0x0000, 0x0000}},
	{0xAB7E, [3]rune{0x13AE, 0x0000, 0x0000}},
	{0xAB7F, [3]rune{0x13AF, 0x0000, 0x0000}},
	{0xAB80, [3]rune{0x13B0, 0x0000, 0x0000}},
	{0xAB81, [3]rune{0x13B1, 0x0000, 0x0000}},
	{0xAB82, [3]rune{0x13B2, 0x0000, 0x0000}},
	{0xAB83, [3]rune{0x13B3, 0x0000, 0x0000}},
	{0xAB84, [3]rune{0x13B4, 0x0000, 0x0000}},
	{0xAB85, [3]rune{0x13B5, 0x0000, 0x0000}},
	{0xAB86, [3]rune{0x13B6, 0x0000, 0x0000}},
	{0xAB87, [3]rune{0x13B7, 0x0000, 0x0000}},
	{0xAB88, [3]rune{0x13B8, 0x0000, 0x0000}},
	{0xAB89, [3]rune{0x13B9, 0x0000, 0x0000}},
	{0xAB8A, [3]rune{0x13BA, 0x0000, 0x0000}},
	{0xAB8B, [3]rune{0x13BB, 0x0000, 0x0000}},
	{0xAB8C, [3]rune{0x13BC, 0x0000, 0x0000}},
	{0xAB8D, [3]rune{0x13BD, 0x0000, 0x0000}},
	{0xAB8E, [3]rune{0x13BE, 0x0000, 0x0000}},
	{0xAB8F, [3]rune{0x13BF, 0x0000, 0x0000}},
	{0xAB90, [3]rune{0x13C0, 0x0000, 0x0000}},
	{0xAB91, [3]rune{0x13C1, 0x0000, 0x0000}},
	{0xAB92, [3]rune{0x13C2, 0x0000, 0x0000}},
	{0xAB93, [3]rune{0x13C3, 0x0000, 0x0000}},
	{0xAB94, [3]rune{0x13C4, 0x0000, 0x0000}},
	{0xAB95, [3]rune{0x13C5, 0x0000, 0x0000}},
	{0xAB96, [3]rune{0x13C6, 0x0000, 0x0000}},
	{0xAB97, [3]rune{0x13C7, 0x0000, 0x0000}},
	{0xAB98, [3]rune{0x13C8, 0x0000, 0x0000}},
	{0xAB99, [3]rune{0x13C9, 0x0000, 0x0000}},
	{0xAB9A, [3]rune{0x13CA, 0x0000, 0x0000}},
	{0xAB9B, [3]rune{0x13CB, 0x0000, 0x0000}},
	{0xAB9C, [3]rune{0x13CC, 0x0000, 0x0000}},
	{0xAB9D, [3]rune{0x13CD, 0x0000, 0x0000}},
	{0xAB9E, [3]rune{0x13CE, 0x0000, 0x0000}},
	{0xAB9F, [3]rune{0x13CF, 0x0000, 0x0000}},
	{0xABA0, [3]rune{0x13D0, 0x0000, 0x0000}},
	{0xABA1, [3]rune{0x13D1, 0x0000, 0x0000}},
	{0xABA2, [3]rune{0x13D2, 0x0000, 0x0000}},
	{0xABA3, [3]rune{0x13D3, 0x0000, 0x0000}},
	{0xABA4, [3]rune{0x13D4, 0x0000, 0x0000}},
	{0xABA5, [3]rune{0x13D5, 0x0000, 0x0000}},
	{0xABA6, [3]rune{0x13D6, 0x0000, 0x0000}},
	{0xABA7, [3]rune{0x13D7, 0x0000, 0x0000}},
	{0xABA8, [3]rune{0x13D8, 0x0000, 0x0000}},
	{0xABA9, [3]rune{0x13D9, 0x0000, 0x0000}},
	{0xABAA, [3]rune{0x13DA, 0x0000, 0x0000}},
	{0xABAB, [3]rune{0x13DB, 0x0000, 0x0000}},
	{0xABAC, [3]rune{0x13DC, 0x0000, 0x0000}},
	{0xABAD, [3]rune{0x13DD, 0x0000, 0x0000}},
	{0xABAE, [3]rune{0x13DE, 0x0000, 0x0000}},
	{0xABAF, [3]rune{0x13DF, 0x0000, 0x0000}},
	{0xABB0, [3]rune{0x13E0, 0x0000, 0x0000}},
	{0xABB1, [3]rune{0x13E1, 0x0000, 0x0000}},
	{0xABB2, [3]rune{0x13E2, 0x0000, 0x0000}},
	{0xABB3, [3]rune{0x13E3, 0x0000, 0x0000}},
	{0xABB4, [3]rune{0x13E4, 0x0000, 0x0000}},
	{0xABB5, [3]rune{0x13E5, 0x0000, 0x0000}},
	{0xABB6, [3]rune{0x13E6, 0x0000, 0x0000}},
	{0xABB7, [3]rune{0x13E7, 0x0000, 0x0000}},
	{0xABB8, [3]rune{0x13E8, 0x0000, 0x0000}},
	{0xABB9, [3]rune{0x13E9, 0x0000, 0x0000}},
	{0xABBA, [3]rune{0x13EA, 0x0000, 0x0000}},
	{0xABBB, [3]rune{0x13EB, 0x0000, 0x0000}},
	{0xABBC, [3]rune{0x13EC, 0x0000, 0x0000}},
	{0xABBD, [3]rune{0x13ED, 0x0000, 0x0000}},
	{0xABBE, [3]rune{0x13EE, 0x0000, 0x0000}},
	{0xABBF, [3]rune{0x13EF, 0x0000, 0x0000}},
	{0xFB00, [3]rune{0x0066, 0x0066, 0x0000}},
	{0xFB01, [3]rune{0x0066, 0x0069, 0x0000}},
	{0xFB02, [3]rune{0x0066, 0x006C, 0x0000}},
	{0xFB03, [3]rune{0x0066, 0x0066, 0x0069}},
	{0xFB04, [3]rune{0x0066, 0x0066, 0x006C}},
	{0xFB05, [3]rune{0x0073, 0x0074, 0x0000}},
	{0xFB06, [3]rune{0x0073, 0x0074, 0x0000}},
	{0xFB13, [3]rune{0x0574, 0x0576, 0x0000}},
	{0xFB14, [3]rune{0x0574, 0x0565, 0x0000}},
	{0xFB15, [3]rune{0x0574, 0x056B, 0x0000}},
	{0xFB16, [3]rune{0x057E, 0x0576, 0x0000}},
	{0xFB17, [3]rune{0x0574, 0x056D, 0x0000}},
}

const (
	fieldChars = 4
	recChars   = 5 * fieldChars
	rangeChars = 2 * fieldChars
	fullChars  = 4 * fieldChars
)

func enc6(d int) byte {
	if d < 44 {
		return byte(48 + d)
	}
	return byte(93 + d - 44)
}

func dec6(c byte) int {
	if c <= 91 {
		return int(c) - 48
	}
	return int(c) - 49
}

func encField(b *strings.Builder, v int) {
	if v < 0 || v >= 1<<24 {
		panic(fmt.Sprintf("unicodegen: field %d out of 24-bit range", v))
	}
	b.WriteByte(enc6((v >> 18) & 63))
	b.WriteByte(enc6((v >> 12) & 63))
	b.WriteByte(enc6((v >> 6) & 63))
	b.WriteByte(enc6(v & 63))
}

func decField(t string, i int) int {
	return dec6(t[i])<<18 | dec6(t[i+1])<<12 | dec6(t[i+2])<<6 | dec6(t[i+3])
}

type run struct {
	lo, hi rune
	kind   int
	du, dl int
}

func deltaUpper(r rune) int { return int(unicode.ToUpper(r)) - int(r) }
func deltaLower(r rune) int { return int(unicode.ToLower(r)) - int(r) }

func startsAlt(r rune) bool {
	return deltaUpper(r) == 0 && deltaLower(r) == 1
}

func altHolds(lo, cp rune) bool {
	if (cp-lo)&1 == 0 {
		return deltaUpper(cp) == 0 && deltaLower(cp) == 1
	}
	return deltaUpper(cp) == -1 && deltaLower(cp) == 0
}

const minAltRun = 4

func caseRuns() []run {
	var runs []run
	for r := rune(0); r <= unicode.MaxRune; {
		du, dl := deltaUpper(r), deltaLower(r)
		if du == 0 && dl == 0 {
			r++
			continue
		}
		if startsAlt(r) {
			hi := r
			for hi < unicode.MaxRune && altHolds(r, hi+1) {
				hi++
			}
			if hi-r+1 >= minAltRun {
				runs = append(runs, run{lo: r, hi: hi, kind: 1})
				r = hi + 1
				continue
			}
		}
		hi := r
		for hi < unicode.MaxRune && deltaUpper(hi+1) == du && deltaLower(hi+1) == dl {
			hi++
		}
		runs = append(runs, run{lo: r, hi: hi, du: du, dl: dl})
		r = hi + 1
	}
	return runs
}

func encodeCase(runs []run) string {
	var b strings.Builder
	for _, rn := range runs {
		encField(&b, int(rn.lo))
		encField(&b, int(rn.hi))
		encField(&b, rn.kind)
		encField(&b, rn.du+bias)
		encField(&b, rn.dl+bias)
	}
	return b.String()
}

func applyCase(t string, cp int, wantUpper bool) int {
	lo, hi := 0, len(t)/recChars-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		base := mid * recChars
		rlo := decField(t, base)
		if cp < rlo {
			hi = mid - 1
			continue
		}
		if cp > decField(t, base+fieldChars) {
			lo = mid + 1
			continue
		}
		if decField(t, base+2*fieldChars) == 0 {
			if wantUpper {
				return cp + decField(t, base+3*fieldChars) - bias
			}
			return cp + decField(t, base+4*fieldChars) - bias
		}
		odd := (cp - rlo) & 1
		if wantUpper {
			return cp - odd
		}
		return cp + 1 - odd
	}
	return cp
}

func coalesce(pred func(rune) bool) [][2]rune {
	var out [][2]rune
	inRun := false
	var lo, prev rune
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if pred(r) {
			if !inRun {
				inRun, lo = true, r
			}
			prev = r
		} else if inRun {
			out = append(out, [2]rune{lo, prev})
			inRun = false
		}
	}
	if inRun {
		out = append(out, [2]rune{lo, prev})
	}
	return out
}

func encodeRanges(rs [][2]rune) string {
	var b strings.Builder
	for _, r := range rs {
		encField(&b, int(r[0]))
		encField(&b, int(r[1]))
	}
	return b.String()
}

func encodeFull(fs []fullCase) string {
	var b strings.Builder
	for _, f := range fs {
		encField(&b, int(f.from))
		for _, r := range f.to {
			encField(&b, int(r))
		}
	}
	return b.String()
}

// pageShift gives pages of 128 code points. pageLimit is the most pages that
// an index holds. The rows above the last page are one span.
const (
	pageShift = 7
	pageLimit = 0x20000 >> pageShift
)

// pageIndex gives the index of the table t, whose rows have rowChars digits
// and are in order. hiField is the field that holds the last code point of a
// row. Entry p is the first row whose last code point is not below page p,
// as two digits. The index stops one page after the last row, so a code
// point above its pages starts at the last entry.
func pageIndex(t string, rowChars, hiField int) string {
	n := len(t) / rowChars
	if n == 0 || n >= 1<<12 {
		panic(fmt.Sprintf("unicodegen: a page index needs 1 to 4095 rows, got %d", n))
	}
	hi := func(r int) int { return decField(t, r*rowChars+hiField*fieldChars) }
	pages := min(pageLimit, hi(n-1)>>pageShift+1)
	var b strings.Builder
	row := 0
	for p := 0; p <= pages; p++ {
		for row < n && hi(row) < p<<pageShift {
			row++
		}
		b.WriteByte(enc6(row >> 6))
		b.WriteByte(enc6(row & 63))
	}
	return b.String()
}

// pageRows mirrors _rows of the generated module.
func pageRows(x string, n, cp int) (lo, hi int) {
	last := len(x)/2 - 1
	p := min(cp>>pageShift, last)
	entry := func(p int) int { return dec6(x[2*p])<<6 | dec6(x[2*p+1]) }
	if p == last {
		return entry(p), n - 1
	}
	return entry(p), min(entry(p+1), n-1)
}

// verifyPageIndex checks that the rows the index gives for each code point
// of a row hold that row, and that the index gives rows of the table for
// each other code point.
func verifyPageIndex(name, t, x string, rowChars, hiField int) {
	n := len(t) / rowChars
	holds := func(cp, r int) {
		lo, hi := pageRows(x, n, cp)
		if lo < 0 || hi >= n || r >= 0 && (r < lo || r > hi) {
			panic(fmt.Sprintf("unicodegen: %s: the index gives rows %d to %d of %d for U+%04X of row %d", name, lo, hi, n, cp, r))
		}
	}
	for r := 0; r < n; r++ {
		for cp := decField(t, r*rowChars); cp <= decField(t, r*rowChars+hiField*fieldChars); cp++ {
			holds(cp, r)
		}
	}
	for cp := 0; cp <= unicode.MaxRune; cp++ {
		holds(cp, -1)
	}
}

// emitIndexed writes the table and its page index.
func emitIndexed(b *strings.Builder, name, index, table string, rowChars, hiField int) int {
	x := pageIndex(table, rowChars, hiField)
	verifyPageIndex(name, table, x, rowChars, hiField)
	emitTable(b, name, table)
	emitTable(b, index, x)
	return len(x)
}

// A staged table holds a value for each code point in three stages, as
// _staged and _staged_bit of the generated module read it. The index has two
// digits for each superpage of 4096 code points: the number of its chunk of
// pages. A chunk has two digits for each of its 32 pages: the number of the
// block of that page. Chunks and blocks that are the same are stored one
// time. A block of values has one digit, from 0 to 63, for each code point
// of its page. A block of bits has one digit, from 0 to 15, for each four
// code points, with the first in the low bit. The index stops after the last
// superpage with a value that is not 0, and each code point above it has the
// value 0.
type staged struct {
	index, chunks, blocks string
	bits                  bool
}

const (
	superShift = 12
	chunkPages = 1 << (superShift - pageShift)
)

func stageTable(name string, bits bool, value func(rune) int) staged {
	supers := 0
	for cp := rune(0); cp <= unicode.MaxRune; cp++ {
		if value(cp) != 0 {
			supers = int(cp)>>superShift + 1
		}
	}
	var x, y, t strings.Builder
	blocks, chunks := map[string]int{}, map[string]int{}
	id := func(seen map[string]int, out *strings.Builder, s string) int {
		n, ok := seen[s]
		if !ok {
			n = len(seen)
			seen[s] = n
			out.WriteString(s)
		}
		if n >= 1<<12 {
			panic(fmt.Sprintf("unicodegen: %s: more than 4096 blocks or chunks", name))
		}
		return n
	}
	digits := func(b *strings.Builder, n int) {
		b.WriteByte(enc6(n >> 6))
		b.WriteByte(enc6(n & 63))
	}
	for sp := 0; sp < supers; sp++ {
		var chunk strings.Builder
		for p := sp * chunkPages; p < (sp+1)*chunkPages; p++ {
			var blk strings.Builder
			for k := 0; k < 1<<pageShift; k++ {
				v := value(rune(p<<pageShift + k))
				if v < 0 || v >= 64 || bits && v > 1 {
					panic(fmt.Sprintf("unicodegen: %s: value %d of U+%04X does not fit", name, v, p<<pageShift+k))
				}
				switch {
				case !bits:
					blk.WriteByte(enc6(v))
				case k%4 == 3:
					d := 0
					for j := 0; j < 4; j++ {
						d |= value(rune(p<<pageShift+k-3+j)) << j
					}
					blk.WriteByte(enc6(d))
				}
			}
			digits(&chunk, id(blocks, &t, blk.String()))
		}
		digits(&x, id(chunks, &y, chunk.String()))
	}
	st := staged{index: x.String(), chunks: y.String(), blocks: t.String(), bits: bits}
	for cp := rune(0); cp <= unicode.MaxRune; cp++ {
		if got, want := st.at(int(cp)), value(cp); got != want {
			panic(fmt.Sprintf("unicodegen: %s(U+%04X) = %d, want %d", name, cp, got, want))
		}
	}
	return st
}

// at mirrors _staged and _staged_bit of the generated module.
func (st staged) at(cp int) int {
	sp := cp >> superShift
	if sp >= len(st.index)/2 {
		return 0
	}
	two := func(t string, i int) int { return dec6(t[i])<<6 | dec6(t[i+1]) }
	b := two(st.chunks, two(st.index, 2*sp)*2*chunkPages+2*(cp>>pageShift&(chunkPages-1)))
	k := cp & (1<<pageShift - 1)
	if st.bits {
		return dec6(st.blocks[b<<(pageShift-2)+k>>2]) >> (k & 3) & 1
	}
	return dec6(st.blocks[b<<pageShift+k])
}

// stageBits is stageTable for a set of code points.
func stageBits(name string, in func(rune) bool) staged {
	return stageTable(name, true, func(r rune) int {
		if in(r) {
			return 1
		}
		return 0
	})
}

// emitStaged writes the blocks, the chunks and the index of st as the
// tables of name.
func emitStaged(b *strings.Builder, name string, st staged) int {
	emitTable(b, name+"_table", st.blocks)
	emitTable(b, name+"_pages", st.chunks)
	emitTable(b, name+"_index", st.index)
	return len(st.blocks) + len(st.chunks) + len(st.index)
}

func inRanges(t string, cp int) bool {
	lo, hi := 0, len(t)/rangeChars-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		base := mid * rangeChars
		switch {
		case cp < decField(t, base):
			hi = mid - 1
		case cp > decField(t, base+fieldChars):
			lo = mid + 1
		default:
			return true
		}
	}
	return false
}

func verify(caseT string, classes map[string]classTable) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if got, want := applyCase(caseT, int(r), true), int(unicode.ToUpper(r)); got != want {
			panic(fmt.Sprintf("unicodegen: to_upper(U+%04X) = U+%04X, want U+%04X", r, got, want))
		}
		if got, want := applyCase(caseT, int(r), false), int(unicode.ToLower(r)); got != want {
			panic(fmt.Sprintf("unicodegen: to_lower(U+%04X) = U+%04X, want U+%04X", r, got, want))
		}
	}
	names := make([]string, 0, len(classes))
	for name := range classes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		c := classes[name]
		for r := rune(0); r <= unicode.MaxRune; r++ {
			if got, want := inRanges(c.table, int(r)), c.pred(r); got != want {
				panic(fmt.Sprintf("unicodegen: %s(U+%04X) = %v, want %v", name, r, got, want))
			}
		}
	}
}

type classTable struct {
	table string
	pred  func(rune) bool
	count int
}

func emitTable(b *strings.Builder, name, table string) {
	fmt.Fprintf(b, "function %s(): string {\n    return \"%s\";\n}\n\n", name, table)
}

func tables() (caseT string, runs []run, classes map[string]classTable) {
	runs = caseRuns()
	caseT = encodeCase(runs)

	classes = map[string]classTable{}
	addClass := func(name string, pred func(rune) bool) {
		rs := coalesce(pred)
		classes[name] = classTable{table: encodeRanges(rs), pred: pred, count: len(rs)}
	}
	addClass("letter", unicode.IsLetter)
	addClass("digit", func(r rune) bool { return unicode.Is(unicode.Nd, r) })
	addClass("space", unicode.IsSpace)
	addClass("upper", unicode.IsUpper)
	addClass("lower", unicode.IsLower)
	addClass("cased", isCased)
	addClass("caseignorable", isCaseIgnorable)
	addClass("mark", unicode.IsMark)

	verify(caseT, classes)
	return caseT, runs, classes
}

var wordBreakMid = map[rune]bool{
	0x0027: true,
	0x002E: true,
	0x003A: true,
	0x00B7: true,
	0x0387: true,
	0x055F: true,
	0x05F4: true,
	0x2018: true,
	0x2019: true,
	0x2024: true,
	0x2027: true,
	0xFE13: true,
	0xFE52: true,
	0xFE55: true,
	0xFF07: true,
	0xFF0E: true,
	0xFF1A: true,
}

func isCased(r rune) bool {
	return unicode.Is(unicode.Lu, r) || unicode.Is(unicode.Ll, r) ||
		unicode.Is(unicode.Lt, r) ||
		unicode.Is(unicode.Other_Uppercase, r) ||
		unicode.Is(unicode.Other_Lowercase, r)
}

func isCaseIgnorable(r rune) bool {
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) ||
		unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Lm, r) ||
		unicode.Is(unicode.Sk, r) || wordBreakMid[r]
}

//go:embed normdata.txt
var normData string

type cccRun struct {
	lo, hi rune
	ccc    int
}

type decomp struct {
	cp rune
	to [4]rune
}

type primary struct {
	a, b, cp rune
}

const (
	decompChars  = 5 * fieldChars
	composeChars = 3 * fieldChars
)

const (
	hangulSBase  = 0xAC00
	hangulLBase  = 0x1100
	hangulVBase  = 0x1161
	hangulTBase  = 0x11A7
	hangulTCount = 28
	hangulNCount = 588
	hangulSCount = 11172
)

func normDataVersion() string {
	for _, line := range strings.Split(normData, "\n") {
		if strings.HasPrefix(line, "# UCD ") {
			return strings.Fields(strings.TrimPrefix(line, "# UCD "))[0]
		}
	}
	panic("unicodegen: normdata.txt names no UCD version")
}

func parseNormData() (cccs []cccRun, decomps []decomp, prims []primary) {
	ccc := map[rune]int{}
	for _, line := range strings.Split(normData, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, ";")
		if len(f) < 2 {
			panic("unicodegen: malformed normdata line: " + line)
		}
		cp := rune(mustHex(f[1]))
		switch f[0] {
		case "C":
			v, err := strconv.Atoi(f[2])
			if err != nil {
				panic("unicodegen: bad combining class: " + line)
			}
			ccc[cp] = v
		case "D":
			var d decomp
			d.cp = cp
			parts := strings.Fields(f[2])
			if len(parts) == 0 || len(parts) > len(d.to) {
				panic("unicodegen: decomposition arity out of range: " + line)
			}
			for i, p := range parts {
				d.to[i] = rune(mustHex(p))
			}
			decomps = append(decomps, d)
		case "S":
			// One-step decompositions; parseNormSteps reads them.
		case "P":
			parts := strings.Fields(f[2])
			if len(parts) != 2 {
				panic("unicodegen: primary composite must have two parts: " + line)
			}
			prims = append(prims, primary{a: rune(mustHex(parts[0])), b: rune(mustHex(parts[1])), cp: cp})
		default:
			panic("unicodegen: unknown normdata record: " + line)
		}
	}

	keys := make([]rune, 0, len(ccc))
	for cp := range ccc {
		keys = append(keys, cp)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, cp := range keys {
		if n := len(cccs); n > 0 && cccs[n-1].hi == cp-1 && cccs[n-1].ccc == ccc[cp] {
			cccs[n-1].hi = cp
			continue
		}
		cccs = append(cccs, cccRun{lo: cp, hi: cp, ccc: ccc[cp]})
	}

	sort.Slice(decomps, func(i, j int) bool { return decomps[i].cp < decomps[j].cp })
	sort.Slice(prims, func(i, j int) bool {
		if prims[i].a != prims[j].a {
			return prims[i].a < prims[j].a
		}
		return prims[i].b < prims[j].b
	})
	return cccs, decomps, prims
}

// A one-step canonical decomposition that is not the full expansion: a,
// then b or 0 for a singleton.
type normStep struct {
	cp, a, b rune
}

const stepChars = 3 * fieldChars

func parseNormSteps() (steps []normStep) {
	for _, line := range strings.Split(normData, "\n") {
		if !strings.HasPrefix(line, "S;") {
			continue
		}
		f := strings.Split(line, ";")
		parts := strings.Fields(f[2])
		if len(parts) == 0 || len(parts) > 2 {
			panic("unicodegen: one-step decomposition arity out of range: " + line)
		}
		st := normStep{cp: rune(mustHex(f[1])), a: rune(mustHex(parts[0]))}
		if len(parts) == 2 {
			st.b = rune(mustHex(parts[1]))
		}
		steps = append(steps, st)
	}
	sort.Slice(steps, func(i, j int) bool { return steps[i].cp < steps[j].cp })
	return steps
}

func encodeSteps(steps []normStep) string {
	var b strings.Builder
	for _, st := range steps {
		encField(&b, int(st.cp))
		encField(&b, int(st.a))
		encField(&b, int(st.b))
	}
	return b.String()
}

func decodeStep(t string, cp int) (a, b rune, ok bool) {
	lo, hi := 0, len(t)/stepChars-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		base := mid * stepChars
		switch from := decField(t, base); {
		case cp < from:
			hi = mid - 1
		case cp > from:
			lo = mid + 1
		default:
			return rune(decField(t, base+fieldChars)), rune(decField(t, base+2*fieldChars)), true
		}
	}
	return 0, 0, false
}

// verifySteps checks the table, and that each step expands to the full
// decomposition of its code point.
func verifySteps(stepT string, steps []normStep, decomps []decomp) {
	full := make(map[rune][]rune, len(decomps))
	for _, d := range decomps {
		for _, r := range d.to {
			if r != 0 {
				full[d.cp] = append(full[d.cp], r)
			}
		}
	}
	expand := func(r rune) []rune {
		if f, ok := full[r]; ok {
			return f
		}
		return []rune{r}
	}
	for _, st := range steps {
		a, b, ok := decodeStep(stepT, int(st.cp))
		if !ok || a != st.a || b != st.b {
			panic(fmt.Sprintf("unicodegen: step(U+%04X) = %04X %04X (%v), want %04X %04X", st.cp, a, b, ok, st.a, st.b))
		}
		got := expand(st.a)
		if st.b != 0 {
			got = append(append([]rune{}, got...), expand(st.b)...)
		}
		if fmt.Sprint(got) != fmt.Sprint(full[st.cp]) {
			panic(fmt.Sprintf("unicodegen: step of U+%04X expands to %X, want %X", st.cp, got, full[st.cp]))
		}
	}
}

func mustHex(s string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 16, 32)
	if err != nil {
		panic("unicodegen: bad hex field " + s)
	}
	return v
}

// A cccTable gives each code point the index of its combining class in
// values, which has two digits for each class.
type cccTable struct {
	staged
	values string
}

func encodeCCC(rs []cccRun) cccTable {
	class := map[rune]int{}
	classes := []int{0}
	for _, r := range rs {
		for cp := r.lo; cp <= r.hi; cp++ {
			class[cp] = r.ccc
		}
		if !slices.Contains(classes, r.ccc) {
			classes = append(classes, r.ccc)
		}
	}
	slices.Sort(classes)
	if len(classes) > 64 {
		panic(fmt.Sprintf("unicodegen: %d combining classes do not fit one digit", len(classes)))
	}
	at := map[int]int{}
	var v strings.Builder
	for i, c := range classes {
		at[c] = i
		v.WriteByte(enc6(c >> 6))
		v.WriteByte(enc6(c & 63))
	}
	st := stageTable("ccc", false, func(cp rune) int { return at[class[cp]] })
	return cccTable{staged: st, values: v.String()}
}

func encodeDecomp(ds []decomp) string {
	var b strings.Builder
	for _, d := range ds {
		encField(&b, int(d.cp))
		for _, r := range d.to {
			encField(&b, int(r))
		}
	}
	return b.String()
}

func encodeCompose(ps []primary) string {
	var b strings.Builder
	for _, p := range ps {
		encField(&b, int(p.a))
		encField(&b, int(p.b))
		encField(&b, int(p.cp))
	}
	return b.String()
}

func verifyNorm(cccT cccTable, decompT, composeT string, cccs []cccRun, decomps []decomp, prims []primary) {
	classOf := func(cp rune) int {
		for _, r := range cccs {
			if cp >= r.lo && cp <= r.hi {
				return r.ccc
			}
		}
		return 0
	}
	for _, r := range cccs {
		for cp := r.lo; cp <= r.hi; cp++ {
			if got := decodeCCC(cccT, int(cp)); got != r.ccc {
				panic(fmt.Sprintf("unicodegen: ccc(U+%04X) = %d, want %d", cp, got, r.ccc))
			}
		}
	}
	for _, d := range decomps {
		got, ok := decodeDecomp(decompT, int(d.cp))
		if !ok || got != d.to {
			panic(fmt.Sprintf("unicodegen: decomp(U+%04X) = %v (%v), want %v", d.cp, got, ok, d.to))
		}
		if hangulSBase <= d.cp && d.cp < hangulSBase+hangulSCount {
			panic(fmt.Sprintf("unicodegen: Hangul U+%04X must decompose arithmetically, not by table", d.cp))
		}
	}
	for _, p := range prims {
		if got := decodeCompose(composeT, int(p.a), int(p.b)); got != int(p.cp) {
			panic(fmt.Sprintf("unicodegen: compose(U+%04X,U+%04X) = U+%04X, want U+%04X", p.a, p.b, got, p.cp))
		}
		if ca, cb := classOf(p.a), classOf(p.b); ca != 0 && ca > cb {
			panic(fmt.Sprintf("unicodegen: primary composite U+%04X has misordered pair", p.cp))
		}
	}
}

func decodeCCC(t cccTable, cp int) int {
	k := t.at(cp)
	return dec6(t.values[2*k])<<6 | dec6(t.values[2*k+1])
}

func decodeDecomp(t string, cp int) ([4]rune, bool) {
	lo, hi := 0, len(t)/decompChars-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		base := mid * decompChars
		switch {
		case cp < decField(t, base):
			hi = mid - 1
		case cp > decField(t, base):
			lo = mid + 1
		default:
			var out [4]rune
			for i := range out {
				out[i] = rune(decField(t, base+(i+1)*fieldChars))
			}
			return out, true
		}
	}
	return [4]rune{}, false
}

func decodeCompose(t string, a, b int) int {
	lo, hi := 0, len(t)/composeChars-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		base := mid * composeChars
		ka, kb := decField(t, base), decField(t, base+fieldChars)
		switch {
		case a < ka || (a == ka && b < kb):
			hi = mid - 1
		case a > ka || (a == ka && b > kb):
			lo = mid + 1
		default:
			return decField(t, base+2*fieldChars)
		}
	}
	return 0
}

//go:embed gcbdata.txt
var gcbData string

const (
	gcbOther = iota
	gcbCR
	gcbLF
	gcbControl
	gcbExtend
	gcbZWJ
	gcbRegionalIndicator
	gcbPrepend
	gcbSpacingMark
	gcbL
	gcbV
	gcbT
	gcbLV
	gcbLVT
	gcbClassCount
)

var gcbNames = map[string]int{
	"CR": gcbCR, "LF": gcbLF, "CONTROL": gcbControl,
	"EXTEND": gcbExtend, "ZWJ": gcbZWJ,
	"REGIONAL_INDICATOR": gcbRegionalIndicator,
	"PREPEND":            gcbPrepend, "SPACINGMARK": gcbSpacingMark,
	"L": gcbL, "V": gcbV, "T": gcbT, "LV": gcbLV, "LVT": gcbLVT,
}

const gcbChars = 3 * fieldChars

type gcbRun struct {
	lo, hi rune
	class  int
}

func parseGCBData() (gcbs []gcbRun, extPict [][2]rune, version string) {
	for _, line := range strings.Split(gcbData, "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if i := strings.Index(line, "# UCD "); i == 0 {
				version = strings.TrimSpace(strings.TrimPrefix(line, "# UCD "))
			}
			continue
		}
		f := strings.Split(line, ";")
		switch f[0] {
		case "G":
			if len(f) != 4 {
				panic("unicodegen: malformed GCB line: " + line)
			}
			class, ok := gcbNames[f[3]]
			if !ok {
				panic("unicodegen: unknown Grapheme_Cluster_Break class: " + f[3])
			}
			gcbs = append(gcbs, gcbRun{lo: rune(mustHex(f[1])), hi: rune(mustHex(f[2])), class: class})
		case "E":
			if len(f) != 3 {
				panic("unicodegen: malformed Extended_Pictographic line: " + line)
			}
			extPict = append(extPict, [2]rune{rune(mustHex(f[1])), rune(mustHex(f[2]))})
		case "M":
			if len(f) != 4 {
				panic("unicodegen: malformed emoji property line: " + line)
			}
		default:
			panic("unicodegen: unknown gcbdata record: " + line)
		}
	}
	sort.Slice(gcbs, func(i, j int) bool { return gcbs[i].lo < gcbs[j].lo })
	sort.Slice(extPict, func(i, j int) bool { return extPict[i][0] < extPict[j][0] })
	return gcbs, extPict, version
}

func encodeGCB(rs []gcbRun) string {
	var b strings.Builder
	for _, r := range rs {
		encField(&b, int(r.lo))
		encField(&b, int(r.hi))
		encField(&b, r.class)
	}
	return b.String()
}

func decodeGCB(t string, cp int) int {
	lo, hi := 0, len(t)/gcbChars-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		base := mid * gcbChars
		switch {
		case cp < decField(t, base):
			hi = mid - 1
		case cp > decField(t, base+fieldChars):
			lo = mid + 1
		default:
			return decField(t, base+2*fieldChars)
		}
	}
	return gcbOther
}

func verifyGCB(gcbTable, extT string, gcbs []gcbRun, extPict [][2]rune) {
	for i, r := range gcbs {
		if r.lo > r.hi {
			panic(fmt.Sprintf("unicodegen: GCB range U+%04X..U+%04X inverted", r.lo, r.hi))
		}
		if i > 0 && gcbs[i-1].hi >= r.lo {
			panic(fmt.Sprintf("unicodegen: GCB ranges overlap at U+%04X", r.lo))
		}
		if r.class <= gcbOther || r.class >= gcbClassCount {
			panic(fmt.Sprintf("unicodegen: GCB class %d out of range at U+%04X", r.class, r.lo))
		}
		for _, cp := range []rune{r.lo, r.hi} {
			if got := decodeGCB(gcbTable, int(cp)); got != r.class {
				panic(fmt.Sprintf("unicodegen: gcb(U+%04X) = %d, want %d", cp, got, r.class))
			}
		}
	}
	for i, r := range extPict {
		if r[0] > r[1] {
			panic(fmt.Sprintf("unicodegen: ExtPict range U+%04X..U+%04X inverted", r[0], r[1]))
		}
		if i > 0 && extPict[i-1][1] >= r[0] {
			panic(fmt.Sprintf("unicodegen: ExtPict ranges overlap at U+%04X", r[0]))
		}
		if !inRanges(extT, int(r[0])) || !inRanges(extT, int(r[1])) {
			panic(fmt.Sprintf("unicodegen: ExtPict range U+%04X..U+%04X does not decode", r[0], r[1]))
		}
	}
	for _, tc := range []struct {
		cp    rune
		class int
	}{
		{0x000D, gcbCR}, {0x000A, gcbLF}, {0x200D, gcbZWJ},
		{0x1F1E6, gcbRegionalIndicator}, {0x0300, gcbExtend},
		{0x1100, gcbL}, {0x1161, gcbV}, {0x11A8, gcbT},
		{0xAC00, gcbLV}, {0xAC01, gcbLVT}, {'a', gcbOther},
	} {
		if got := decodeGCB(gcbTable, int(tc.cp)); got != tc.class {
			panic(fmt.Sprintf("unicodegen: gcb(U+%04X) = %d, want %d", tc.cp, got, tc.class))
		}
	}
}

//go:embed wbdata.txt
var wbData string

const (
	wbOther = iota
	wbCR
	wbLF
	wbNewline
	wbExtend
	wbZWJ
	wbRegionalIndicator
	wbFormat
	wbKatakana
	wbHebrewLetter
	wbALetter
	wbSingleQuote
	wbDoubleQuote
	wbMidNumLet
	wbMidLetter
	wbMidNum
	wbNumeric
	wbExtendNumLet
	wbWSegSpace
	wbClassCount
)

var wbNames = map[string]int{
	"CR": wbCR, "LF": wbLF, "NEWLINE": wbNewline,
	"EXTEND": wbExtend, "ZWJ": wbZWJ,
	"REGIONAL_INDICATOR": wbRegionalIndicator, "FORMAT": wbFormat,
	"KATAKANA": wbKatakana, "HEBREW_LETTER": wbHebrewLetter,
	"ALETTER": wbALetter, "SINGLE_QUOTE": wbSingleQuote,
	"DOUBLE_QUOTE": wbDoubleQuote, "MIDNUMLET": wbMidNumLet,
	"MIDLETTER": wbMidLetter, "MIDNUM": wbMidNum,
	"NUMERIC": wbNumeric, "EXTENDNUMLET": wbExtendNumLet,
	"WSEGSPACE": wbWSegSpace,
}

const wbChars = 3 * fieldChars

type wbRun struct {
	lo, hi rune
	class  int
}

func parseWBData() (wbs []wbRun, version string) {
	for _, line := range strings.Split(wbData, "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if i := strings.Index(line, "# UCD "); i == 0 {
				version = strings.TrimSpace(strings.TrimPrefix(line, "# UCD "))
			}
			continue
		}
		f := strings.Split(line, ";")
		if f[0] != "W" {
			panic("unicodegen: unknown wbdata record: " + line)
		}
		if len(f) != 4 {
			panic("unicodegen: malformed WB line: " + line)
		}
		class, ok := wbNames[f[3]]
		if !ok {
			panic("unicodegen: unknown Word_Break class: " + f[3])
		}
		wbs = append(wbs, wbRun{lo: rune(mustHex(f[1])), hi: rune(mustHex(f[2])), class: class})
	}
	sort.Slice(wbs, func(i, j int) bool { return wbs[i].lo < wbs[j].lo })
	return wbs, version
}

func encodeWB(rs []wbRun) string {
	var b strings.Builder
	for _, r := range rs {
		encField(&b, int(r.lo))
		encField(&b, int(r.hi))
		encField(&b, r.class)
	}
	return b.String()
}

func decodeWB(t string, cp int) int {
	lo, hi := 0, len(t)/wbChars-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		base := mid * wbChars
		switch {
		case cp < decField(t, base):
			hi = mid - 1
		case cp > decField(t, base+fieldChars):
			lo = mid + 1
		default:
			return decField(t, base+2*fieldChars)
		}
	}
	return wbOther
}

func verifyWB(wbTable string, wbs []wbRun) {
	for i, r := range wbs {
		if r.lo > r.hi {
			panic(fmt.Sprintf("unicodegen: WB range U+%04X..U+%04X inverted", r.lo, r.hi))
		}
		if i > 0 && wbs[i-1].hi >= r.lo {
			panic(fmt.Sprintf("unicodegen: WB ranges overlap at U+%04X", r.lo))
		}
		if r.class <= wbOther || r.class >= wbClassCount {
			panic(fmt.Sprintf("unicodegen: WB class %d out of range at U+%04X", r.class, r.lo))
		}
		for _, cp := range []rune{r.lo, r.hi} {
			if got := decodeWB(wbTable, int(cp)); got != r.class {
				panic(fmt.Sprintf("unicodegen: wb(U+%04X) = %d, want %d", cp, got, r.class))
			}
		}
	}
	for _, tc := range []struct {
		cp    rune
		class int
	}{
		{0x000D, wbCR}, {0x000A, wbLF}, {0x000B, wbNewline},
		{0x0300, wbExtend}, {0x200D, wbZWJ}, {0x1F1E6, wbRegionalIndicator},
		{0x00AD, wbFormat}, {0x30A1, wbKatakana}, {0x05D0, wbHebrewLetter},
		{'a', wbALetter}, {'\'', wbSingleQuote}, {'"', wbDoubleQuote},
		{'.', wbMidNumLet}, {':', wbMidLetter}, {',', wbMidNum},
		{'0', wbNumeric}, {'_', wbExtendNumLet}, {' ', wbWSegSpace},
	} {
		if got := decodeWB(wbTable, int(tc.cp)); got != tc.class {
			panic(fmt.Sprintf("unicodegen: wb(U+%04X) = %d, want %d", tc.cp, got, tc.class))
		}
	}
}

type genStats struct{ runs, tableBytes int }

//go:embed bididata.txt
var bidiData string

// The Bidi_Class values in the order of the enum Class of std/bidi. L is 0, the
// class of each code point that bididata.txt does not name.
var bidiNames = []string{"L", "R", "AL", "EN", "ES", "ET", "AN", "CS", "NSM", "BN", "B", "S", "WS", "ON", "LRE", "LRO", "RLE", "RLO", "PDF", "LRI", "RLI", "FSI", "PDI"}

// The Joining_Type values in the order of std/unicode's joining_type. U is
// 0, the type of each code point that bididata.txt does not name.
var joiningNames = []string{"U", "C", "D", "R", "L", "T"}

// The East_Asian_Width values in the order of std/unicode's constants. N is
// 0, the width of each code point that bididata.txt does not name.
var widthNames = []string{"N", "A", "H", "W", "F", "Na"}

// The Vertical_Orientation values in the order of std/unicode's constants. R
// is 0, the value of each code point that bididata.txt does not name.
var turnNames = []string{"R", "U", "Tu", "Tr"}

type bidiRun struct {
	lo, hi rune
	class  int
}

// A paired bracket: its pair and its type, 1 for open and 2 for close.
type bidiBracket struct {
	cp, pair rune
	kind     int
}

func parseBidiData() (classes []bidiRun, brackets []bidiBracket, mirrors [][2]rune, joins, widths, turns []bidiRun, version string) {
	index := map[string]int{}
	for i, name := range bidiNames {
		index[name] = i
	}
	joinIndex := map[string]int{}
	for i, name := range joiningNames {
		joinIndex[name] = i
	}
	widthIndex := map[string]int{}
	for i, name := range widthNames {
		widthIndex[name] = i
	}
	turnIndex := map[string]int{}
	for i, name := range turnNames {
		turnIndex[name] = i
	}
	for _, line := range strings.Split(bidiData, "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if strings.HasPrefix(line, "# UCD ") {
				version = strings.TrimSpace(strings.TrimPrefix(line, "# UCD "))
			}
			continue
		}
		f := strings.Split(line, ";")
		switch {
		case f[0] == "B" && len(f) == 4:
			class, ok := index[f[3]]
			if !ok || class == 0 {
				panic("unicodegen: bad Bidi_Class: " + line)
			}
			classes = append(classes, bidiRun{lo: rune(mustHex(f[1])), hi: rune(mustHex(f[2])), class: class})
		case f[0] == "P" && len(f) == 4 && (f[3] == "o" || f[3] == "c"):
			kind := 1
			if f[3] == "c" {
				kind = 2
			}
			brackets = append(brackets, bidiBracket{cp: rune(mustHex(f[1])), pair: rune(mustHex(f[2])), kind: kind})
		case f[0] == "M" && len(f) == 3:
			mirrors = append(mirrors, [2]rune{rune(mustHex(f[1])), rune(mustHex(f[2]))})
		case f[0] == "J" && len(f) == 4:
			kind, ok := joinIndex[f[3]]
			if !ok || kind == 0 {
				panic("unicodegen: bad Joining_Type: " + line)
			}
			joins = append(joins, bidiRun{lo: rune(mustHex(f[1])), hi: rune(mustHex(f[2])), class: kind})
		case f[0] == "W" && len(f) == 4:
			kind, ok := widthIndex[f[3]]
			if !ok || kind == 0 {
				panic("unicodegen: bad East_Asian_Width: " + line)
			}
			widths = append(widths, bidiRun{lo: rune(mustHex(f[1])), hi: rune(mustHex(f[2])), class: kind})
		case f[0] == "V" && len(f) == 4:
			kind, ok := turnIndex[f[3]]
			if !ok || kind == 0 {
				panic("unicodegen: bad Vertical_Orientation: " + line)
			}
			turns = append(turns, bidiRun{lo: rune(mustHex(f[1])), hi: rune(mustHex(f[2])), class: kind})
		default:
			panic("unicodegen: unknown bididata record: " + line)
		}
	}
	sort.Slice(classes, func(i, j int) bool { return classes[i].lo < classes[j].lo })
	sort.Slice(brackets, func(i, j int) bool { return brackets[i].cp < brackets[j].cp })
	sort.Slice(mirrors, func(i, j int) bool { return mirrors[i][0] < mirrors[j][0] })
	sort.Slice(joins, func(i, j int) bool { return joins[i].lo < joins[j].lo })
	sort.Slice(widths, func(i, j int) bool { return widths[i].lo < widths[j].lo })
	sort.Slice(turns, func(i, j int) bool { return turns[i].lo < turns[j].lo })
	return classes, brackets, mirrors, joins, widths, turns, version
}

// encodeRuns gives the table of ranges `runs`: the first and the last code
// point and the value of each.
func encodeRuns(runs []bidiRun) string {
	var b strings.Builder
	for _, r := range runs {
		encField(&b, int(r.lo))
		encField(&b, int(r.hi))
		encField(&b, r.class)
	}
	return b.String()
}

// verifyRuns checks that each end of each range of `runs` decodes from the
// table `t` to its value.
func verifyRuns(t string, runs []bidiRun, names []string, what string) {
	for i, r := range runs {
		if r.lo > r.hi || i > 0 && runs[i-1].hi >= r.lo {
			panic(fmt.Sprintf("unicodegen: %s range U+%04X..U+%04X overlaps or is inverted", what, r.lo, r.hi))
		}
		for _, cp := range []rune{r.lo, r.hi} {
			if at := decodeRecord(t, 3, int(cp), true); at < 0 || decField(t, at+2*fieldChars) != r.class {
				panic(fmt.Sprintf("unicodegen: %s of U+%04X does not decode to %s", what, cp, names[r.class]))
			}
		}
	}
}

// The numbers of the scripts that each text can hold: a code point that no
// script of Go's unicode package holds, Common and Inherited.
const (
	scriptUnknown = iota
	scriptCommon
	scriptInherited
)

// scriptCodes gives the ISO 15924 code of each script in lower case. The
// first three are in the order of the constants, and the others are in the
// order of their names. A script with no alias has its code as its name.
func scriptCodes() (codes []string, index map[string]int) {
	var names []string
	for name := range unicode.Scripts {
		if name != "Common" && name != "Inherited" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	names = append([]string{"Unknown", "Common", "Inherited"}, names...)
	index = map[string]int{}
	for i, name := range names {
		code := propKey(name)
		if aliases := scriptAliases[name]; len(aliases) > 0 {
			code = aliases[0]
		}
		if name == "Inherited" {
			code = "zinh"
		}
		if len(code) != 4 {
			panic("unicodegen: the script " + name + " has no code of four letters")
		}
		codes = append(codes, code)
		index[name] = i
	}
	return codes, index
}

// scriptRuns gives the ranges of code points with one script each, and the
// number of that script in the codes. No range holds a code point with no
// script.
func scriptRuns() []bidiRun {
	_, index := scriptCodes()
	of := make([]uint8, unicode.MaxRune+1)
	for name, t := range unicode.Scripts {
		k := index[name]
		for _, r := range t.R16 {
			for cp := rune(r.Lo); cp <= rune(r.Hi); cp += rune(r.Stride) {
				of[cp] = uint8(k)
			}
		}
		for _, r := range t.R32 {
			for cp := rune(r.Lo); cp <= rune(r.Hi); cp += rune(r.Stride) {
				of[cp] = uint8(k)
			}
		}
	}
	var runs []bidiRun
	for cp := rune(0); cp <= unicode.MaxRune; cp++ {
		k := int(of[cp])
		if k == scriptUnknown {
			continue
		}
		if n := len(runs); n > 0 && runs[n-1].hi == cp-1 && runs[n-1].class == k {
			runs[n-1].hi = cp
			continue
		}
		runs = append(runs, bidiRun{lo: cp, hi: cp, class: k})
	}
	return runs
}

func encodeBidi(classes []bidiRun, brackets []bidiBracket, mirrors [][2]rune) (classT, bracketT, mirrorT string) {
	var p, m strings.Builder
	for _, r := range brackets {
		encField(&p, int(r.cp))
		encField(&p, int(r.pair))
		encField(&p, r.kind)
	}
	for _, r := range mirrors {
		encField(&m, int(r[0]))
		encField(&m, int(r[1]))
	}
	return encodeRuns(classes), p.String(), m.String()
}

// decodeRecord gives the record of `width` fields whose first field is
// `cp`, or whose first two fields hold it when `ranged` is set, or -1.
func decodeRecord(t string, width int, cp int, ranged bool) int {
	size := width * fieldChars
	lo, hi := 0, len(t)/size-1
	for lo <= hi {
		mid := lo + (hi-lo)/2
		base := mid * size
		top := decField(t, base)
		if ranged {
			top = decField(t, base+fieldChars)
		}
		switch {
		case cp < decField(t, base):
			hi = mid - 1
		case cp > top:
			lo = mid + 1
		default:
			return base
		}
	}
	return -1
}

func verifyBidi(classT, bracketT, mirrorT string, classes []bidiRun, brackets []bidiBracket, mirrors [][2]rune) {
	verifyRuns(classT, classes, bidiNames, "Bidi_Class")
	for _, r := range brackets {
		at := decodeRecord(bracketT, 3, int(r.cp), false)
		if at < 0 || decField(bracketT, at+fieldChars) != int(r.pair) || decField(bracketT, at+2*fieldChars) != r.kind {
			panic(fmt.Sprintf("unicodegen: the bracket U+%04X does not decode", r.cp))
		}
	}
	for _, r := range mirrors {
		if at := decodeRecord(mirrorT, 2, int(r[0]), false); at < 0 || decField(mirrorT, at+fieldChars) != int(r[1]) {
			panic(fmt.Sprintf("unicodegen: the mirror of U+%04X does not decode", r[0]))
		}
	}
	if at := decodeRecord(classT, 3, 'A', true); at >= 0 {
		panic("unicodegen: U+0041 is L and must have no Bidi_Class record")
	}
}

func graphemeScanner(signature, setup, empty, boundary, finish string) string {
	return fmt.Sprintf(`%s {
    %s
    let n = s.len();
    if n == 0 { return %s; }
    let i = 0;
    let prev = -1;
    let ri = 0;
    let pict = 0;
    while i < n {
        let cp = 0 as char;
        let w = 1;
        match utf8.decode_at(s, i) {
            Some(pair) => { cp = (pair.0) as char; w = pair.1; },
            None => { cp = (s[i]) as char; w = 1; }
        }
        let cls = _gcb_of(cp);
        let cur_pict = _is_extpict(cp);
        if prev >= 0 {
            if _gcb_break(prev, cls, ri, pict, cur_pict) {
                %s
            }
        }
        if cls == $RI { ri += 1; } else { ri = 0; }
        pict = _pict_next(pict, cls, cur_pict);
        prev = cls;
        i += w;
    }
    return %s;
}

`, signature, setup, empty, boundary, finish)
}

func generate() (string, genStats) {
	caseT, runs, classes := tables()
	stats := genStats{runs: len(runs), tableBytes: len(caseT)}
	for name, c := range classes {
		if name != "mark" {
			stats.tableBytes += len(c.table)
		}
	}

	cccs, decomps, prims := parseNormData()
	cccT, decompT, composeT := encodeCCC(cccs), encodeDecomp(decomps), encodeCompose(prims)
	verifyNorm(cccT, decompT, composeT, cccs, decomps, prims)
	steps := parseNormSteps()
	stepT := encodeSteps(steps)
	verifySteps(stepT, steps, decomps)

	decomposes := make(map[rune]bool, len(decomps))
	for _, d := range decomps {
		decomposes[d.cp] = true
	}
	recomposes := make(map[rune]bool, len(prims))
	for _, p := range prims {
		recomposes[p.cp] = true
	}
	isHangul := func(r rune) bool { return r >= hangulSBase && r < hangulSBase+hangulSCount }
	nfdNo := stageBits("nfd_no", func(r rune) bool { return decomposes[r] || isHangul(r) })
	nfcNo := stageBits("nfc_no", func(r rune) bool { return decomposes[r] && !recomposes[r] })

	combinesLeft := make(map[rune]bool, len(prims))
	for _, p := range prims {
		combinesLeft[p.b] = true
	}
	nfcMaybe := stageBits("nfc_maybe", func(r rune) bool { return combinesLeft[r] })

	stats.tableBytes += len(cccT.values) + len(decompT) + len(stepT) + len(composeT)

	gcbs, extPict, gcbVersion := parseGCBData()
	gcbTable, extT := encodeGCB(gcbs), encodeRanges(extPict)
	verifyGCB(gcbTable, extT, gcbs, extPict)
	stats.tableBytes += len(gcbTable) + len(extT)

	wbs, wbVersion := parseWBData()
	wbTable := encodeWB(wbs)
	verifyWB(wbTable, wbs)
	stats.tableBytes += len(wbTable)

	bidiClasses, bidiBrackets, bidiMirrors, joins, widths, turns, bidiVersion := parseBidiData()
	bidiClassT, bidiBracketT, bidiMirrorT := encodeBidi(bidiClasses, bidiBrackets, bidiMirrors)
	verifyBidi(bidiClassT, bidiBracketT, bidiMirrorT, bidiClasses, bidiBrackets, bidiMirrors)
	joinClass := map[rune]int{}
	for _, r := range joins {
		for cp := r.lo; cp <= r.hi; cp++ {
			joinClass[cp] = r.class
		}
	}
	widthT := encodeRuns(widths)
	verifyRuns(widthT, widths, widthNames, "East_Asian_Width")
	turnT := encodeRuns(turns)
	verifyRuns(turnT, turns, turnNames, "Vertical_Orientation")
	scripts := scriptRuns()
	scriptNames, scriptIndex := scriptCodes()
	scriptT := encodeRuns(scripts)
	verifyRuns(scriptT, scripts, scriptNames, "Script")
	stats.tableBytes += len(bidiClassT) + len(bidiBracketT) + len(bidiMirrorT) + len(widthT) + len(turnT) + len(scriptT)

	var b strings.Builder
	fmt.Fprintf(&b, `// This module converts Unicode case and classifies characters.
//
// Generator: cmd/unicodegen.
// Import this module for Unicode methods on strings and char values.
// std/string owns explicit ASCII transforms.
// Unicode versions: Go %s, normalization %s, grapheme boundaries %s, word boundaries %s, bidi %s.
// Use `+"`go run ./cmd/unicodegen internal/stdlib/std/unicode.fern`"+` to regenerate this file.

import "core/cmp";
import "std/utf8" as utf8;

`, unicode.Version, normDataVersion(), strings.Fields(gcbVersion)[0], strings.Fields(wbVersion)[0], strings.Fields(bidiVersion)[0])

	emitTable(&b, "_case_table", caseT)
	for _, name := range []string{"letter", "digit", "space", "upper", "lower", "cased", "caseignorable"} {
		c := classes[name]
		emitTable(&b, "_"+name+"_ranges", c.table)
	}
	stats.tableBytes += emitStaged(&b, "_mark", stageBits("mark", unicode.IsMark))
	emitTable(&b, "_full_upper_table", encodeFull(fullUpper))
	emitTable(&b, "_full_lower_table", encodeFull(fullLower))
	emitTable(&b, "_fold_table", encodeFull(foldExceptions))

	stats.tableBytes += emitStaged(&b, "_ccc", cccT.staged)
	emitTable(&b, "_ccc_value_table", cccT.values)
	stats.tableBytes += emitIndexed(&b, "_decomp_table", "_decomp_index", decompT, 5*fieldChars, 0)
	stats.tableBytes += emitIndexed(&b, "_decomp_step_table", "_decomp_step_index", stepT, 3*fieldChars, 0)
	stats.tableBytes += emitIndexed(&b, "_compose_table", "_compose_index", composeT, 3*fieldChars, 0)
	stats.tableBytes += emitStaged(&b, "_nfc_no", nfcNo)
	stats.tableBytes += emitStaged(&b, "_nfc_maybe", nfcMaybe)
	stats.tableBytes += emitStaged(&b, "_nfd_no", nfdNo)

	emitTable(&b, "_gcb_ranges", gcbTable)
	emitTable(&b, "_extpict_ranges", extT)

	emitTable(&b, "_wb_ranges", wbTable)

	stats.tableBytes += emitIndexed(&b, "_bidi_ranges", "_bidi_index", bidiClassT, 3*fieldChars, 1)
	emitTable(&b, "_bidi_bracket_table", bidiBracketT)
	stats.tableBytes += emitIndexed(&b, "_bidi_mirror_table", "_bidi_mirror_index", bidiMirrorT, 2*fieldChars, 0)
	stats.tableBytes += emitStaged(&b, "_joining", stageTable("joining", false, func(r rune) int { return joinClass[r] }))
	stats.tableBytes += emitIndexed(&b, "_width_ranges", "_width_index", widthT, 3*fieldChars, 1)
	stats.tableBytes += emitIndexed(&b, "_turn_ranges", "_turn_index", turnT, 3*fieldChars, 1)
	stats.tableBytes += emitIndexed(&b, "_script_ranges", "_script_index", scriptT, 3*fieldChars, 1)
	emitTable(&b, "_script_code_table", strings.Join(scriptNames, ""))
	fmt.Fprintf(&b, "// The number of Latin in _script_code_table.\nconst _SCRIPT_LATIN: i32 = %d;\n\n", scriptIndex["Latin"])

	stats.tableBytes += regexData(&b)

	b.WriteString(`// The four digits at i as one number. The digits load as one word, and each
// byte then loses 48, and 1 more when it is above the backslash.
function _fld(t: string, i: i32): i32 {
    let v = (t[i] as i32 << 24) | (t[i + 1] as i32 << 16) | (t[i + 2] as i32 << 8) | t[i + 3] as i32;
    let w = v - 0x30303030 - (((v + 0x23232323) >> 7) & 0x01010101);
    return (w & 63) | ((w >> 2) & 0xfc0) | ((w >> 4) & 0x3f000) | ((w >> 6) & 0xfc0000);
}

// The two digits at i as one number.
function _fld2(t: string, i: i32): i32 {
    let v = (t[i] as i32 << 8) | t[i + 1] as i32;
    let w = v - 0x3030 - (((v + 0x2323) >> 7) & 0x0101);
    return (w & 63) | ((w >> 2) & 0xfc0);
}

// The block of cp in the staged table of the index x and the chunks y. Entry
// s of x is the chunk of the superpage s of 4096 code points, and entry p of
// a chunk is the block of its page p of 128 code points.
function _staged_block(x: string, y: string, cp: i32): i32 {
    return _fld2(y, _fld2(x, 2 * (cp >> 12)) * 64 + ((cp >> 6) & 62));
}

// The value of cp in the staged table of x, y and the blocks t, where a
// block has one digit for each code point. Each code point above the
// superpages of x has the value 0.
function _staged(x: string, y: string, t: string, cp: i32): i32 {
    if cp >> 12 >= x.len() / 2 { return 0; }
    let c = t[_staged_block(x, y, cp) * 128 + (cp & 127)] as i32;
    return c - 48 - ((c + 35) >> 7);
}

// The bit of cp in the staged table of x, y and the blocks t, where a block
// has one digit for each four code points.
function _staged_bit(x: string, y: string, t: string, cp: i32): bool {
    if cp >> 12 >= x.len() / 2 { return false; }
    let c = t[_staged_block(x, y, cp) * 32 + ((cp >> 2) & 31)] as i32;
    return (((c - 48) >> (cp & 3)) & 1) != 0;
}

// The first and the last row that can hold cp in a table of n rows with the
// page index x. Entry p of x is the first row whose last code point is not
// below page p, and a page is 128 code points. The rows from the last entry
// hold each code point above the pages of x.
function _rows(x: string, n: i32, cp: i32): (i32, i32) {
    let last = x.len() / 2 - 1;
    let p = (cp >> 7).min(last);
    let lo = _fld2(x, 2 * p);
    if p == last { return (lo, n - 1); }
    return (lo, _fld2(x, 2 * p + 2).min(n - 1));
}

function _case_apply(cp: i32, want_upper: bool): i32 {
    let t = _case_table();
    let lo = 0;
    let hi = t.len() / 20 - 1;
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 20;
        let rlo = _fld(t, base);
        if cp < rlo {
            hi = mid - 1;
        } else if cp > _fld(t, base + 4) {
            lo = mid + 1;
        } else {
            if _fld(t, base + 8) == 0 {
                if want_upper { return cp + _fld(t, base + 12) - 8388608; }
                return cp + _fld(t, base + 16) - 8388608;
            }
            let odd = (cp - rlo) & 1;
            if want_upper { return cp - odd; }
            return cp + 1 - odd;
        }
    }
    return cp;
}

function _upper_cp(cp: i32): i32 {
    if cp < 128 {
        if cp >= 97 && cp <= 122 { return cp - 32; }
        return cp;
    }
    return _case_apply(cp, true);
}

function _lower_cp(cp: i32): i32 {
    if cp < 128 {
        if cp >= 65 && cp <= 90 { return cp + 32; }
        return cp;
    }
    return _case_apply(cp, false);
}

function _is_ascii(s: string): bool {
    let n = s.len();
    let i = 0;
    while i < n {
        if s[i] >= 128 { return false; }
        i += 1;
    }
    return true;
}

function _ascii_fold(s: string, from: i32, to: i32): string {
    let n = s.len();
    let first = 0;
    while first < n && (s[first] as i32 < from || s[first] as i32 >= from + 26) {
        first += 1;
    }
    if first == n {
        return s;
    }
    let buf = __alloc_u8(n);
    let i = 0;
    while i < n {
        let b = s[i] as i32;
        if b >= from && b < from + 26 { b += to - from; }
        buf = buf.with(i, b as u8);
        i += 1;
    }
    unsafe {
        return string_from_bytes_unchecked(buf);
    }
}

// _full_case_append appends the full case mapping of ` + "`cp`" + ` to the scalar buffer.
// The simple table applies when ` + "`cp`" + ` has no expansion.
// Binary search over 16-character records; a trailing 0 field means the
// expansion is shorter than 3 code points.
function _full_case_append(out: char[], cp: i32, want_upper: bool): char[] {
    let t = _full_lower_table();
    if want_upper { t = _full_upper_table(); }
    let lo = 0;
    let hi = t.len() / 16 - 1;
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 16;
        let from = _fld(t, base);
        if cp < from { hi = mid - 1; }
        else if cp > from { lo = mid + 1; }
        else {
            out = out.append(_fld(t, base + 4) as char);
            let c2 = _fld(t, base + 8);
            if c2 != 0 { out = out.append(c2 as char); }
            let c3 = _fld(t, base + 12);
            if c3 != 0 { out = out.append(c3 as char); }
            return out;
        }
    }
    return out.append(_case_apply(cp, want_upper) as char);
}

function _final_sigma(s: string, at: i32, sigma_len: i32): bool {
    let before = false;
    let k = at;
    while k > 0 {
        let st = utf8.floor_char_boundary(s, k - 1);
        let cp = 65533;
        match utf8.decode_at(s, st) {
            Some(pr) => { cp = pr.0; },
            None => { }
        }
        if _in_ranges(_caseignorable_ranges(), cp) { k = st; }
        else {
            before = _in_ranges(_cased_ranges(), cp);
            k = 0;
        }
    }
    if !before { return false; }
    let n = s.len();
    let i = at + sigma_len;
    while i < n {
        let cp2 = 65533;
        let w = 1;
        match utf8.decode_at(s, i) {
            Some(pr2) => { cp2 = pr2.0; w = pr2.1; },
            None => { }
        }
        if _in_ranges(_caseignorable_ranges(), cp2) { i += w; }
        else { return !_in_ranges(_cased_ranges(), cp2); }
    }
    return true;
}

// _map_upper and _map_lower decode ` + "`s`" + `, map every code point, and
// re-encode. Malformed bytes each become U+FFFD, with one U+FFFD per invalid byte.
//
// FULL mapping: a code point with a 1->N expansion (` + "`ß`" + ` -> ` + "`SS`" + `, the
// ligatures, the Greek iota-subscript forms) contributes several code
// points, so the result can be longer than the input in BOTH bytes and
// code points. Everything else takes the simple 1:1 table.
//
// These are deliberately TWO functions rather than one taking a direction
// flag. Only the lowercase path needs Final_Sigma, and Final_Sigma reaches
// the Cased and Case_Ignorable range tables — about 8.9 KB. With a shared
// body, per-function DCE cannot tell that an uppercase-only program never
// reaches them, so every such program paid for tables it could not use.
// Do not merge these back together.
function _map_upper(s: string): string {
    let out: char[] = [];
    let n = s.len();
    let i = 0;
    while i < n {
        match utf8.decode_at(s, i) {
            Some(pair) => {
                out = _full_case_append(out, pair.0, true);
                i += pair.1;
            },
            None => { out = out.append(65533 as char); i += 1; }
        }
    }
    return utf8.encode_all(out);
}

function _map_lower(s: string): string {
    let out: char[] = [];
    let n = s.len();
    let i = 0;
    while i < n {
        match utf8.decode_at(s, i) {
            Some(pair) => {
                if pair.0 == 931 && _final_sigma(s, i, pair.1) {
                    out = out.append(962 as char);
                } else {
                    out = _full_case_append(out, pair.0, false);
                }
                i += pair.1;
            },
            None => { out = out.append(65533 as char); i += 1; }
        }
    }
    return utf8.encode_all(out);
}

// ` + "`s.to_upper()`" + ` — ` + "`s`" + ` uppercased with FULL Unicode mapping, so
// a code point may expand to several (` + "`ß`" + ` -> ` + "`SS`" + `). Pure-ASCII input takes
// a byte fold and never touches a table.
pub function (s: string) to_upper(): string {
    if _is_ascii(s) { return _ascii_fold(s, 97, 65); }
    return _map_upper(s);
}

// ` + "`s.to_lower()`" + ` — ` + "`s`" + ` lowercased with FULL Unicode mapping.
// Greek Final_Sigma IS applied: a word-final ` + "`Σ`" + ` becomes ` + "`ς`" + `, a
// medial one ` + "`σ`" + `.
pub function (s: string) to_lower(): string {
    if _is_ascii(s) { return _ascii_fold(s, 65, 97); }
    return _map_lower(s);
}

// _fold_append appends the case-folded form of one code point.
// Case folding differs from lowercase conversion: ` + "`ß`" + `
// folds to ` + "`ss`" + ` and ` + "`ſ`" + ` folds to ` + "`s`" + `, neither of which the char ` + "`to_lower`" + `
// does. Only the differing code points are tabulated; the rest fall
// through to the simple lowercase mapping.
function _fold_append(out: char[], cp: i32): char[] {
    let t = _fold_table();
    let lo = 0;
    let hi = t.len() / 16 - 1;
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 16;
        let from = _fld(t, base);
        if cp < from { hi = mid - 1; }
        else if cp > from { lo = mid + 1; }
        else {
            out = out.append(_fld(t, base + 4) as char);
            let c2 = _fld(t, base + 8);
            if c2 != 0 { out = out.append(c2 as char); }
            let c3 = _fld(t, base + 12);
            if c3 != 0 { out = out.append(c3 as char); }
            return out;
        }
    }
    return out.append(_lower_cp(cp) as char);
}

// ` + "`s.case_fold()`" + ` — ` + "`s`" + ` mapped to a form suitable for caseless comparison.
// NOT the same as lowercasing: folding ` + "`ß`" + ` gives ` + "`ss`" + `, so folding two
// strings and comparing catches equivalences ` + "`to_lower`" + ` misses. The
// result is for COMPARISON only — it is not meant to be displayed.
pub function (s: string) case_fold(): string {
    if _is_ascii(s) { return _ascii_fold(s, 65, 97); }
    let out: char[] = [];
    let n = s.len();
    let i = 0;
    while i < n {
        match utf8.decode_at(s, i) {
            Some(pair) => {
                out = _fold_append(out, pair.0);
                i += pair.1;
            },
            None => { out = out.append(65533 as char); i += 1; }
        }
    }
    return utf8.encode_all(out);
}

// ` + "`a.eq_ignore_case(b)`" + ` — caseless equality under full case FOLDING, so
// ` + "`ß`" + ` and ` + "`ss`" + ` compare equal and ` + "`ſ`" + ` matches ` + "`s`" + `. Pure-ASCII
// operands stream byte-wise and allocate nothing; anything else folds
// both sides, because a fold can change length and so the two cannot be
// walked in lockstep.
pub function (a: string) eq_ignore_case(b: string): bool {
    if _is_ascii(a) && _is_ascii(b) {
        let na = a.len();
        if na != b.len() { return false; }
        let k = 0;
        while k < na {
            let ca = a[k] as i32;
            let cb = b[k] as i32;
            if ca >= 65 && ca <= 90 { ca += 32; }
            if cb >= 65 && cb <= 90 { cb += 32; }
            if ca != cb { return false; }
            k += 1;
        }
        return true;
    }
    return a.case_fold() == b.case_fold();
}

function _swap_case_cp(cp: i32): i32 {
    if _is_upper_cp(cp) { return _lower_cp(cp); }
    if _is_lower_cp(cp) { return _upper_cp(cp); }
    return cp;
}

// ` + "`s.swap_case()`" + ` — every uppercase code point becomes lowercase and vice
// versa. Its own inverse on any string whose code points round-trip
// under simple mapping.
pub function (s: string) swap_case(): string {
    if _is_ascii(s) {
        let n = s.len();
        let buf = __alloc_u8(n);
        let k = 0;
        while k < n {
            let b = s[k] as i32;
            if b >= 65 && b <= 90 { b += 32; }
            else if b >= 97 && b <= 122 { b -= 32; }
            buf = buf.with(k, b as u8);
            k += 1;
        }
        unsafe {
            return string_from_bytes_unchecked(buf);
        }
    }
    let out: char[] = [];
    let len = s.len();
    let i = 0;
    while i < len {
        match utf8.decode_at(s, i) {
            Some(pair) => {
                out = out.append(_swap_case_cp(pair.0) as char);
                i += pair.1;
            },
            None => { out = out.append(65533 as char); i += 1; }
        }
    }
    return utf8.encode_all(out);
}

// ` + "`s.capitalize()`" + ` — uppercase the FIRST code point, leave the rest
// exactly as they are. Not Python's str.capitalize, which also
// lowercases the tail; preserving the tail is the less lossy default.
pub function (s: string) capitalize(): string {
    let n = s.len();
    if n == 0 { return ""; }
    match utf8.decode_at(s, 0) {
        Some(pair) => {
            let up = _upper_cp(pair.0);
            if up == pair.0 { return s; }
            return utf8.encode((up) as char) + slice_unchecked(s, pair.1, n);
        },
        None => { return s; }
    }
}

// ` + "`s.title_case()`" + ` — uppercase the first code point of every
// whitespace-separated word, leaving the rest of each word alone (so
// "FOX" stays "FOX"). Word breaks are any Unicode whitespace, not just
// U+0020 — the ASCII ` + "`to_ascii_title_case`" + ` breaks on the space byte
// only, so a tab-separated string titles differently between the two.
// This is a word-BREAK notion, not UAX #29 segmentation (#5633).
pub function (s: string) title_case(): string {
    let out: char[] = [];
    let n = s.len();
    let i = 0;
    let at_start = true;
    while i < n {
        match utf8.decode_at(s, i) {
            Some(pair) => {
                let cp = pair.0;
                let mapped = cp;
                if at_start { mapped = _upper_cp(cp); }
                out = out.append(mapped as char);
                at_start = _is_whitespace_cp(cp);
                i += pair.1;
            },
            None => {
                out = out.append(65533 as char);
                at_start = false;
                i += 1;
            }
        }
    }
    return utf8.encode_all(out);
}

function _in_ranges(t: string, cp: i32): bool {
    return _in_rows(t, 0, t.len() / 8 - 1, cp);
}

// Whether a range of the rows from first to last of t holds cp.
function _in_rows(t: string, first: i32, last: i32, cp: i32): bool {
    let lo = first;
    let hi = last;
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 8;
        if cp < _fld(t, base) { hi = mid - 1; }
        else if cp > _fld(t, base + 4) { lo = mid + 1; }
        else { return true; }
    }
    return false;
}

function _is_letter_cp(cp: i32): bool {
    if cp < 128 { return (cp >= 65 && cp <= 90) || (cp >= 97 && cp <= 122); }
    return _in_ranges(_letter_ranges(), cp);
}

function _is_digit_cp(cp: i32): bool {
    if cp < 128 { return cp >= 48 && cp <= 57; }
    return _in_ranges(_digit_ranges(), cp);
}

function _is_alnum_cp(cp: i32): bool {
    return _is_letter_cp(cp) || _is_digit_cp(cp);
}

function _is_whitespace_cp(cp: i32): bool {
    if cp < 128 { return cp == 32 || (cp >= 9 && cp <= 13); }
    return _in_ranges(_space_ranges(), cp);
}

function _is_upper_cp(cp: i32): bool {
    if cp < 128 { return cp >= 65 && cp <= 90; }
    return _in_ranges(_upper_ranges(), cp);
}

function _is_lower_cp(cp: i32): bool {
    if cp < 128 { return cp >= 97 && cp <= 122; }
    return _in_ranges(_lower_ranges(), cp);
}



pub function (c: char) to_upper(): char {
    return _upper_cp(c as i32) as char;
}

pub function (c: char) to_lower(): char {
    return _lower_cp(c as i32) as char;
}

pub function (c: char) is_letter(): bool {
    return _is_letter_cp(c as i32);
}

pub function (c: char) is_digit(): bool {
    return _is_digit_cp(c as i32);
}

// ` + "`c.is_alphanumeric()`" + ` — a letter or a decimal digit.
pub function (c: char) is_alphanumeric(): bool {
    return _is_alnum_cp(c as i32);
}

pub function (c: char) is_whitespace(): bool {
    return _is_whitespace_cp(c as i32);
}

pub function (c: char) is_upper(): bool {
    return _is_upper_cp(c as i32);
}

pub function (c: char) is_lower(): bool {
    return _is_lower_cp(c as i32);
}

// A mark: of the general category Mn, Mc or Me.
pub function (c: char) is_mark(): bool {
    // U+0300 is the first mark.
    return c as i32 >= 0x300 && _staged_bit(_mark_index(), _mark_pages(), _mark_table(), c as i32);
}

function _all_cp(s: string, kind: i32): bool {
    let n = s.len();
    if n == 0 { return false; }
    let i = 0;
    while i < n {
        let cp = 65533;
        let w = 1;
        match utf8.decode_at(s, i) {
            Some(pr) => { cp = pr.0; w = pr.1; },
            None => { }
        }
        if kind == 0 { if !_is_letter_cp(cp) { return false; } }
        else if kind == 1 { if !_is_alnum_cp(cp) { return false; } }
        else { if !_is_digit_cp(cp) { return false; } }
        i += w;
    }
    return true;
}

// ` + "`is_letters(s)`" + ` — every code point is a Unicode letter, so ` + "`élan`" + ` and
// ` + "`Ελλάδα`" + ` qualify where the byte-wise ASCII check rejects them.
pub function (s: string) is_letters(): bool {
    return _all_cp(s, 0);
}

// ` + "`is_alphanumeric(s)`" + ` — every code point is a letter or a decimal digit.
pub function (s: string) is_alphanumeric(): bool {
    return _all_cp(s, 1);
}

// ` + "`is_digits(s)`" + ` — every code point is a Unicode decimal digit (category
// Nd), which includes the Arabic-Indic and fullwidth digits, not just
// ASCII 0-9. Note this is a DIGIT test, not a number-parse test: it says
// nothing about signs, separators or overflow.
pub function (s: string) is_digits(): bool {
    return _all_cp(s, 2);
}

function _ccc_of(cp: char): i32 {
    return _fld2(_ccc_value_table(), 2 * _staged(_ccc_index(), _ccc_pages(), _ccc_table(), cp as i32));
}

// A character that has a canonical decomposition, Hangul syllables included.
function _decomposes(n: i32): bool {
    return _staged_bit(_nfd_no_index(), _nfd_no_pages(), _nfd_no_table(), n);
}

// A character that is the second of the pair of a primary composite.
function _combines_left(n: i32): bool {
    return _staged_bit(_nfc_maybe_index(), _nfc_maybe_pages(), _nfc_maybe_table(), n);
}

function _decomp_append(out: char[], cp: char): char[] {
    let n = cp as i32;
    if !_decomposes(n) { return out.append(cp); }
    if n >= 44032 && n < 55204 {
        let si = n - 44032;
        out = out.append((4352 + si / 588) as char);
        out = out.append((4449 + (si % 588) / 28) as char);
        let tj = si % 28;
        if tj != 0 { out = out.append((4519 + tj) as char); }
        return out;
    }
    let t = _decomp_table();
    let (lo, hi) = _rows(_decomp_index(), t.len() / 20, n);
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 20;
        let from = _fld(t, base);
        if n < from {
            hi = mid - 1;
        } else if n > from {
            lo = mid + 1;
        } else {
            let k = 1;
            while k <= 4 {
                let c = _fld(t, base + k * 4);
                if c == 0 { return out; }
                out = out.append((c) as char);
                k += 1;
            }
            return out;
        }
    }
    return out.append(cp);
}

function _canon_order(cps: char[]): char[] {
    let n = cps.len();
    let i = 1;
    while i < n {
        let c = _ccc_of(cps[i]);
        if c != 0 {
            let j = i;
            while j > 0 {
                if _ccc_of(cps[j - 1]) <= c { break; }
                let tmp = cps[j - 1];
                cps = cps.with(j - 1, cps[j]);
                cps = cps.with(j, tmp);
                j -= 1;
            }
        }
        i += 1;
    }
    return cps;
}

function _compose_pair(a: char, b: char): i32 {
    let x = a as i32;
    let y = b as i32;
    if x >= 4352 && x < 4371 && y >= 4449 && y < 4470 {
        return 44032 + ((x - 4352) * 21 + (y - 4449)) * 28;
    }
    if x >= 44032 && x < 55204 && y > 4519 && y < 4547 {
        if (x - 44032) % 28 == 0 { return x + (y - 4519); }
        return 0;
    }
    if !_combines_left(y) { return 0; }
    let t = _compose_table();
    let (lo, hi) = _rows(_compose_index(), t.len() / 12, x);
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 12;
        let ka = _fld(t, base);
        let kb = _fld(t, base + 4);
        if x < ka || (x == ka && y < kb) { hi = mid - 1; }
        else if x > ka || (x == ka && y > kb) { lo = mid + 1; }
        else { return _fld(t, base + 8); }
    }
    return 0;
}

function _nfd_cps(s: string): char[] {
    let cps = (s).chars();
    let out: char[] = [];
    let i = 0;
    while i < cps.len() {
        out = _decomp_append(out, cps[i]);
        i += 1;
    }
    return _canon_order(out);
}

function _compose(cps: char[]): char[] {
    let n = cps.len();
    if n == 0 { return cps; }
    let out: char[] = [];
    out = out.append(cps[0]);
    let starter = -1;
    if _ccc_of(cps[0]) == 0 { starter = 0; }
    let prev_cc = -1;
    let i = 1;
    while i < n {
        let cp = cps[i];
        let cc = _ccc_of(cp);
        let joined = false;
        if starter >= 0 && (prev_cc == -1 || prev_cc < cc) {
            let comp = _compose_pair(out[starter], cp);
            if comp != 0 {
                out = out.with(starter, (comp) as char);
                joined = true;
            }
        }
        if !joined {
            if cc == 0 {
                starter = out.len();
                prev_cc = -1;
            } else {
                prev_cc = cc;
            }
            out = out.append(cp);
        }
        i += 1;
    }
    return out;
}

pub function nfd(s: string): string {
    if _is_ascii(s) { return s; }
    return utf8.encode_all(_nfd_cps(s));
}

pub function nfc(s: string): string {
    if _is_ascii(s) { return s; }
    return utf8.encode_all(_compose(_nfd_cps(s)));
}

pub function is_nfd(s: string): bool {
    if _is_ascii(s) { return true; }
    let cps = (s).chars();
    let prev_cc = 0;
    let i = 0;
    while i < cps.len() {
        let cp = cps[i];
        if _decomposes(cp as i32) { return false; }
        let cc = _ccc_of(cp);
        if cc != 0 && prev_cc > cc { return false; }
        prev_cc = cc;
        i += 1;
    }
    return true;
}

pub function is_nfc(s: string): bool {
    if _is_ascii(s) { return true; }
    let cps = (s).chars();
    let prev_cc = 0;
    let i = 0;
    while i < cps.len() {
        let cp = cps[i];
        let n = cp as i32;
        let cc = _ccc_of(cp);
        if cc != 0 && prev_cc > cc { return false; }
        if _staged_bit(_nfc_no_index(), _nfc_no_pages(), _nfc_no_table(), n) { return false; }
        if _combines_left(n) { return nfc(s) == s; }
        prev_cc = cc;
        i += 1;
    }
    return true;
}

pub function eq_canonical(a: string, b: string): bool {
    if a == b { return true; }
    return nfc(a) == nfc(b);
}

`)

	b.WriteString(strings.NewReplacer(
		"$CR", strconv.Itoa(gcbCR),
		"$LF", strconv.Itoa(gcbLF),
		"$CONTROL", strconv.Itoa(gcbControl),
		"$EXTEND", strconv.Itoa(gcbExtend),
		"$ZWJ", strconv.Itoa(gcbZWJ),
		"$RI", strconv.Itoa(gcbRegionalIndicator),
		"$PREPEND", strconv.Itoa(gcbPrepend),
		"$SPACINGMARK", strconv.Itoa(gcbSpacingMark),
		"$LVT", strconv.Itoa(gcbLVT),
		"$LV", strconv.Itoa(gcbLV),
		"$L", strconv.Itoa(gcbL),
		"$V", strconv.Itoa(gcbV),
		"$T", strconv.Itoa(gcbT),
	).Replace(`function _gcb_of(cp: char): i32 {
    let n = cp as i32;
    let t = _gcb_ranges();
    let lo = 0;
    let hi = t.len() / 12 - 1;
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 12;
        if n < _fld(t, base) { hi = mid - 1; }
        else if n > _fld(t, base + 4) { lo = mid + 1; }
        else { return _fld(t, base + 8); }
    }
    return 0;
}

function _is_extpict(cp: char): bool {
    return _in_ranges(_extpict_ranges(), cp as i32);
}

function _gcb_break(prev: i32, cur: i32, ri: i32, pict: i32, cur_pict: bool): bool {
    if prev == $CR && cur == $LF { return false; }
    if prev == $CR || prev == $LF || prev == $CONTROL { return true; }
    if cur == $CR || cur == $LF || cur == $CONTROL { return true; }
    if prev == $L && (cur == $L || cur == $V || cur == $LV || cur == $LVT) { return false; }
    if (prev == $LV || prev == $V) && (cur == $V || cur == $T) { return false; }
    if (prev == $LVT || prev == $T) && cur == $T { return false; }
    if cur == $EXTEND || cur == $ZWJ { return false; }
    if cur == $SPACINGMARK { return false; }
    if prev == $PREPEND { return false; }
    if pict == 2 && cur_pict { return false; }
    if prev == $RI && cur == $RI && ri % 2 == 1 { return false; }
    return true;
}

function _pict_next(pict: i32, cls: i32, cur_pict: bool): i32 {
    if cur_pict { return 1; }
    if pict == 1 && cls == $EXTEND { return 1; }
    if pict == 1 && cls == $ZWJ { return 2; }
    return 0;
}

// Byte offset following the grapheme beginning at start, or None if start
// does not point to a valid scalar. Invalid UTF-8 ends the current cluster.
pub function grapheme_end(s: string, start: i32): Option[i32] {
    let Some(first) = utf8.decode_at(s, start) else { return None; };
    let cp = first.0 as char;
    let prev = _gcb_of(cp);
    let ri = if prev == $RI { 1 } else { 0 };
    let pict = _pict_next(0, prev, _is_extpict(cp));
    let i = start + first.1;
    while i < s.len() {
        let Some(next) = utf8.decode_at(s, i) else { break; };
        let cur = next.0 as char;
        let cls = _gcb_of(cur);
        let cur_pict = _is_extpict(cur);
        if _gcb_break(prev, cls, ri, pict, cur_pict) { break; }
        ri = if cls == $RI { ri + 1 } else { 0 };
        pict = _pict_next(pict, cls, cur_pict);
        prev = cls;
        i += next.1;
    }
    return Some(i);
}

` + graphemeScanner("pub function graphemes(s: string): string[]", "let out: string[] = []; let start = 0;", "out", "out = out.append(slice_unchecked(s, start, i) + \"\"); start = i;", "out.append(slice_unchecked(s, start, n) + \"\")") +
		graphemeScanner("pub function grapheme_count(s: string): i32", "let out = 1;", "0", "out += 1;", "out") +
		graphemeScanner("function _grapheme_ends(s: string): i32[]", "let out: i32[] = [];", "out", "out = out.append(i);", "out.append(n)") + `
pub function reverse_graphemes(s: string): string {
    let n = s.len();
    if n == 0 { return ""; }
    let ends = _grapheme_ends(s);
    let bytes = s.bytes();
    let h = buf_new(n);
    let i = ends.len() - 1;
    while i >= 0 {
        let start = 0;
        if i > 0 { start = ends[i - 1]; }
        buf_push_bytes_range(h, bytes, start, ends[i]);
        i -= 1;
    }
    let result = "";
    unsafe {
        result = string_from_bytes_unchecked(buf_take_bytes(h));
    }
    buf_free(h);
    return result;
}

// The start of the record of width fields whose first field is n, or -1.
function _record_of(t: string, width: i32, n: i32): i32 {
    return _record_in(t, width, n, 0, t.len() / (width * 4) - 1);
}

// _record_of, with a search of the records from first to last only.
function _record_in(t: string, width: i32, n: i32, first: i32, last: i32): i32 {
    let size = width * 4;
    let lo = first;
    let hi = last;
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * size;
        let key = _fld(t, base);
        if n < key { hi = mid - 1; }
        else if n > key { lo = mid + 1; }
        else { return base; }
    }
    return -1;
}

// The start of the record of the table t of ranges that holds n, or -1. A
// record has the first and the last code point of a range and its value,
// and x is the page index of t.
function _range_of(t: string, x: string, n: i32): i32 {
    let (lo, hi) = _rows(x, t.len() / 12, n);
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 12;
        if n < _fld(t, base) { hi = mid - 1; }
        else if n > _fld(t, base + 4) { lo = mid + 1; }
        else { return base; }
    }
    return -1;
}

// The number of the Bidi_Class of c, in the order of the enum Class of std/bidi.
pub function bidi_class(c: char): i32 {
    let t = _bidi_ranges();
    let at = _range_of(t, _bidi_index(), c as i32);
    if at < 0 { return 0; }
    return _fld(t, at + 8);
}

// A paired bracket, with the Bidi_Paired_Bracket of it: the bracket that
// closes or opens the pair.
pub enum BidiBracket { OpenBracket(char), CloseBracket(char) }

// The paired bracket that c is.
pub function bidi_bracket(c: char): Option[BidiBracket] {
  let t = _bidi_bracket_table();
  let at = _record_of(t, 3, c as i32);
  if at < 0 {
    return None;
  }
  let pair = _fld(t, at + 4) as char;
  return Some(if _fld(t, at + 8) == 1 { OpenBracket(pair) } else { CloseBracket(pair) });
}

// The Bidi_Mirroring_Glyph of c.
pub function bidi_mirror(c: char): Option[char] {
    let t = _bidi_mirror_table();
    let (lo, hi) = _rows(_bidi_mirror_index(), t.len() / 8, c as i32);
    let at = _record_in(t, 2, c as i32, lo, hi);
    if at < 0 { return None; }
    return Some(_fld(t, at + 4) as char);
}

// The values of Joining_Type, from U to T in the order of ArabicShaping.txt.
@derive(cmp.Eq, cmp.Debug)
pub enum JoiningType { NonJoining, JoinCausing, DualJoining, RightJoining, LeftJoining, Transparent }

// The Joining_Type of c.
pub function joining_type(c: char): JoiningType {
    return match _staged(_joining_index(), _joining_pages(), _joining_table(), c as i32) {
        1 => JoinCausing,
        2 => DualJoining,
        3 => RightJoining,
        4 => LeftJoining,
        5 => Transparent,
        _ => NonJoining,
    };
}

// The values of East_Asian_Width (UAX #11).
@derive(cmp.Eq, cmp.Debug)
pub enum EastAsianWidth { Neutral, Ambiguous, Halfwidth, Wide, Fullwidth, Narrow }

function _east_asian_width_of(n: i32): EastAsianWidth {
    return match n {
        1 => Ambiguous,
        2 => Halfwidth,
        3 => Wide,
        4 => Fullwidth,
        5 => Narrow,
        _ => Neutral,
    };
}

// The East_Asian_Width of c.
pub function east_asian_width(c: char): EastAsianWidth {
    let t = _width_ranges();
    let at = _range_of(t, _width_index(), c as i32);
    if at < 0 { return Neutral; }
    return _east_asian_width_of(_fld(t, at + 8));
}

// The values of Vertical_Orientation (UAX #50). In a vertical line, a
// Rotated character turns by 90 degrees clockwise, and an Upright one stays
// upright. The other two take the vertical form of the font. When the font
// has none, a FormOrUpright character stays upright, and a FormOrRotated one
// turns.
@derive(cmp.Eq, cmp.Debug)
pub enum VerticalOrientation { Rotated, Upright, FormOrUpright, FormOrRotated }

// The Vertical_Orientation of c.
pub function vertical_orientation(c: char): VerticalOrientation {
    let t = _turn_ranges();
    let at = _range_of(t, _turn_index(), c as i32);
    if at < 0 { return Rotated; }
    return match _fld(t, at + 8) {
        1 => Upright,
        2 => FormOrUpright,
        3 => FormOrRotated,
        _ => Rotated,
    };
}

// east_asian_width_ranges gives the code points with the East_Asian_Width
// ` + "`width`" + ` other than Neutral, as pairs of the first and the last code
// point of each range in order.
pub function east_asian_width_ranges(width: EastAsianWidth): i32[] {
    let t = _width_ranges();
    let out: i32[] = [];
    for r in 0..t.len() / 12 {
        if _east_asian_width_of(_fld(t, r * 12 + 8)) == width {
            out = out.append(_fld(t, r * 12)).append(_fld(t, r * 12 + 4));
        }
    }
    return out;
}

// The script of c (UAX #24) as its ISO 15924 code in lower case, such as
// "latn" or "arab". Common is "zyyy", Inherited is "zinh", and a code point
// with no script is "zzzz".
pub function script(c: char): string {
    return _script_code(_script_of(c as i32));
}

// The code of the script with the number k of _script_code_table: 0 is no
// script, 1 is Common and 2 is Inherited.
function _script_code(k: i32): string {
    return slice_unchecked(_script_code_table(), 4 * k, 4 * k + 4) + "";
}

function _script_of(n: i32): i32 {
    if n < 128 { return _script_ascii(n); }
    let t = _script_ranges();
    let at = _range_of(t, _script_index(), n);
    if at < 0 { return 0; }
    return _fld(t, at + 8);
}

// The number of the script of the ASCII character n: Latin for a letter,
// or Common.
function _script_ascii(n: i32): i32 {
    return if (n | 32) >= 97 && (n | 32) <= 122 { _SCRIPT_LATIN } else { 1 };
}

// A part of a text with one script: the bytes from start to end, and the
// code of the script as script gives it.
pub struct ScriptRun {
    start: i32,
    end: i32,
    script: string,
}

// The open brackets that have no close bracket yet: the close bracket and
// the number of the script of each. Only the first depth entries count.
struct ScriptBrackets {
    close: i32[],
    script: i32[],
    depth: i32,
}

// b without its first open bracket, which is the oldest.
function _script_oldest_out(own b: ScriptBrackets): ScriptBrackets {
    let close = b.close;
    let script = b.script;
    for k in 1..b.depth {
        close = close.with(k - 1, close[k]);
        script = script.with(k - 1, script[k]);
    }
    return ScriptBrackets { close: close, script: script, depth: b.depth - 1 };
}

// b with an open bracket whose close bracket is close, in a part with the
// script run. b keeps the last 32 open brackets.
function _script_open(own b: ScriptBrackets, close: i32, run: i32): ScriptBrackets {
    if b.depth == 32 {
        return _script_open(_script_oldest_out(b), close, run);
    }
    let d = b.depth;
    if d < b.close.len() {
        return ScriptBrackets { close: b.close.with(d, close), script: b.script.with(d, run), depth: d + 1 };
    }
    return ScriptBrackets { close: b.close.append(close), script: b.script.append(run), depth: d + 1 };
}

// b without the last open bracket of the close bracket n and the brackets
// in it, and the script of that open bracket. A close bracket with no
// open bracket changes nothing and is Common.
function _script_close(own b: ScriptBrackets, n: i32): (ScriptBrackets, i32) {
    let d = b.depth;
    while d > 0 && b.close[d - 1] != n {
        d -= 1;
    }
    if d == 0 { return (b, 1); }
    let script = b.script[d - 1];
    return (ScriptBrackets { ...b, depth: d - 1 }, script);
}

// The script of the character n with the script sc for script_runs, and b
// after it. A close bracket gets the script of its open bracket.
function _script_paired(own b: ScriptBrackets, n: i32, sc: i32, run: i32): (ScriptBrackets, i32) {
    if sc != 1 { return (b, sc); }
    let t = _bidi_bracket_table();
    let at = _record_of(t, 3, n);
    if at < 0 { return (b, sc); }
    if _fld(t, at + 8) == 1 {
        return (_script_open(b, _fld(t, at + 4), run), sc);
    }
    return _script_close(b, n);
}

// b with the script sc for each open bracket. The brackets before the
// first character with a script wait for it.
function _script_started(own b: ScriptBrackets, sc: i32): ScriptBrackets {
    let script = b.script;
    for k in 0..b.depth {
        script = script.with(k, sc);
    }
    return ScriptBrackets { ...b, script: script };
}

// The range of code points around a character that have one script, and
// the number of that script.
struct ScriptSpan {
    lo: i32,
    hi: i32,
    script: i32,
}

function _script_span(n: i32): ScriptSpan {
    let t = _script_ranges();
    let at = _range_of(t, _script_index(), n);
    if at < 0 { return ScriptSpan { lo: n, hi: n, script: 0 }; }
    return ScriptSpan { lo: _fld(t, at), hi: _fld(t, at + 4), script: _fld(t, at + 8) };
}

// The first byte from i of s that can end a part or that is a bracket.
// An ASCII character that is no bracket cannot end a part, unless it is a
// letter and the part is not Latin.
function _script_plain_end(s: string, i: i32, latin: bool): i32 {
    let n = s.len();
    let k = i;
    while k < n {
        let c = s[k] as i32;
        if c >= 128 || c == 40 || c == 41 { return k; }
        let low = c | 32;
        if low == 123 || low == 125 || !latin && low >= 97 && low <= 122 { return k; }
        k += 1;
    }
    return n;
}

// The parts of a text so far, and the number and the code of each script
// in them. The string of a code is made one time for a text.
struct ScriptParts {
    out: ScriptRun[],
    numbers: i32[],
    codes: string[],
}

// p with the part from start to end of the script with the number run.
function _script_part(own p: ScriptParts, start: i32, end: i32, run: i32): ScriptParts {
    let k = 0;
    while k < p.numbers.len() && p.numbers[k] != run {
        k += 1;
    }
    if k < p.numbers.len() {
        let known = p.codes[k];
        return ScriptParts { ...p, out: p.out.append(ScriptRun { start: start, end: end, script: known }) };
    }
    let code = _script_code(run);
    return ScriptParts { out: p.out.append(ScriptRun { start: start, end: end, script: code }), numbers: p.numbers.append(run), codes: p.codes.append(code) };
}

// The character at the byte i of s and the count of its bytes. A byte
// that is not UTF-8 is U+FFFD.
function _script_char(s: string, i: i32): (i32, i32) {
    let c = s[i] as i32;
    if c < 128 { return (c, 1); }
    match utf8.decode_at(s, i) {
        Some(pair) => { return pair; },
        None => { return (0xFFFD, 1); }
    }
}

// The state of script_runs: the parts before the part that is open, the
// open brackets, the first byte of the open part and the number of its
// script.
struct ScriptState {
    parts: ScriptParts,
    brackets: ScriptBrackets,
    start: i32,
    run: i32,
}

// st after the character cp at the byte i, whose script has the number
// sc. A character with a script other than the script of the open part
// ends that part, but the first script of a text ends no part.
function _script_step(own st: ScriptState, i: i32, cp: i32, sc: i32): ScriptState {
    let (b, paired) = _script_paired(st.brackets, cp, sc, st.run);
    if paired == 1 || paired == 2 || paired == st.run {
        return ScriptState { ...st, brackets: b };
    }
    if st.run == 1 {
        return ScriptState { ...st, brackets: _script_started(b, paired), run: paired };
    }
    return ScriptState { parts: _script_part(st.parts, st.start, i, st.run), brackets: b, start: i, run: paired };
}

// script_runs gives the parts of s with one script each, in order. A
// character of Common or Inherited is in the part of the character before
// it. At the start of the text, such a character is in the part of the
// first character with a script. A close bracket is in a part with the
// script of its open bracket, for the last 32 open brackets. A text with
// no script is one part of Common, and an empty text has no part.
pub function script_runs(s: string): ScriptRun[] {
    let st = ScriptState { parts: ScriptParts { out: [], numbers: [], codes: [] }, brackets: ScriptBrackets { close: [], script: [], depth: 0 }, start: 0, run: 1 };
    let span = ScriptSpan { lo: 0, hi: -1, script: 0 };
    let n = s.len();
    let run = 1;
    let i = _script_plain_end(s, 0, false);
    while i < n {
        let (cp, w) = _script_char(s, i);
        if cp >= 128 && (cp < span.lo || cp > span.hi) {
            span = _script_span(cp);
        }
        let sc = if cp < 128 { _script_ascii(cp) } else { span.script };
        if sc != run || sc == 1 {
            st = _script_step(st, i, cp, sc);
            run = st.run;
        }
        i = _script_plain_end(s, i + w, run == _SCRIPT_LATIN);
    }
    if n == 0 { return st.parts.out; }
    return _script_part(st.parts, st.start, n, run).out;
}

// The Canonical_Combining_Class of c, from 0 to 254.
pub function combining_class(c: char): i32 {
    return _ccc_of(c);
}

// The full canonical decomposition of c, or c alone when it has none.
pub function decomposition(c: char): char[] {
    let none: char[] = [];
    return _decomp_append(none, c);
}

// The canonical decomposition of c by one step: one or two characters,
// or c alone when it has none. A Hangul syllable with a final consonant
// gives the syllable without it, then the final consonant.
pub function decomposition_step(c: char): char[] {
    let n = c as i32;
    if !_decomposes(n) { return [c]; }
    if n >= 44032 && n < 55204 && (n - 44032) % 28 != 0 {
        return [(n - (n - 44032) % 28) as char, (4519 + (n - 44032) % 28) as char];
    }
    let t = _decomp_step_table();
    let (lo, hi) = _rows(_decomp_step_index(), t.len() / 12, n);
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 12;
        let from = _fld(t, base);
        if n < from {
            hi = mid - 1;
        } else if n > from {
            lo = mid + 1;
        } else {
            let a = _fld(t, base + 4) as char;
            let b = _fld(t, base + 8);
            return if b == 0 { [a] } else { [a, b as char] };
        }
    }
    return decomposition(c);
}

// The primary composite of a and b, or 0 when they do not compose.
pub function composition(a: char, b: char): i32 {
    return _compose_pair(a, b);
}

function _wb_of(cp: char): i32 {
    let t = _wb_ranges();
    let n = cp as i32;
    let lo = 0;
    let hi = t.len() / 12 - 1;
    while lo <= hi {
        let mid = lo + (hi - lo) / 2;
        let base = mid * 12;
        if n < _fld(t, base) { hi = mid - 1; }
        else if n > _fld(t, base + 4) { lo = mid + 1; }
        else { return _fld(t, base + 8); }
    }
    return 0;
}

function _wb_ignorable(cls: i32): bool {
    return cls == 4 || cls == 5 || cls == 7;
}

function _wb_needs_next(cls: i32): bool {
    return cls == 11 || cls == 12 || cls == 13 || cls == 14 || cls == 15;
}

function _wb_next(s: string, i: i32): i32 {
    let n = s.len();
    let j = i;
    while j < n {
        let cp = 0 as char;
        let w = 1;
        match utf8.decode_at(s, j) {
            Some(pair) => { cp = (pair.0) as char; w = pair.1; },
            None => { cp = (s[j]) as char; w = 1; }
        }
        let cls = _wb_of(cp);
        if !_wb_ignorable(cls) { return cls; }
        j += w;
    }
    return 0 - 1;
}

function _wb_break(prev2: i32, prev: i32, raw_prev: i32, cur: i32, next: i32, ri: i32, cur_pict: bool): bool {
    if raw_prev == 1 && cur == 2 { return false; }
    if raw_prev == 3 || raw_prev == 1 || raw_prev == 2 { return true; }
    if cur == 3 || cur == 1 || cur == 2 { return true; }
    if raw_prev == 5 && cur_pict { return false; }
    if raw_prev == 18 && cur == 18 { return false; }
    if _wb_ignorable(cur) { return false; }

    let ah_prev = prev == 10 || prev == 9;
    let ah_prev2 = prev2 == 10 || prev2 == 9;
    let ah_cur = cur == 10 || cur == 9;
    let ah_next = next == 10 || next == 9;
    let mid_letter_q = cur == 14 || cur == 13 || cur == 11;
    let prev_mid_letter_q = prev == 14 || prev == 13 || prev == 11;
    let mid_num_q = cur == 15 || cur == 13 || cur == 11;
    let prev_mid_num_q = prev == 15 || prev == 13 || prev == 11;

    if ah_prev && ah_cur { return false; }
    if ah_prev && mid_letter_q && ah_next { return false; }
    if ah_prev2 && prev_mid_letter_q && ah_cur { return false; }
    if prev == 9 && cur == 11 { return false; }
    if prev == 9 && cur == 12 && next == 9 { return false; }
    if prev2 == 9 && prev == 12 && cur == 9 { return false; }
    if prev == 16 && cur == 16 { return false; }
    if ah_prev && cur == 16 { return false; }
    if prev == 16 && ah_cur { return false; }
    if prev2 == 16 && prev_mid_num_q && cur == 16 { return false; }
    if prev == 16 && mid_num_q && next == 16 { return false; }
    if prev == 8 && cur == 8 { return false; }
    if (ah_prev || prev == 16 || prev == 8 || prev == 17) && cur == 17 { return false; }
    if prev == 17 && (ah_cur || cur == 16 || cur == 8) { return false; }
    if prev == 6 && cur == 6 && ri % 2 == 1 { return false; }
    return true;
}

function _wb_is_word(s: string, a: i32, b: i32): bool {
    let i = a;
    while i < b {
        let cp = 0 as char;
        let w = 1;
        match utf8.decode_at(s, i) {
            Some(pair) => { cp = (pair.0) as char; w = pair.1; },
            None => { cp = (s[i]) as char; w = 1; }
        }
        let n = cp as i32;
        if _is_letter_cp(n) || _is_digit_cp(n) { return true; }
        i += w;
    }
    return false;
}

pub function word_segments(s: string): string[] {
    let out: string[] = [];
    let n = s.len();
    if n == 0 { return out; }
    let start = 0;
    let i = 0;
    let prev2 = -1;
    let prev = -1;
    let raw_prev = -1;
    let ri = 0;
    while i < n {
        let cp = 0 as char;
        let w = 1;
        match utf8.decode_at(s, i) {
            Some(pair) => { cp = (pair.0) as char; w = pair.1; },
            None => { cp = (s[i]) as char; w = 1; }
        }
        let cls = _wb_of(cp);
        if i > 0 {
            let nxt = -1;
            if _wb_needs_next(cls) { nxt = _wb_next(s, i + w); }
            if _wb_break(prev2, prev, raw_prev, cls, nxt, ri, _is_extpict(cp)) {
                out = out.append((slice_unchecked(s, start, i) + ""));
                start = i;
            }
        }
        raw_prev = cls;
        if !_wb_ignorable(cls) {
            prev2 = prev;
            prev = cls;
            if cls == 6 { ri += 1; } else { ri = 0; }
        }
        i += w;
    }
    return out.append((slice_unchecked(s, start, n) + ""));
}

pub function words(s: string): string[] {
    let segs = word_segments(s);
    let out: string[] = [];
    let i = 0;
    let off = 0;
    while i < segs.len() {
        let w = segs[i].len();
        if _wb_is_word(s, off, off + w) { out = out.append(segs[i]); }
        off += w;
        i += 1;
    }
    return out;
}

pub function word_count(s: string): i32 {
    let n = s.len();
    if n == 0 { return 0; }
    let count = 0;
    let start = 0;
    let i = 0;
    let prev2 = -1;
    let prev = -1;
    let raw_prev = -1;
    let ri = 0;
    while i < n {
        let cp = 0 as char;
        let w = 1;
        match utf8.decode_at(s, i) {
            Some(pair) => { cp = (pair.0) as char; w = pair.1; },
            None => { cp = (s[i]) as char; w = 1; }
        }
        let cls = _wb_of(cp);
        if i > 0 {
            let nxt = -1;
            if _wb_needs_next(cls) { nxt = _wb_next(s, i + w); }
            if _wb_break(prev2, prev, raw_prev, cls, nxt, ri, _is_extpict(cp)) {
                if _wb_is_word(s, start, i) { count += 1; }
                start = i;
            }
        }
        raw_prev = cls;
        if !_wb_ignorable(cls) {
            prev2 = prev;
            prev = cls;
            if cls == 6 { ri += 1; } else { ri = 0; }
        }
        i += w;
    }
    if _wb_is_word(s, start, n) { count += 1; }
    return count;
}
`))

	src, err := fmtsource.Format(b.String())
	if err != nil {
		panic("unicodegen: generated source does not parse: " + err.Error())
	}
	return src, stats
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: unicodegen OUTPUT.fern")
		os.Exit(2)
	}
	src, stats := generate()
	if err := os.WriteFile(os.Args[1], []byte(src), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d case runs, %d table bytes, Unicode %s)\n",
		os.Args[1], stats.runs, stats.tableBytes, unicode.Version)
}
