/* Build against the target's x86-64 glibc headers. See coreutils/README.md. */
#include <features.h>
#include <stddef.h>
#include <stdio.h>
#include <utmpx.h>

#if !defined(__GLIBC__) || !defined(__x86_64__) || defined(__ILP32__)
#error "This profile describes the x86-64 Linux glibc utmpx ABI"
#endif

int main(void) {
    _Static_assert(sizeof(struct utmpx) == 384, "unexpected utmpx size");
    _Static_assert(offsetof(struct utmpx, ut_tv.tv_sec) == 340, "unexpected seconds offset");
    struct utmpx entry = {0};
    _Static_assert(sizeof(entry.ut_tv.tv_sec) == 4, "unexpected seconds width");
    entry.ut_tv.tv_sec = -1;
    puts("// Generated from the target headers by scripts/gen-utmp-abi.c.");
    printf("pub const X86_64_UNSIGNED_SECONDS: boolean = %s;\n",
           entry.ut_tv.tv_sec > 0 ? "true" : "false");
    return 0;
}
