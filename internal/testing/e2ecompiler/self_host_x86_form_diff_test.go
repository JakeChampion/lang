package e2ecompiler

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/tables/x86tbl"
)

func aluFormCases() []string {
	var out []string
	for _, m := range x86tbl.ALU.Spellings() {
		for _, w := range []struct{ sfx, dst, src string }{
			{"b", "%dl", "%cl"}, {"w", "%dx", "%cx"}, {"l", "%edx", "%ecx"}, {"q", "%rdx", "%rcx"},
		} {
			out = append(out,
				fmt.Sprintf("%s%s %s, %s", m, w.sfx, w.src, w.dst),
				fmt.Sprintf("%s%s (%%rbx), %s", m, w.sfx, w.dst),
				fmt.Sprintf("%s%s %s, (%%rbx)", m, w.sfx, w.dst),
				fmt.Sprintf("%s%s $7, %s", m, w.sfx, w.dst),
				fmt.Sprintf("%s%s $7, (%%rbx)", m, w.sfx),
			)
		}
	}
	return out
}

func shiftFormCases() []string {
	var out []string
	for _, m := range x86tbl.Shift.Spellings() {
		for _, w := range []struct{ sfx, reg string }{{"b", "%dl"}, {"w", "%dx"}, {"l", "%edx"}, {"q", "%rdx"}} {
			out = append(out,
				fmt.Sprintf("%s%s $1, %s", m, w.sfx, w.reg),
				fmt.Sprintf("%s%s $3, %s", m, w.sfx, w.reg),
				fmt.Sprintf("%s%s %%cl, %s", m, w.sfx, w.reg),
				fmt.Sprintf("%s%s $3, (%%rbx)", m, w.sfx),
			)
		}
	}
	return out
}

func extendLeaFormCases() []string {
	return []string{
		"leaw (%rbx), %cx",
		"leal (%rbx), %edx",
		"leaq (%rbx), %rdx",
		"leal (%rbx,%rax,4), %edx",
		"leaq (%rbx,%rax,4), %rdx",
		"leaq -32(%rbp), %rdi",
		"leaq -31(%rax,%rdx), %r9",
		"leaq 31(%r9), %rdx",
		"leaq (%r9,%r11), %rdx",
		"movzbw %cl, %dx",
		"movzbw (%rbx), %dx",
		"movzbl %cl, %edx",
		"movzbl (%rbx), %edx",
		"movzbq %cl, %rdx",
		"movzbq (%rbx), %rdx",
		"movzwl %cx, %edx",
		"movzwl (%rbx), %edx",
		"movzwq %cx, %rdx",
		"movzwq (%rbx), %rdx",
		"movsbw %cl, %dx",
		"movsbl %cl, %edx",
		"movsbl (%rbx), %edx",
		"movsbq %cl, %rdx",
		"movswl %cx, %edx",
		"movswl (%rbx), %edx",
		"movswq %cx, %rdx",
		"movslq %ecx, %rdx",
		"movslq (%rbx), %rdx",
		"movzbl %spl, %esi",
		"movzbq %r9b, %r10",
		"movsbl %sil, %edx",
	}
}

func miscFormCases() []string {
	var out []string
	for _, w := range []struct{ sfx, a, b string }{{"l", "%ecx", "%edx"}, {"q", "%rcx", "%rdx"}} {
		out = append(out,
			fmt.Sprintf("test%s %s, %s", w.sfx, w.a, w.b),
			fmt.Sprintf("test%s $7, %s", w.sfx, w.b),
			fmt.Sprintf("bswap%s %s", w.sfx, w.a),
			fmt.Sprintf("imul%s %s, %s", w.sfx, w.a, w.b),
			fmt.Sprintf("imul%s $9, %s, %s", w.sfx, w.a, w.b),
			fmt.Sprintf("imul%s $2, -16(%%rbx), %s", w.sfx, w.b),
			fmt.Sprintf("imul%s $972, 8(%%r12), %s", w.sfx, w.b),
			fmt.Sprintf("imul%s $-3, %s", w.sfx, w.a),
			fmt.Sprintf("imul%s $972, %s", w.sfx, w.b),
			fmt.Sprintf("mov%s %s, %s", w.sfx, w.a, w.b),
			fmt.Sprintf("mov%s $9, %s", w.sfx, w.b),
			fmt.Sprintf("mov%s (%%rbx), %s", w.sfx, w.b),
			fmt.Sprintf("mov%s %s, (%%rbx)", w.sfx, w.b),
		)
		for _, m := range x86tbl.BitTest.Spellings() {
			out = append(out,
				fmt.Sprintf("%s%s %s, %s", m, w.sfx, w.a, w.b),
				fmt.Sprintf("%s%s $3, %s", m, w.sfx, w.b),
			)
		}
		for _, m := range []string{"xchg", "xadd", "cmpxchg"} {
			out = append(out, fmt.Sprintf("%s%s %s, %s", m, w.sfx, w.a, w.b))
		}
	}
	for _, m := range append(x86tbl.Unary.Spellings(), x86tbl.IncDec.Spellings()...) {
		for _, w := range []struct{ sfx, reg string }{{"b", "%cl"}, {"l", "%ecx"}, {"q", "%rcx"}} {
			out = append(out,
				fmt.Sprintf("%s%s %s", m, w.sfx, w.reg),
				fmt.Sprintf("%s%s (%%rbx)", m, w.sfx),
			)
		}
	}
	return out
}

