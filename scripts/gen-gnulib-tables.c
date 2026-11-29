/*
 * Write the column widths and the blank characters of gnulib as a Fern
 * module.
 *
 * GNU coreutils on Darwin does not take these from the libc in a UTF-8
 * locale. gnulib replaces the wcwidth of Darwin, because that function
 * gives a width to some characters that have none, so the width of a
 * character is uc_width of gnulib. The wchar_t of Darwin is not Unicode in
 * each locale, so c32isblank is uc_is_blank of gnulib. This program asks
 * the tables of the two functions for each code point and writes
 * coreutils/lib/gnulib_tables.fern. The output depends only on the Unicode
 * version of the gnulib tree.
 *
 * Usage, with GNULIB the directory that holds lib/uniwidth:
 *   cc -O2 -I "$GNULIB/lib" -o gen-gnulib-tables scripts/gen-gnulib-tables.c
 *   ./gen-gnulib-tables "$GNULIB/lib/uniwidth/width0.h" > coreutils/lib/gnulib_tables.fern
 */
#include <stdio.h>
#include <string.h>

typedef unsigned int ucs4_t;

#include "uniwidth/width0.h"

#include "unictype/bitmap.h"
#include "uniwidth/width2.h"

#include "unictype/ctype_blank.h"

#define TOP 0x110000
#define SIZEOF(a) (sizeof(a) / sizeof(a[0]))

/* uc_width of lib/uniwidth/width.c for an encoding that is not CJK. */
static int width(ucs4_t uc) {
  if ((uc >> 9) < SIZEOF(nonspacing_table_ind)) {
    int ind = nonspacing_table_ind[uc >> 9];
    if (ind >= 0 && ((nonspacing_table_data[64 * ind + ((uc >> 3) & 63)] >> (uc & 7)) & 1)) {
      return uc > 0 && uc < 0xa0 ? -1 : 0;
    }
  } else if ((uc >> 9) == (0xe0000 >> 9)) {
    if (uc >= 0xe0100) {
      if (uc <= 0xe01ef) {
        return 0;
      }
    } else if (uc >= 0xe0020 ? uc <= 0xe007f : uc == 0xe0001) {
      return 0;
    }
  }
  return bitmap_lookup(&u_width2, uc) ? 2 : 1;
}

/* uc_is_blank as a width, so that one function writes each list. */
#define BLANK 3

static int value(ucs4_t uc, int want) {
  return want == BLANK ? (bitmap_lookup(&u_is_blank, uc) ? BLANK : 1) : width(uc);
}

/* The ranges of the code points of one value, eight values to a line, in
 * the layout of fern -fmt. */
static void ranges(const char *name, const char *what, int want) {
  int n = 0;
  printf("\n// The code points %s, as pairs of the first and the last of each\n// range.\n", what);
  printf("pub function %s(): i32[] {\n  return [", name);
  for (int cp = 0; cp < TOP; cp++) {
    if (value((ucs4_t)cp, want) != want) {
      continue;
    }
    int hi = cp;
    while (hi + 1 < TOP && value((ucs4_t)(hi + 1), want) == want) {
      hi++;
    }
    printf(n % 8 == 0 ? "\n    %d, %d," : " %d, %d,", cp, hi);
    n += 2;
    cp = hi;
  }
  printf("\n  ];\n}\n");
}

/* The Unicode version in the first lines of a generated table. */
static const char *version(const char *path, char *buf, size_t n) {
  FILE *f = fopen(path, "r");
  buf[0] = '\0';
  if (!f) {
    return buf;
  }
  char line[512];
  while (fgets(line, sizeof line, f)) {
    const char *at = strstr(line, "for Unicode ");
    if (at) {
      at += strlen("for Unicode ");
      size_t len = strcspn(at, " */\n");
      if (len > 0 && at[len - 1] == '.') {
        len--;
      }
      if (len >= n) {
        len = n - 1;
      }
      memcpy(buf, at, len);
      buf[len] = '\0';
      break;
    }
  }
  fclose(f);
  return buf;
}

int main(int argc, char **argv) {
  char ver[64];
  if (argc != 2) {
    fprintf(stderr, "usage: gen-gnulib-tables GNULIB/lib/uniwidth/width0.h > coreutils/lib/gnulib_tables.fern\n");
    return 2;
  }
  if (version(argv[1], ver, sizeof ver)[0] == '\0') {
    fprintf(stderr, "gen-gnulib-tables: %s names no Unicode version\n", argv[1]);
    return 1;
  }
  printf("// The column widths and the blank characters of gnulib in a UTF-8 locale,\n");
  printf("// for Unicode %s: uc_width and uc_is_blank. GNU coreutils on Darwin takes\n", ver);
  printf("// them from gnulib, not from the libc. scripts/gen-gnulib-tables.c writes\n");
  printf("// this file from a gnulib tree. Do not edit it by hand. A code point in no\n");
  printf("// width list has the width 1.\n");
  ranges("control_ranges", "that do not print", -1);
  ranges("zero_ranges", "of width 0", 0);
  ranges("wide_ranges", "of width 2", 2);
  ranges("blank_ranges", "that are blank", BLANK);
  return 0;
}
