#!/usr/bin/env python3
"""Freeze SILK NLSF quantizer results from pinned libopus."""
import argparse
import hashlib
from pathlib import Path
import re
import subprocess
import tempfile
import urllib.request

ROOT = Path(__file__).resolve().parent.parent
REV = '22244de5a79bd1d6d623c32e72bf1954b56235be'
HASHES = {
    'lin2log.c': '75a642c6d99bfe79e2ddc924e9b96bdf3e0ef7359cfa2e28df4606ad4f86750f',
    'sort.c': 'adf6ce2c63bd04e092e43bece82fb52cd6dc281d2b6bbfdd24f95fd54c27fef1',
    'tables_NLSF_CB_NB_MB.c': '94e49118901f9f9e4f09c9c088f6eeb8936f200686517d791440c26c523463f5',
    'tables_NLSF_CB_WB.c': '58511404ed6a4f6a8f5b0051e9328df1b60a8c6d59928382438be2cddabc05d8',
    'NLSF_stabilize.c': '14c69720cd90614d8fdf1a0bb05a051598b00783370633323bafec8ff310e2ac',
    'NLSF_unpack.c': '049555e005febe8cedd19e72886f108835e4883e69013bf95050984de070faac',
    'NLSF_decode.c': '3d723c92896df39bf399e7758b119d641261048f5e199935e61cab287cf8b8e1',
    'NLSF_VQ.c': 'a918199e31254c639ee9f18ce24c4676c7bc9cc3a58fb1296cc416b8ee123e10',
    'NLSF_VQ_weights_laroia.c': '5b44c124016b70dd95b94dd66bdf70d4ce6db0fc5dd52420466720c1fcce8cec',
    'NLSF_del_dec_quant.c': '3d045d2d59317aa7bd7ea277936ddf34770588931065ac34f3400c14234a5509',
    'NLSF_encode.c': 'e0bb31a1fe04f30fa2f10a06ee31179293198702b2ddf9bb3bdbde449e119121',
}
# The definitions of define.h, structs.h, macros.h, Inlines.h and
# SigProc_FIX.h that the files use, for a target with fast 64-bit integers.
PRELUDE = r'''
#include <stdint.h>
#include <stdio.h>
#include <string.h>
typedef int8_t opus_int8; typedef uint8_t opus_uint8; typedef int16_t opus_int16; typedef uint16_t opus_uint16;
typedef int32_t opus_int32; typedef uint32_t opus_uint32; typedef int64_t opus_int64; typedef int opus_int;
#define OPUS_INLINE inline
#define silk_assert(x)
#define celt_assert(x)
#define VARDECL(type, var) type *var
#define ALLOC(var, size, type) type var##_buffer[size]; var = var##_buffer
#define SAVE_STACK
#define RESTORE_STACK
#define MAX_LPC_ORDER 16
#define NLSF_W_Q 2
#define NLSF_QUANT_MAX_AMPLITUDE 4
#define NLSF_QUANT_MAX_AMPLITUDE_EXT 10
#define NLSF_QUANT_LEVEL_ADJ 0.1
#define NLSF_QUANT_DEL_DEC_STATES_LOG2 2
#define NLSF_QUANT_DEL_DEC_STATES (1 << NLSF_QUANT_DEL_DEC_STATES_LOG2)
#define silk_int16_MAX 0x7FFF
#define silk_int16_MIN ((opus_int16)0x8000)
#define silk_int32_MAX 0x7FFFFFFF
#define silk_int32_MIN ((opus_int32)0x80000000)
#define SILK_FIX_CONST(C, Q) ((opus_int32)((C) * ((opus_int64)1 << (Q)) + 0.5))
#define silk_memcpy(d, s, n) memcpy((d), (s), (n))
#define silk_ADD16(a, b) ((a) + (b))
#define silk_SUB16(a, b) ((a) - (b))
#define silk_ADD32(a, b) ((a) + (b))
#define silk_SUB32(a, b) ((a) - (b))
#define silk_MUL(a, b) ((a) * (b))
#define silk_MLA(a, b, c) ((a) + (b) * (c))
#define silk_LSHIFT(a, s) ((a) << (s))
#define silk_LSHIFT32(a, s) ((opus_int32)(a) << (s))
#define silk_LSHIFT16(a, s) ((opus_int16)((opus_uint16)(a) << (s)))
#define silk_RSHIFT(a, s) ((a) >> (s))
#define silk_RSHIFT32(a, s) ((opus_int32)(a) >> (s))
#define silk_RSHIFT_ROUND(a, s) ((s) == 1 ? ((a) >> 1) + ((a) & 1) : (((a) >> ((s) - 1)) + 1) >> 1)
#define silk_ADD_LSHIFT32(a, b, s) silk_ADD32((a), silk_LSHIFT32((b), (s)))
#define silk_SUB_LSHIFT32(a, b, s) silk_SUB32((a), silk_LSHIFT32((b), (s)))
#define silk_SUB_RSHIFT32(a, b, s) silk_SUB32((a), silk_RSHIFT32((b), (s)))
#define silk_SMULBB(a, b) ((opus_int32)((opus_int16)(a)) * (opus_int32)((opus_int16)(b)))
#define silk_SMLABB(a, b, c) ((a) + ((opus_int32)((opus_int16)(b))) * (opus_int32)((opus_int16)(c)))
#define silk_SMULWB(a, b) ((opus_int32)(((a) * (opus_int64)((opus_int16)(b))) >> 16))
#define silk_SMLAWB(a, b, c) ((opus_int32)((a) + (((b) * (opus_int64)((opus_int16)(c))) >> 16)))
#define silk_SMMUL(a, b) ((opus_int32)(((opus_int64)(a) * (b)) >> 32))
#define silk_DIV32_16(a, b) ((opus_int32)((a) / (b)))
#define silk_abs(a) (((a) > 0) ? (a) : -(a))
#define silk_LIMIT(a, l1, l2) ((l1) > (l2) ? ((a) > (l1) ? (l1) : ((a) < (l2) ? (l2) : (a))) : ((a) > (l2) ? (l2) : ((a) < (l1) ? (l1) : (a))))
#define silk_LIMIT_32 silk_LIMIT
#define silk_SAT16(a) ((a) > silk_int16_MAX ? silk_int16_MAX : ((a) < silk_int16_MIN ? silk_int16_MIN : (a)))
#define silk_ADD_SAT16(a, b) (opus_int16)silk_SAT16(silk_ADD32((opus_int32)(a), (b)))
#define silk_LSHIFT_SAT32(a, s) (silk_LSHIFT32(silk_LIMIT((a), silk_RSHIFT32(silk_int32_MIN, (s)), silk_RSHIFT32(silk_int32_MAX, (s))), (s)))
static inline opus_int silk_min_int(opus_int a, opus_int b) { return a < b ? a : b; }
static inline opus_int silk_max_int(opus_int a, opus_int b) { return a > b ? a : b; }
static inline opus_int32 silk_CLZ32(opus_int32 in) { return in ? __builtin_clz((opus_uint32)in) : 32; }
static inline opus_int32 silk_ROR32(opus_int32 a32, opus_int rot) {
  opus_uint32 x = (opus_uint32)a32, r = (opus_uint32)rot, m = (opus_uint32)-rot;
  if (rot == 0) return a32;
  if (rot < 0) return (opus_int32)((x << m) | (x >> (32 - m)));
  return (opus_int32)((x << (32 - r)) | (x >> r));
}
static inline void silk_CLZ_FRAC(opus_int32 in, opus_int32 *lz, opus_int32 *frac_Q7) {
  opus_int32 lzeros = silk_CLZ32(in);
  *lz = lzeros;
  *frac_Q7 = silk_ROR32(in, 24 - lzeros) & 0x7f;
}
static inline opus_int32 silk_DIV32_varQ(const opus_int32 a32, const opus_int32 b32, const opus_int Qres) {
  opus_int a_headrm = silk_CLZ32(silk_abs(a32)) - 1;
  opus_int32 a32_nrm = silk_LSHIFT(a32, a_headrm);
  opus_int b_headrm = silk_CLZ32(silk_abs(b32)) - 1;
  opus_int32 b32_nrm = silk_LSHIFT(b32, b_headrm);
  opus_int32 b32_inv = silk_DIV32_16(silk_int32_MAX >> 2, silk_RSHIFT(b32_nrm, 16));
  opus_int32 result = silk_SMULWB(a32_nrm, b32_inv);
  a32_nrm = (opus_int32)((opus_uint32)a32_nrm - ((opus_uint32)silk_SMMUL(b32_nrm, result) << 3));
  result = silk_SMLAWB(result, a32_nrm, b32_inv);
  opus_int lshift = 29 + a_headrm - b_headrm - Qres;
  if (lshift < 0) return silk_LSHIFT_SAT32(result, -lshift);
  return lshift < 32 ? silk_RSHIFT(result, lshift) : 0;
}
typedef struct {
  const opus_int16 nVectors;
  const opus_int16 order;
  const opus_int16 quantStepSize_Q16;
  const opus_int16 invQuantStepSize_Q6;
  const opus_uint8 *CB1_NLSF_Q8;
  const opus_int16 *CB1_Wght_Q9;
  const opus_uint8 *CB1_iCDF;
  const opus_uint8 *pred_Q8;
  const opus_uint8 *ec_sel;
  const opus_uint8 *ec_iCDF;
  const opus_uint8 *ec_Rates_Q5;
  const opus_int16 *deltaMin_Q15;
} silk_NLSF_CB_struct;
'''
DRIVER = r'''
static uint64_t state = 0x2545F4914F6CDD1Dull;
static opus_int32 next(void) { state ^= state << 13; state ^= state >> 7; state ^= state << 17; return (opus_int32)(state >> 33); }
static int below(int n) { return next() % n; }
static void sort(opus_int16 *v, int n) {
  for (int i = 1; i < n; i++) {
    opus_int16 x = v[i];
    int j = i - 1;
    for (; j >= 0 && v[j] > x; j--) v[j + 1] = v[j];
    v[j + 1] = x;
  }
}
int main(void) {
  static const int survivors[] = {2, 4, 8, 16};
  printf("// Generated by scripts/gen-silk-nlsf-quant-vectors.py.\n");
  printf("// libopus %s, BSD-3-Clause.\n\n", REV);
  printf("// Each case: the order, the signal type from 0 to 2, the survivors, the\n");
  printf("// rate weight in Q20, the NLSFs in Q15, their Laroia weights in Q2, the\n");
  printf("// weights that the quantizer uses, the stage-one index, the stage-two\n");
  printf("// indices, the quantized NLSFs and the rate-distortion value in Q25.\n");
  printf("pub const CASES: i32[] = [\n");
  for (int c = 0; c < 96; c++) {
    const silk_NLSF_CB_struct *cb = (c & 1) ? &silk_NLSF_CB_NB_MB : &silk_NLSF_CB_WB;
    int d = cb->order;
    opus_int16 nlsf[MAX_LPC_ORDER], weights[MAX_LPC_ORDER], used[MAX_LPC_ORDER];
    if (c < 40) {
      /* Sorted uniform values. */
      for (int i = 0; i < d; i++) nlsf[i] = 1 + below(32766);
      sort(nlsf, d);
    } else if (c < 72) {
      /* A stage-one vector with noise, so that the residuals are small. */
      int k = below(cb->nVectors), spread = c < 56 ? 64 : 600;
      for (int i = 0; i < d; i++) nlsf[i] = (opus_int16)((cb->CB1_NLSF_Q8[k * d + i] << 7) + below(2 * spread + 1) - spread);
      sort(nlsf, d);
    } else if (c < 84) {
      /* Values that are out of order or too close, which stabilization repairs. */
      for (int i = 0; i < d; i++) nlsf[i] = (opus_int16)below(32768);
      if (c & 2) { for (int i = 1; i < d; i += 2) nlsf[i] = nlsf[i - 1]; }
    } else {
      /* Values at the ends of the range. */
      for (int i = 0; i < d; i++) nlsf[i] = (opus_int16)((c & 2) ? 32767 - below(64) * (d - i) : below(64) * (i + 1));
    }
    silk_NLSF_VQ_weights_laroia(weights, nlsf, d);
    for (int i = 0; i < d; i++) used[i] = (c % 8 == 7) ? (opus_int16)(1 + below(32767)) : weights[i];
    int signal = below(3);
    int count = c < 88 ? survivors[below(4)] : (c & 2 ? 1 : cb->nVectors);
    int mu = c < 88 ? 1000 + below(6000) : (c & 4 ? 0 : 32767);
    printf("  %d, %d, %d, %d,", d, signal, count, mu);
    for (int i = 0; i < d; i++) printf(" %d,", nlsf[i]);
    for (int i = 0; i < d; i++) printf(" %d,", weights[i]);
    for (int i = 0; i < d; i++) printf(" %d,", used[i]);
    opus_int8 indices[MAX_LPC_ORDER + 1];
    opus_int32 rd = silk_NLSF_encode(indices, nlsf, cb, used, mu, count, signal);
    for (int i = 0; i <= d; i++) printf(" %d,", indices[i]);
    for (int i = 0; i < d; i++) printf(" %d,", nlsf[i]);
    printf(" %d,\n", rd);
  }
  printf("];\n");
  return 0;
}
'''


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--source-dir', type=Path)
    parser.add_argument('--output', type=Path, default=ROOT/'tests/stdlib/opus_silk_nlsf_quant_vectors.fern')
    parser.add_argument('--fern', type=Path, default=ROOT/'bin/fern-selfhost',
                        help='Fern compiler used to format the frozen vectors')
    args = parser.parse_args()
    sources = []
    for file in HASHES:
        data = (args.source_dir/file).read_bytes() if args.source_dir else urllib.request.urlopen(
            f'https://raw.githubusercontent.com/xiph/opus/{REV}/silk/{file}', timeout=30).read()
        if hashlib.sha256(data).hexdigest() != HASHES[file]:
            raise ValueError('source hash mismatch: '+file)
        text = re.sub(r'(?ms)^#ifdef HAVE_CONFIG_H.*?#endif\s*', '', data.decode())
        sources.append(re.sub(r'(?m)^#include\s*"[^"]*"\s*$', '', text))
    with tempfile.TemporaryDirectory() as directory:
        path = Path(directory)
        (path/'main.c').write_text(PRELUDE+'\n'.join(sources)+f'#define REV "{REV}"\n'+DRIVER)
        subprocess.run(['cc', '-O1', '-Wall', '-Wno-unused-function', '-o', str(path/'main'), str(path/'main.c')], check=True)
        args.output.write_bytes(subprocess.check_output([str(path/'main')]))
    subprocess.run([str(args.fern), '-fmt', '-w', str(args.output)], check=True)


if __name__ == '__main__':
    main()