func vexFormCases() []string {
	return []string{
		"vmovdqu (%rax,%rdx), %ymm0",
		"vmovdqu (%r8,%r9), %ymm3",
		"vmovdqu (%rdi), %ymm9",
		"vmovdqu %ymm1, %ymm0",
		"vpbroadcastb %xmm1, %ymm1",
		"vpbroadcastb %xmm9, %ymm10",
		"vpcmpeqb %ymm1, %ymm0, %ymm0",
		"vpcmpeqb %ymm9, %ymm10, %ymm11",
		"vpcmpeqb (%rax,%rdx), %ymm1, %ymm0",
		"vpcmpeqb (%r9), %ymm1, %ymm0",
		"vpmovmskb %ymm0, %eax",
		"vpmovmskb %ymm0, %r9d",
		"vpmovmskb %ymm10, %r11d",
		"vmovupd 8(%rsi,%rdx,8), %ymm0",
		"vmovupd (%r8,%r9), %ymm11",
		"vmovupd %ymm0, 8(%rax,%rdx,8)",
		"vmovupd %ymm12, (%r10)",
		"vbroadcastsd %xmm1, %ymm1",
		"vbroadcastsd %xmm9, %ymm10",
		"vmulpd %ymm1, %ymm0, %ymm0",
		"vmulpd %ymm9, %ymm10, %ymm11",
		"vmulpd 8(%rsi,%rdx,8), %ymm1, %ymm0",
		"vmulpd (%r8,%r9,8), %ymm12, %ymm13",
		"vmovdqu (%r9), %xmm0",
		"vmovdqu (%r10), %xmm11",
		"vmovdqu %xmm3, 16(%rdi)",
		"vpmovmskb %xmm1, %edx",
		"vpmovmskb %xmm9, %r11d",
		"vbroadcasti128 (%r11), %ymm2",
		"vbroadcasti128 80(%r11), %ymm7",
		"vbroadcasti128 16(%rax), %ymm12",
		"vpand %ymm5, %ymm0, %ymm1",
		"vpand %xmm13, %xmm8, %xmm8",
		"vpor %ymm9, %ymm1, %ymm1",
		"vpor %xmm1, %xmm10, %xmm12",
		"vpxor %ymm6, %ymm0, %ymm8",
		"vpxor (%rax), %xmm1, %xmm2",
		"vpshufb %ymm1, %ymm2, %ymm9",
		"vpshufb %xmm8, %xmm3, %xmm1",
		"vpshufb %ymm12, %ymm11, %ymm10",
		"vpcmpeqb %xmm8, %xmm1, %xmm1",
		"vpaddusb %ymm5, %ymm0, %ymm3",
		"vpaddusb %xmm12, %xmm9, %xmm1",
		"vpsubb %ymm4, %ymm0, %ymm0",
		"vpsubb (%rdx), %xmm11, %xmm13",
		"vpsadbw %ymm3, %ymm2, %ymm2",
		"vpsadbw %xmm12, %xmm9, %xmm1",
		"vpsadbw (%r9,%r11,4), %ymm8, %ymm13",
		"vpminub %ymm3, %ymm1, %ymm8",
		"vpminub %xmm3, %xmm1, %xmm8",
		"vpminub %ymm12, %ymm9, %ymm10",
		"vpaddb %ymm3, %ymm1, %ymm8",
		"vpaddb %xmm13, %xmm9, %xmm2",
		"vpaddb (%rdx), %xmm11, %xmm13",
		"vpmaxub %ymm12, %ymm9, %ymm10",
		"vpmaxub %xmm3, %xmm1, %xmm8",
		"vpaddsb %xmm4, %xmm12, %xmm1",
		"vpaddsb %ymm9, %ymm2, %ymm11",
		"vpsubsb %xmm14, %xmm0, %xmm5",
		"vpsubsb %ymm1, %ymm10, %ymm3",
		"vpavgb %xmm2, %xmm8, %xmm9",
		"vpavgb %ymm13, %ymm4, %ymm0",
		"vpminsb %xmm7, %xmm1, %xmm12",
		"vpminsb %ymm10, %ymm11, %ymm2",
		"vpmaxsb %xmm15, %xmm6, %xmm3",
		"vpmaxsb %ymm0, %ymm9, %ymm14",
		"vpcmpgtb %xmm5, %xmm13, %xmm1",
		"vpcmpgtb %ymm8, %ymm2, %ymm10",
		"vpsrlw %xmm3, %xmm1, %xmm8",
		"vpsrlw (%rdx), %xmm11, %xmm13",
		"vpaddw %xmm3, %xmm1, %xmm8",
		"vpaddw %ymm12, %ymm9, %ymm10",
		"vpaddd %ymm12, %ymm9, %ymm10",
		"vpaddd (%rdx), %xmm11, %xmm13",
		"vpsubw (%rdx), %xmm11, %xmm13",
		"vpsubw %xmm3, %xmm1, %xmm8",
		"vpsubd %xmm3, %xmm1, %xmm8",
		"vpsubd %ymm12, %ymm9, %ymm10",
		"vpaddsw %ymm12, %ymm9, %ymm10",
		"vpaddsw (%rdx), %xmm11, %xmm13",
		"vpaddusw (%rdx), %xmm11, %xmm13",
		"vpaddusw %xmm3, %xmm1, %xmm8",
		"vpsubsw %xmm3, %xmm1, %xmm8",
		"vpsubsw %ymm12, %ymm9, %ymm10",
		"vpsubusw %ymm12, %ymm9, %ymm10",
		"vpsubusw (%rdx), %xmm11, %xmm13",
		"vpminsw (%rdx), %xmm11, %xmm13",
		"vpminsw %xmm3, %xmm1, %xmm8",
		"vpmaxsw %xmm3, %xmm1, %xmm8",
		"vpmaxsw %ymm12, %ymm9, %ymm10",
		"vpminuw %ymm12, %ymm9, %ymm10",
		"vpminuw (%rdx), %xmm11, %xmm13",
		"vpmaxuw (%rdx), %xmm11, %xmm13",
		"vpmaxuw %xmm3, %xmm1, %xmm8",
		"vpminsd %xmm3, %xmm1, %xmm8",
		"vpminsd %ymm12, %ymm9, %ymm10",
		"vpmaxsd %ymm12, %ymm9, %ymm10",
		"vpmaxsd (%rdx), %xmm11, %xmm13",
		"vpminud (%rdx), %xmm11, %xmm13",
		"vpminud %xmm3, %xmm1, %xmm8",
		"vpmaxud %xmm3, %xmm1, %xmm8",
		"vpmaxud %ymm12, %ymm9, %ymm10",
		"vpavgw %ymm12, %ymm9, %ymm10",
		"vpavgw (%rdx), %xmm11, %xmm13",
		"vpcmpeqw (%rdx), %xmm11, %xmm13",
		"vpcmpeqw %xmm3, %xmm1, %xmm8",
		"vpcmpeqd %xmm3, %xmm1, %xmm8",
		"vpcmpeqd %ymm12, %ymm9, %ymm10",
		"vpcmpgtw %ymm12, %ymm9, %ymm10",
		"vpcmpgtw (%rdx), %xmm11, %xmm13",
		"vpcmpgtd (%rdx), %xmm11, %xmm13",
		"vpcmpgtd %xmm3, %xmm1, %xmm8",
		"vpmulld %xmm3, %xmm1, %xmm8",
		"vpmulld %ymm12, %ymm9, %ymm10",
		"vpsllw %xmm12, %xmm9, %xmm10",
		"vpsllw (%rdx), %xmm11, %xmm13",
		"vpslld (%rdx), %xmm11, %xmm13",
		"vpslld %xmm3, %xmm1, %xmm8",
		"vpsrld %xmm3, %xmm1, %xmm8",
		"vpsrld %xmm12, %xmm9, %xmm10",
		"vpsraw %xmm12, %xmm9, %xmm10",
		"vpsraw (%rdx), %xmm11, %xmm13",
		"vpsrad (%rdx), %xmm11, %xmm13",
		"vpsrad %xmm3, %xmm1, %xmm8",
		"vpbroadcastb 352(%r11), %ymm2",
		"vpbroadcastb 355(%r11), %ymm5",
		"vpbroadcastb (%rax), %ymm12",
		"vpbroadcastd 252(%r10), %ymm8",
		"vpbroadcastd (%rax), %ymm12",
		"vpbroadcastd %xmm13, %ymm13",
		"vpbroadcastd %xmm7, %ymm9",
		"vpmulhuw %ymm14, %ymm1, %ymm1",
		"vpmulhuw %xmm9, %xmm10, %xmm11",
		"vpmullw %ymm7, %ymm2, %ymm2",
		"vpmullw %ymm12, %ymm9, %ymm8",
		"vpackuswb %ymm1, %ymm0, %ymm0",
		"vpackuswb %xmm9, %xmm10, %xmm11",
		"vpacksswb %xmm9, %xmm10, %xmm11",
		"vpackssdw %xmm1, %xmm2, %xmm0",
		"vpackusdw %xmm13, %xmm2, %xmm8",
		"vpunpcklbw %xmm0, %xmm9, %xmm3",
		"vpunpckhbw %xmm12, %xmm1, %xmm14",
		"vpunpcklwd %xmm0, %xmm9, %xmm3",
		"vpunpckhwd %xmm12, %xmm1, %xmm14",
		"vpmovzxbw %xmm1, %xmm2",
		"vpmovsxbw %xmm9, %xmm10",
		"vpmovzxwd %xmm12, %xmm3",
		"vpmovsxwd %xmm0, %xmm14",
		"vpmovzxdq %xmm12, %xmm3",
		"vpmovsxdq %xmm0, %xmm14",
		"vpmovsxdq 8(%r9), %xmm2",
		"vpackuswb %ymm12, %ymm9, %ymm8",
		"vpbroadcastb %xmm8, %xmm8",
		"vpbroadcastb %xmm12, %xmm3",
		"vpbroadcastd %xmm1, %xmm9",
		"vpbroadcastw %xmm3, %xmm3",
		"vpbroadcastw %xmm12, %xmm1",
		"vpbroadcastw %xmm2, %xmm14",
		"vpmaddubsw %xmm13, %xmm1, %xmm1",
		"vpmaddubsw %ymm9, %ymm10, %ymm11",
		"vpmaddwd %xmm14, %xmm1, %xmm1",
		"vpmaddwd %ymm2, %ymm12, %ymm8",
		"vpsubq %xmm3, %xmm1, %xmm8",
		"vpsubq (%rdx), %xmm11, %xmm13",
		"vpcmpeqq %xmm12, %xmm9, %xmm10",
		"vpcmpeqq (%rdx), %xmm1, %xmm0",
		"vpcmpgtq %xmm1, %xmm0, %xmm3",
		"vpsllq %xmm2, %xmm1, %xmm1",
		"vpsllq %xmm12, %xmm9, %xmm10",
		"vpsrlq %xmm2, %xmm11, %xmm4",
		"vpsrlq (%rdx), %xmm1, %xmm0",
		"vpsllq $63, %xmm0, %xmm0",
		"pinsrq $1, %rcx, %xmm0",
		"pinsrq $0, %rcx, %xmm9",
		"pextrq $1, %xmm1, %rax",
		"pextrq $0, %xmm12, %r10",
		"movmskpd %xmm1, %eax",
		"movmskpd %xmm11, %r9d",
		"movq %rcx, %xmm1",
		"vpunpcklqdq %xmm1, %xmm1, %xmm0",
		"vpsllq $44, %xmm1, %xmm2",
		"vpsrlq $24, %xmm2, %xmm2",
		"vpsrlq $32, %xmm9, %xmm10",
		"vpsllq $3, %ymm11, %ymm12",
		"vpsrlw $4, %ymm1, %ymm2",
		"vpslld $5, %ymm0, %ymm5",
		"vpsllw $4, %xmm3, %xmm0",
		"vpsllw $7, %xmm11, %xmm13",
		"vpsraw $3, %xmm1, %xmm8",
		"vpsrad $31, %xmm9, %xmm2",
		"vpsrlw $2, %xmm3, %xmm0",
		"vpsrld $27, %ymm9, %ymm14",
		"vpslld $30, %ymm12, %ymm3",
		"vpsrld $2, %xmm1, %xmm2",
		"vperm2i128 $32, %ymm4, %ymm0, %ymm8",
		"vperm2i128 $49, %ymm12, %ymm9, %ymm3",
		"vperm2i128 $32, 32(%rsp), %ymm10, %ymm1",
		"vpaddd 64(%rsp), %ymm1, %ymm1",
		"vpaddd %ymm9, %ymm10, %ymm11",
		"vpxor 480(%rsp), %ymm5, %ymm5",
		"vpand %ymm2, %ymm8, %ymm8",
		"vpor %ymm13, %ymm6, %ymm6",
		"vpshufb %ymm15, %ymm3, %ymm3",
		"vpunpckldq %ymm1, %ymm0, %ymm8",
		"vpunpckhdq %ymm11, %ymm10, %ymm9",
		"vpunpcklqdq %ymm10, %ymm8, %ymm0",
		"vpunpckhqdq %ymm3, %ymm2, %ymm12",
		"vmovdqu %ymm5, 96(%rsp)",
		"vmovdqu 448(%rsi), %ymm7",
		"vzeroupper",
		"bswapq %rax",
		"bswapq %r11",
		"notl %edx",
		"incl %edx",
		"xorl $65535, %edx",
		"vpsubusb %ymm12, %ymm2, %ymm5",
		"vpsubusb %xmm13, %xmm3, %xmm6",
		"vpsubusb %ymm9, %ymm10, %ymm11",
		"vpsrlw $4, %ymm0, %ymm0",
		"vpsrlw $4, %xmm9, %xmm0",
		"vpsrlw $3, %ymm2, %ymm10",
		"vzeroupper",
		"vpunpckldq %xmm1, %xmm2, %xmm3",
		"vpunpckldq %xmm9, %xmm10, %xmm11",
		"vpunpckldq %xmm3, %xmm2, %xmm3",
		"vpunpckldq 16(%r8,%rdx,8), %xmm12, %xmm13",
		"vpunpckldq -24(%rbp), %ymm1, %ymm2",
		"vpunpckldq 8(%rip), %ymm12, %ymm13",
		"vpunpckhdq %xmm1, %xmm2, %xmm3",
		"vpunpckhdq %xmm9, %xmm10, %xmm11",
		"vpunpckhdq %xmm3, %xmm2, %xmm3",
		"vpunpckhdq 16(%r8,%rdx,8), %xmm12, %xmm13",
		"vpunpckhdq -24(%rbp), %ymm1, %ymm2",
		"vpunpckhdq 8(%rip), %ymm12, %ymm13",
		"vpunpcklqdq %xmm1, %xmm2, %xmm3",
		"vpunpcklqdq %xmm9, %xmm10, %xmm11",
		"vpunpcklqdq %xmm3, %xmm2, %xmm3",
		"vpunpcklqdq 16(%r8,%rdx,8), %xmm12, %xmm13",
		"vpunpcklqdq -24(%rbp), %ymm1, %ymm2",
		"vpunpcklqdq 8(%rip), %ymm12, %ymm13",
		"vpunpckhqdq %xmm1, %xmm2, %xmm3",
		"vpunpckhqdq %xmm9, %xmm10, %xmm11",
		"vpunpckhqdq %xmm3, %xmm2, %xmm3",
		"vpunpckhqdq 16(%r8,%rdx,8), %xmm12, %xmm13",
		"vpunpckhqdq -24(%rbp), %ymm1, %ymm2",
		"vpunpckhqdq 8(%rip), %ymm12, %ymm13",
		"vaddpd %xmm9, %xmm10, %xmm11",
		"vsubpd -24(%rbp), %xmm12, %xmm13",
		"vmulpd 16(%r8,%rdx,8), %xmm1, %xmm0",
		"vdivpd %ymm3, %ymm4, %ymm5",
		"vandpd (%rax), %xmm1, %xmm0",
		"vorpd %xmm12, %xmm9, %xmm1",
		"vxorpd %xmm2, %xmm1, %xmm0",
		"vandnpd %xmm9, %xmm10, %xmm11",
		"vminpd -40(%rbp), %xmm12, %xmm13",
		"vmaxpd %ymm3, %ymm4, %ymm5",
		"vaddps %xmm9, %xmm10, %xmm11",
		"vsubps -24(%rbp), %xmm12, %xmm13",
		"vmulps 16(%r8,%rdx,8), %xmm1, %xmm0",
		"vdivps %ymm3, %ymm4, %ymm5",
		"vandps (%rax), %xmm1, %xmm0",
		"vorps %xmm12, %xmm9, %xmm1",
		"vxorps %xmm2, %xmm1, %xmm0",
		"vandnps %xmm9, %xmm10, %xmm11",
		"vminps -40(%rbp), %xmm12, %xmm13",
		"vmaxps %ymm3, %ymm4, %ymm5",
		"vfmadd213pd %xmm2, %xmm1, %xmm0",
		"vfmadd231sd %xmm2, %xmm1, %xmm0",
		"vfmadd231sd %xmm9, %xmm10, %xmm11",
		"vfmadd231sd %xmm15, %xmm3, %xmm8",
		"vfmadd231sd (%rax), %xmm1, %xmm0",
		"vfmadd231sd -24(%rbp), %xmm12, %xmm13",
		"vfmadd231ss %xmm2, %xmm1, %xmm0",
		"vfmadd231ss %xmm9, %xmm10, %xmm11",
		"vfmadd231ss -24(%rbp), %xmm12, %xmm13",
		"vfmadd213pd %xmm9, %xmm10, %xmm11",
		"vfmadd213pd (%rax), %xmm1, %xmm0",
		"vfmadd213pd 16(%r8,%rdx,8), %xmm12, %xmm13",
		"vfmadd213pd %ymm3, %ymm4, %ymm5",
		"vfmadd213ps %xmm2, %xmm1, %xmm0",
		"vfmadd213ps %xmm9, %xmm10, %xmm11",
		"vfmadd213ps (%r9), %xmm1, %xmm0",
		"vfmadd213ps %ymm12, %ymm11, %ymm10",
		"vfmadd213sd %xmm2, %xmm1, %xmm0",
		"vfmadd213ss %xmm2, %xmm1, %xmm0",
		"vfmadd213ss %xmm9, %xmm10, %xmm11",
		"vfmadd213ss -24(%rbp), %xmm12, %xmm13",
		"vfmadd213sd %xmm15, %xmm3, %xmm8",
		"vfmadd213sd -24(%rbp), %xmm12, %xmm13",
		"vfmadd231pd %xmm2, %xmm1, %xmm0",
		"vfmadd231pd %xmm9, %xmm10, %xmm11",
		"vfmadd231pd 16(%r8,%rdx,8), %xmm12, %xmm13",
		"vfmadd231pd %ymm3, %ymm4, %ymm5",
		"vfmadd231ps %xmm2, %xmm1, %xmm0",
		"vfmadd231ps %xmm15, %xmm3, %xmm8",
		"vfmadd231ps (%r9), %xmm1, %xmm0",
		"vfmadd231ps %ymm12, %ymm11, %ymm10",
	}
}

// scanSetFormCases are the forms of __fern_scan_set, the scan with a set that
// is not a constant.
func scanSetFormCases() []string {
	return []string{
		"cmovgq %r8, %r10",
		"cmpq %rsi, %r9",
		"cmpb $0, 8(%rdx,%r9)",
		"movzbq 3(%rax,%rcx), %r9",
		"movzbq 8(%rdx,%r10), %r9",
		"leaq -88(%rdx), %r11",
		"leaq (%r9,%rdx), %rcx",
		"movq %rsp, %rdi",
		"movq %rdi, %rsp",
		"subq $352, %rsp",
		"movb %r9b, 96(%r11,%r10)",
		"vmovdqu %ymm0, 320(%r11)",
		"vmovdqu 224(%r11), %ymm0",
		"vmovdqu 64(%r9), %ymm8",
		"vbroadcasti128 48(%r9), %ymm7",
		"vpcmpeqb %ymm9, %ymm0, %ymm0",
		"vpcmpeqb %ymm9, %ymm9, %ymm9",
		"vpand %ymm8, %ymm1, %ymm1",
		"vpor %ymm0, %ymm3, %ymm3",
		"vpslld $2, %ymm8, %ymm8",
		"vperm2i128 $1, %ymm3, %ymm3, %ymm0",
		"vpxor %ymm9, %ymm3, %ymm3",
	}
}

// chachaFormCases are the forms of the ChaCha20 kernel, __fern_chacha20_xor_into.
func chachaFormCases() []string {
	return []string{
		"vpshufb 0(%r10), %ymm12, %ymm12",
		"vpshufb 32(%r10), %ymm15, %ymm15",
		"vpaddd 64(%r10), %ymm0, %ymm0",
		"vpaddd 384(%rsp), %ymm13, %ymm13",
		"vpxor 480(%rsi), %ymm4, %ymm4",
		"vpxor %ymm0, %ymm0, %ymm0",
		"vmovq %rax, %xmm0",
		"vpbroadcastd %xmm0, %ymm0",
		"vpslld $12, %ymm4, %ymm10",
		"vpsrld $20, %ymm7, %ymm7",
		"vpsrld $25, %ymm5, %ymm5",
		"vmovdqu %ymm0, 1504(%rsp)",
		"vmovdqu 832(%rsp), %ymm8",
		"andq $-32, %rsp",
		"subq $1536, %rsp",
		"movq (%rsi,%rcx), %rax",
		"xorq 1024(%rsp,%rcx), %rax",
		"movq %rax, (%rsi,%rcx)",
		"movzbl 1024(%rsp,%rcx), %r9d",
		"movb %al, (%rsi,%rcx)",
		"leaq 8(%rcx), %rax",
		"movslq %r8d, %r8",
		"subl $1, %eax",
	}
}

// montFormCases are the forms of the Montgomery product kernel, __fern_mont_mul.
func montFormCases() []string {
	return []string{
		"mulxq (%rsi), %rax, %rbx",
		"mulxq (%r10), %r8, %r9",
		"mulxq (%rsi,%r13,8), %rax, %r8",
		"mulxq (%r10,%r13,8), %r8, %rdx",
		"addq (%r11,%r13,8), %rax",
		"addq (%r11), %rax",
		"adcq $0, %rbx",
		"adcq $0, %r9",
		"imulq -64(%rbp), %rdx",
		"movq %rax, -8(%r11,%r13,8)",
		"movq %rax, -8(%r11,%rcx,8)",
		"movq (%rdi,%r12,8), %r14",
		"movq %rax, (%r11,%r13,8)",
		"sbbq (%r10,%r13,8), %rax",
		"sbbq %rax, %rax",
		"sbbq %rdx, %rbx",
		"sbbq %r8, %r8",
		"leaq 1(%r13), %r13",
		"decq %r12",
		"notq %rax",
		"orq -56(%rbp), %rax",
		"addq $-1, %r8",
		"negq %r8",
		"movq $0, -56(%rbp)",
	}
}

// halfFormCases are the forms of the half-precision kernels, __fern_half_of and __fern_half_rows.
func halfFormCases() []string {
	return []string{
		"vcvtph2ps (%rsi,%rax), %ymm8", "vcvtph2ps 16(%r13,%rax), %ymm10", "vcvtph2ps %xmm10, %ymm7", "vcvtph2ps %xmm1, %xmm1",
		"vcvtph2ps %xmm12, %ymm13", "vcvtps2ph $0, %ymm0, (%rdi,%rcx,2)", "vcvtps2ph $0, %ymm10, %xmm10", "vcvtps2ph $0, %xmm0, %xmm0",
		"vcvtps2ph $4, %ymm1, %xmm9", "vfnmsub213ps %ymm3, %ymm8, %ymm10", "vfnmsub213ps %xmm9, %xmm1, %xmm2", "vfmadd213ps %ymm7, %ymm9, %ymm11",
		"vblendvps %ymm12, %ymm11, %ymm10, %ymm10", "vblendvps %xmm3, %xmm2, %xmm1, %xmm0", "vxorps %ymm15, %ymm10, %ymm10",
		"vpslld $31, %ymm11, %ymm12", "vperm2i128 $1, %ymm0, %ymm0, %ymm10", "vcmppd $1, %xmm4, %xmm5, %xmm4", "vcmppd $4, 16(%rax), %xmm9, %xmm1", "vcmpps $2, %xmm12, %xmm3, %xmm10", "vshufps $177, %xmm2, %xmm2, %xmm10", "vaddps %xmm10, %xmm4, %xmm4",
		"ldmxcsr -56(%rbp)", "stmxcsr -52(%rbp)", "divq %r12", "vpmovzxwd %xmm12, %ymm3", "vpmovsxbw (%rsi), %ymm11",
		// The forms of the kernel over blocks, __fern_block_rows.
		"vphaddd %ymm5, %ymm4, %ymm4", "vphaddd %xmm9, %xmm12, %xmm1", "vphaddd (%rsi), %ymm7, %ymm6", "vcvtdq2ps %xmm4, %xmm4",
		"vcvtdq2ps %ymm11, %ymm2", "vcvtdq2ps 8(%r10), %xmm9", "vcvtdq2ps (%rax), %ymm15", "vpmovsxbw 70(%r10), %ymm0", "vpmaddwd %ymm3, %ymm2, %ymm2",
		"vcvtph2ps %xmm9, %xmm9", "vfmadd231ps %xmm8, %xmm4, %xmm15", "vshufps $13, %xmm15, %xmm15, %xmm0",
		"vpinsrw $1, 34(%r10), %xmm8, %xmm8", "vpinsrw $3, 102(%rsi), %xmm9, %xmm9", "vpinsrw $7, (%rax,%r9,2), %xmm12, %xmm2",
		// The forms of the kernel over blocks of 4 bits, __fern_nibble_rows.
		"vpsrlw $4, %xmm0, %xmm2", "vperm2i128 $32, %ymm2, %ymm0, %ymm0", "vpand %ymm14, %ymm0, %ymm0", "vmovdqu 20(%r10), %xmm0", "vmovdqu 36(%rsi), %ymm1",
		"vpmaddubsw %ymm1, %ymm0, %ymm0", "vpmaddubsw %ymm1, %ymm13, %ymm1", "vpsubw %ymm1, %ymm0, %ymm0", "vpmaddwd %ymm12, %ymm0, %ymm5",
		"vpbroadcastb %xmm14, %ymm14", "vpbroadcastb %xmm13, %ymm13", "vpbroadcastw %xmm12, %ymm12", "vmovq %rax, %xmm12",
		// The forms of the kernel over BF16 numbers, __fern_bf16_rows.
		"vpmovzxwd (%r10,%rax), %ymm9", "vpmovzxwd (%rbx,%rax), %ymm9", "vpmovzxwd (%r15,%rax), %ymm9", "vpslld $16, %ymm9, %ymm9", "vfmadd231ps %ymm9, %ymm8, %ymm7",
		"vmovdqu (%rsi,%rax,2), %ymm8", "vshufps $78, %xmm3, %xmm3, %xmm10", "movss (%rsi,%rax,2), %xmm1", "vfmadd231ss %xmm2, %xmm1, %xmm0", "leaq (%rsi,%r9,2), %rsi",
		"shll $16, %ecx", "movzwl (%r10,%rax), %ecx", "leaq 8(%rdi,%r12,4), %rdi",
		// The forms of the kernels of the attention, __fern_attend_dots and __fern_attend_sums.
		"vmovdqu (%r8,%rcx,4), %ymm2", "vmovdqu 32(%r8,%rcx,4), %ymm3", "vmulps (%r10,%rcx,4), %ymm2, %ymm2", "vmulps 32(%r10,%rcx,4), %ymm3, %ymm3",
		"vmulps 224(%rdx), %ymm8, %ymm9", "vaddps %ymm9, %ymm7, %ymm7", "vaddps %ymm3, %ymm1, %ymm1", "vpbroadcastd (%rax), %ymm8",
		"vmovdqu %ymm7, 224(%rdi)", "vshufps $8, %xmm0, %xmm0, %xmm2", "vshufps $1, %xmm0, %xmm0, %xmm1", "vaddps %xmm1, %xmm2, %xmm0",
		"movss (%r8,%rcx,4), %xmm1", "mulss (%r10,%rcx,4), %xmm1", "mulss (%rdx), %xmm1", "addss %xmm1, %xmm0", "movss %xmm0, (%rdi)", "cmovbq %rax, %rbx",
	}
}

// scryptFormCases are the forms of the scrypt BlockMix kernel, __fern_scrypt_block_mix.
func scryptFormCases() []string {
	return []string{
		"vmovdqu 32(%r10), %xmm2",
		"vpxor 48(%r11), %xmm3, %xmm3",
		"vpxor 16(%rsi), %xmm1, %xmm1",
		"vpxor (%rdx), %xmm0, %xmm0",
		"vmovdqu %xmm0, %xmm4",
		"vmovdqu %xmm3, %xmm7",
		"vmovdqu %xmm3, 48(%r9)",
		"vmovdqu %xmm0, (%rdi)",
		"vpaddd %xmm3, %xmm0, %xmm8",
		"vpaddd %xmm7, %xmm3, %xmm3",
		"vpslld $7, %xmm8, %xmm9",
		"vpsrld $25, %xmm8, %xmm8",
		"vpxor %xmm9, %xmm1, %xmm1",
		"vpxor %xmm8, %xmm0, %xmm0",
		"pshufd $147, %xmm1, %xmm1",
		"pshufd $78, %xmm2, %xmm2",
		"pshufd $57, %xmm3, %xmm3",
		"leaq -64(%rsi,%rcx,2), %r10",
		"leaq -64(%rdx,%rcx,2), %r11",
		"leaq (%rax,%rsi,8), %rsi",
		"leaq (%rdi,%rcx), %r9",
		"leaq (%rcx,%r9), %rax",
		"cmpl $1, -8(%rdi)",
		"pushq -40(%rbp)",
		"movslq %r8d, %r8",
		"shlq $6, %rcx",
	}
}

// polyFormCases are the forms of the Poly1305 kernel, __fern_poly1305_blocks.
func polyFormCases() []string {
	return []string{
		"mulxq %rbx, %r9, %r10",
		"mulxq %r13, %rax, %rdx",
		"mulxq %r12, %r11, %rcx",
		"mulxq 8(%rsi), %r9, %r10",
		"mulxl %ecx, %eax, %r8d",
		"vpmuludq 32(%rdx), %ymm0, %ymm6",
		"vpmuludq 256(%rdx), %ymm4, %ymm11",
		"vpmuludq %ymm9, %ymm12, %ymm3",
		"vpaddq %ymm10, %ymm5, %ymm5",
		"vpaddq %ymm13, %ymm4, %ymm4",
		"vpaddq 64(%rsp), %ymm1, %ymm2",
		"vpunpckhqdq %ymm11, %ymm10, %ymm12",
		"vpunpcklqdq %ymm11, %ymm10, %ymm10",
		"vpsrlq $40, %ymm12, %ymm13",
		"vpsllq $12, %ymm12, %ymm12",
		"vmovdqu %ymm5, %ymm0",
		"vmovdqu %ymm9, %ymm4",
		"vmovdqu %ymm4, %ymm9",
		"vmovdqu %ymm9, %ymm12",
		"vmovdqu %xmm9, %xmm4",
		"vmovupd %ymm10, %ymm2",
		"adcq 8(%rsi), %r15",
		"adcq 744(%rsp), %r15",
		"addq 736(%rsp), %r14",
		"adcq $1, %r8",
		"imulq %r13, %rax",
		"imulq %rbx, %r8",
		"andq 64(%r10), %rbx",
		"leaq (%rax,%rax,4), %rcx",
		"negq %r9",
		"movb %al, 736(%rsp,%rcx)",
		"movq $0, 736(%rsp)",
	}
}

// chachaPolyFormCases are the forms of the fused kernels,
// __fern_chacha20_poly1305_seal_into and __fern_chacha20_poly1305_open_into.
func chachaPolyFormCases() []string {
	return []string{
		"mulxq 1600(%rsp), %r9, %rbx",
		"mulxq 1608(%rsp), %r11, %rcx",
		"mulxq 1616(%rsp), %rax, %rdx",
		"imulq 1616(%rsp), %rax",
		"imulq 1600(%rsp), %r8",
		"adcq %rdx, %rbx",
		"addq %rbx, %r11",
		"addq 32(%rdi), %r14",
		"adcq 40(%rdi), %r15",
		"adcq 1648(%rsp), %r15",
		"addq -112(%rbp), %r14",
		"adcq -32(%rbp), %r15",
		"addq %rax, -24(%rbp)",
		"orq -112(%rbp), %rax",
		"andq 264(%r10), %rax",
		"movq $10, %r12",
		"subq $1, %r12",
		"addq $48, %rdi",
		"subq %rdi, %r12",
		"addq %r12, %rdi",
		"cmpq %r12, %rcx",
		"cmpq %r13, %rax",
		"movslq %r9d, %r9",
		"cltq",
		"movzbl (%rdi,%rcx), %eax",
		"movb %al, 1640(%rsp,%rcx)",
		"movq $0, 1648(%rsp)",
		"xorq 1088(%rsp,%rcx), %rax",
		"movzbl 1088(%rsp,%rcx), %r9d",
		"subq $1664, %rsp",
		"vmovdqu %ymm0, 1632(%rsp)",
		"xorq %r14, %r14",
		"xorq 8(%rax), %r15",
		"orq %r15, %r14",
		"setnz %cl",
		"movq %r15, 8(%rax)",
		"movq -88(%rbp), %r15",
	}
}

func x86FormCases() []string {
	var cases []string
	cases = append(cases, aluFormCases()...)
	cases = append(cases, shiftFormCases()...)
	cases = append(cases, extendLeaFormCases()...)
	cases = append(cases, miscFormCases()...)
	cases = append(cases, vexFormCases()...)
	cases = append(cases, scanSetFormCases()...)
	cases = append(cases, chachaFormCases()...)
	cases = append(cases, polyFormCases()...)
	cases = append(cases, chachaPolyFormCases()...)
	cases = append(cases, montFormCases()...)
	cases = append(cases, scryptFormCases()...)
	return append(cases, halfFormCases()...)
}

func TestSelfHostX86FormsMatchGas(t *testing.T) {
	cases := x86FormCases()
	if len(cases) < 300 {
		t.Fatalf("the matrix produced only %d cases; it is meant to be a product of mnemonics, forms and widths", len(cases))
	}

	compareFormCases(t, cases)
}

func compareFormCases(t *testing.T, cases []string) {
	t.Helper()
	gas := gnuX86Oracle(t)
	gcc, runner := x86_64Tooling(t)
	bin := buildX86AsmBenchDriver(t, gcc)

	for i, want := range gas.assemble(t, cases) {
		c := cases[i]
		if want.rejected != "" {
			t.Errorf("%q: GNU as rejects it, so it cannot be the oracle for it: %s", c, want.rejected)
			continue
		}
		out := runX86BenchDriver(t, bin, runner, ".text\n_start:\n    "+c+"\n", "-bytes")
		if refused := asmRefusals(out); len(refused) > 0 {
			t.Errorf("%-34q the self-host assembler REFUSES it; GNU as emits % x", c, want.bytes)
			continue
		}
		var got []byte
		for _, ln := range strings.Split(out, "\n") {
			var idx, val int
			if _, e := fmt.Sscanf(ln, "byte %d %d", &idx, &val); e == nil {
				got = append(got, byte(val))
			}
		}
		if string(got) != string(want.bytes) {
			t.Errorf("%-34q self-host % x, GNU as % x", c, got, want.bytes)
		}
	}
}
