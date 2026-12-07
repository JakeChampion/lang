package e2ecompiler

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

type ctGateCase struct {
	name    string
	src     string
	flagged bool
}

var ctGateCases = []ctGateCase{
	{"secret-branch", `@noinline function zero(): i32 { return 0; }
function main(): i32 {
  let k: u8[] = __alloc_u8(16);
  k = k.with(0, 7 as u8);
  __ct_secret(k);
  if (k[0] == 7 as u8) {
    return zero();
  }
  return 1;
}
`, true},
	{"secret-index", `function main(): i32 {
  let k: u8[] = __alloc_u8(4);
  k = k.with(0, 2 as u8);
  __ct_secret(k);
  let table: i32[] = [10, 20, 30, 40];
  return table[k[0] as i32] - 30;
}
`, true},
	{"branch-free-then-public", `function main(): i32 {
  let k: u8[] = __alloc_u8(16);
  k = k.with(0, 7 as u8).with(1, 9 as u8);
  __ct_secret(k);
  let out: u8[] = __alloc_u8(1);
  out = out.with(0, k[0] ^ k[1]);
  __ct_public(out);
  if (out[0] == 14 as u8) {
    return 0;
  }
  return 1;
}
`, false},
	{"string-view-secret", `@noinline function zero(): i32 { return 0; }
function main(): i32 {
  let s: string = "pass" + "word";
  let v: [u8] = s.as_bytes();
  __ct_secret(v);
  if (v[4] == 119 as u8) {
    return zero();
  }
  return 1;
}
`, true},
	{"string-view-public", `function main(): i32 {
  let s: string = "pass" + "word";
  let v: [u8] = s.as_bytes();
  __ct_secret(v);
  __ct_public(v);
  if (v[4] == 119 as u8) {
    return 0;
  }
  return 1;
}
`, false},
	{"chacha20poly1305", `import "std/crypto/chacha20poly1305";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    b = b.with(i, ((i * 7 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function same(a: u8[], b: u8[]): boolean {
  if (a.len() != b.len()) {
    return false;
  }
  let i: i32 = 0;
  while (i < a.len()) {
    if (a[i] != b[i]) {
      return false;
    }
    i = i + 1;
  }
  return true;
}

function main(): i32 {
  let key: u8[] = filled(32, 1);
  let nonce: u8[] = filled(12, 2);
  let plaintext: u8[] = filled(1000, 3);
  let aad: u8[] = filled(17, 4);
  __ct_secret(key);
  __ct_secret(plaintext);
  let Ok(k) = chacha20poly1305.key(key) else {
    return 7;
  };
  let Ok(stream) = k.chacha20_xor(nonce, 1, plaintext) else {
    return 8;
  };
  __ct_public(stream);
  let Ok(mac) = chacha20poly1305.poly1305(key, plaintext) else {
    return 9;
  };
  __ct_public(mac);
  match (k.seal(nonce, plaintext, aad)) {
    Ok(sealed) => {
      __ct_public(sealed);
      match (k.open(nonce, sealed, aad)) {
        Ok(opened) => {
          __ct_public(opened);
          __ct_public(plaintext);
          if (!same(opened, plaintext)) {
            return 2;
          }
        },
        Err(e) => {
          return 3;
        }
      }
      let forged: u8[] = sealed.with(0, sealed[0] ^ 1 as u8);
      match (k.open(nonce, forged, aad)) {
        Ok(opened) => {
          return 4;
        },
        Err(e) => {
          return 0;
        }
      }
    },
    Err(e) => {
      return 5;
    }
  }
  return 6;
}
`, false},
	{"aes_gcm", `import "std/crypto/aes_gcm";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    b = b.with(i, ((i * 7 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function same(a: u8[], b: u8[]): boolean {
  if (a.len() != b.len()) {
    return false;
  }
  let i: i32 = 0;
  while (i < a.len()) {
    if (a[i] != b[i]) {
      return false;
    }
    i = i + 1;
  }
  return true;
}

function round_trip(klen: i32): i32 {
  let key: u8[] = filled(klen, 1);
  let nonce: u8[] = filled(12, 2);
  let plaintext: u8[] = filled(200, 3);
  let aad: u8[] = filled(17, 4);
  __ct_secret(key);
  __ct_secret(plaintext);
  let Ok(k) = aes_gcm.key(key) else {
    return 7;
  };
  match (k.seal(nonce, plaintext, aad)) {
    Ok(sealed) => {
      __ct_public(sealed);
      match (k.open(nonce, sealed, aad)) {
        Ok(opened) => {
          __ct_public(opened);
          __ct_public(plaintext);
          if (!same(opened, plaintext)) {
            return 2;
          }
        },
        Err(e) => {
          return 3;
        }
      }
      let forged: u8[] = sealed.with(0, sealed[0] ^ 1 as u8);
      match (k.open(nonce, forged, aad)) {
        Ok(opened) => {
          return 4;
        },
        Err(e) => {
          return 0;
        }
      }
    },
    Err(e) => {
      return 5;
    }
  }
  return 6;
}

function main(): i32 {
  let r: i32 = round_trip(16);
  if (r != 0) {
    return r;
  }
  return round_trip(32);
}
`, false},
	{"x25519", `import "std/crypto/x25519";

function filled(seed: i32): u8[] {
  let b: u8[] = __alloc_u8(32);
  let i: i32 = 0;
  while (i < 32) {
    b = b.with(i, ((i * 13 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function main(): i32 {
  let a: u8[] = filled(5);
  let b: u8[] = filled(9);
  __ct_secret(a);
  __ct_secret(b);
  match (x25519.public_key(a)) {
    Ok(pa) => {
      __ct_public(pa);
      match (x25519.public_key(b)) {
        Ok(pb) => {
          __ct_public(pb);
          match (x25519.x25519(a, pb)) {
            Ok(sa) => {
              match (x25519.x25519(b, pa)) {
                Ok(sb) => {
                  __ct_public(sa);
                  __ct_public(sb);
                  let i: i32 = 0;
                  while (i < 32) {
                    if (sa[i] != sb[i]) {
                      return 1;
                    }
                    i = i + 1;
                  }
                  return 0;
                },
                Err(e) => {
                  return 2;
                }
              }
            },
            Err(e) => {
              return 3;
            }
          }
        },
        Err(e) => {
          return 4;
        }
      }
    },
    Err(e) => {
      return 5;
    }
  }
  return 6;
}
`, false},
	{"mlkem768", `import "std/crypto/mlkem768";

function filled(seed: i32): u8[] {
  let b: u8[] = __alloc_u8(32);
  let i: i32 = 0;
  while (i < 32) {
    b = b.with(i, ((i * 29 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function same(a: u8[], b: u8[]): boolean {
  let i: i32 = 0;
  while (i < 32) {
    if (a[i] != b[i]) {
      return false;
    }
    i = i + 1;
  }
  return true;
}

function main(): i32 {
  let d: u8[] = filled(3);
  let z: u8[] = filled(7);
  let m: u8[] = filled(11);
  __ct_secret(d);
  __ct_secret(z);
  __ct_secret(m);
  match (mlkem768.keygen_derand(d, z)) {
    Ok(k) => {
      __ct_public(k.encapsulation_key);
      match (mlkem768.encaps_derand(k.encapsulation_key, m)) {
        Ok(s) => {
          __ct_public(s.ciphertext);
          match (mlkem768.decaps(k.decapsulation_key, s.ciphertext)) {
            Ok(got) => {
              let bad: u8[] = s.ciphertext.with(0, s.ciphertext[0] ^ 1);
              match (mlkem768.decaps(k.decapsulation_key, bad)) {
                Ok(rejected) => {
                  __ct_public(s.shared_secret);
                  __ct_public(got);
                  __ct_public(rejected);
                  if (!same(got, s.shared_secret) || same(rejected, got)) {
                    return 1;
                  }
                  return 0;
                },
                Err(e) => {
                  return 2;
                }
              }
            },
            Err(e) => {
              return 3;
            }
          }
        },
        Err(e) => {
          return 4;
        }
      }
    },
    Err(e) => {
      return 5;
    }
  }
  return 6;
}
`, false},
	{"mldsa", `import "std/crypto/mldsa";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    b = b.with(i, ((i * 29 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function main(): i32 {
  let seed: u8[] = filled(32, 3);
  let rnd: u8[] = filled(32, 5);
  let message: u8[] = filled(40, 9);
  __ct_secret(seed);
  __ct_secret(rnd);
  let Ok(k) = mldsa.keygen_derand(seed) else { return 1; };
  __ct_public(k.public_key);
  let Ok(hedged) = mldsa.sign_derand(k.private_key, message, [], rnd) else { return 2; };
  let Ok(fixed) = mldsa.sign_deterministic(k.private_key, message, []) else { return 3; };
  if (!mldsa.verify(k.public_key, message, [], hedged)) {
    return 4;
  }
  if (!mldsa.verify(k.public_key, message, [], fixed)) {
    return 5;
  }
  return 0;
}
`, false},
	{"hpke", `import "std/crypto/hpke";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    b = b.with(i, ((i * 29 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function main(): i32 {
  let seed: u8[] = filled(32, 3);
  let randomness: u8[] = filled(64, 5);
  let message: u8[] = filled(16, 9);
  __ct_secret(seed);
  __ct_secret(randomness);
  __ct_secret(message);
  let Ok(k) = hpke.mlkem768x25519_key(seed) else { return 1; };
  let Ok(s) = hpke.setup_sender_derand(k.public_key, [], randomness) else { return 2; };
  let hpke.Sender { enc, context } = s;
  __ct_public(enc);
  let Ok((sealed, _)) = context.seal([], message) else { return 8; };
  __ct_public(sealed);
  let Ok(c) = hpke.setup_recipient(k, enc, []) else { return 3; };
  let Ok(opened) = c.open([], sealed) else { return 4; };
  let bad: u8[] = enc.with(0, enc[0] ^ 1);
  let Ok(r) = hpke.setup_recipient(k, bad, []) else { return 5; };
  match (r.open([], sealed)) {
    Ok(_) => { return 6; },
    Err(_) => {}
  }
  __ct_public(opened.0);
  if (opened.0[15] != filled(16, 9)[15]) {
    return 7;
  }
  return 0;
}
`, false},
	{"tls_keyshare", `import "std/tls/keyshare";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    b = b.with(i, ((i * 29 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function same(a: u8[], b: u8[]): boolean {
  if (a.len() != b.len()) {
    return false;
  }
  let i: i32 = 0;
  while (i < a.len()) {
    if (a[i] != b[i]) {
      return false;
    }
    i = i + 1;
  }
  return true;
}

function main(): i32 {
  let ce: u8[] = filled(96, 3);
  let se: u8[] = filled(64, 7);
  __ct_secret(ce);
  __ct_secret(se);
  match (keyshare.client_share(keyshare.X25519MlKem768, ce)) {
    Ok(c) => {
      __ct_public(c.public);
      match (keyshare.server_share(keyshare.X25519MlKem768, c.public, se)) {
        Ok(s) => {
          __ct_public(s.public);
          match (c.shared_secret(s.public)) {
            Ok(got) => {
              __ct_public(got);
              __ct_public(s.shared_secret);
              if (!same(got, s.shared_secret)) {
                return 1;
              }
              return 0;
            },
            Err(e) => {
              return 2;
            }
          }
        },
        Err(e) => {
          return 3;
        }
      }
    },
    Err(e) => {
      return 4;
    }
  }
  return 5;
}
`, false},
	{"ed25519", `import "std/crypto/ed25519";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    b = b.with(i, ((i * 13 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function main(): i32 {
  let seed: u8[] = filled(32, 5);
  let msg: u8[] = filled(50, 9);
  __ct_secret(seed);
  match (ed25519.private_key(seed)) {
    Ok(k) => {
      let point: u8[] = k.public_point();
      __ct_public(point);
      let sig: u8[] = k.sign(msg);
      __ct_public(sig);
      match (ed25519.public_key(point)) {
        Ok(public) => {
          if (!public.verify(msg, sig)) {
            return 1;
          }
          if (public.verify(msg, sig.with(40, sig[40] ^ 1 as u8))) {
            return 2;
          }
          return 0;
        },
        Err(e) => {
          return 3;
        }
      }
    },
    Err(e) => {
      return 4;
    }
  }
  return 5;
}
`, false},
	{"ecdsa", `import "std/crypto/ecdsa";
import "std/crypto/sha2";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  let i: i32 = 0;
  while (i < n) {
    b = b.with(i, ((i * 13 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function signs(curve: ecdsa.Curve, h: sha2.Hash, size: i32): i32 {
  let d: u8[] = filled(size, 5);
  let msg: u8[] = filled(50, 9);
  __ct_secret(d);
  match (ecdsa.private_key(curve, d)) {
    Ok(k) => {
      let point: u8[] = k.public_point();
      __ct_public(point);
      match (k.sign(h, msg)) {
        Ok(sig) => {
          match (ecdsa.public_key(curve, point)) {
            Ok(public) => {
              if (!public.verify(h, msg, sig)) {
                return 1;
              }
              return 0;
            },
            Err(e) => {
              return 2;
            }
          }
        },
        Err(e) => {
          return 3;
        }
      }
    },
    Err(e) => {
      return 4;
    }
  }
  return 5;
}

function main(): i32 {
  return signs(ecdsa.P256, sha2.Sha256, 32) + 10 * signs(ecdsa.P384, sha2.Sha384, 48);
}
`, false},
	{"p256-ecdh", `import "std/crypto/ecdsa";

function filled(seed: i32): u8[] {
  let b: u8[] = __alloc_u8(32);
  let i: i32 = 0;
  while (i < 32) {
    b = b.with(i, ((i * 13 + seed) & 255) as u8);
    i = i + 1;
  }
  return b;
}

function agreed(ka: ecdsa.PrivateKey, kb: ecdsa.PrivateKey): i32 {
  let pa: u8[] = ka.public_point();
  let pb: u8[] = kb.public_point();
  __ct_public(pa);
  __ct_public(pb);
  match (ka.ecdh(pb)) {
    Ok(sa) => {
      match (kb.ecdh(pa)) {
        Ok(sb) => {
          __ct_public(sa);
          __ct_public(sb);
          let i: i32 = 0;
          while (i < 32) {
            if (sa[i] != sb[i]) {
              return 1;
            }
            i = i + 1;
          }
          return 0;
        },
        Err(e) => {
          return 2;
        }
      }
    },
    Err(e) => {
      return 3;
    }
  }
  return 4;
}

function main(): i32 {
  let a: u8[] = filled(5);
  let b: u8[] = filled(9);
  __ct_secret(a);
  __ct_secret(b);
  match (ecdsa.private_key(ecdsa.P256, a)) {
    Ok(ka) => {
      match (ecdsa.private_key(ecdsa.P256, b)) {
        Ok(kb) => {
          return agreed(ka, kb);
        },
        Err(e) => {
          return 5;
        }
      }
    },
    Err(e) => {
      return 6;
    }
  }
  return 7;
}
`, false},
	// RFC 4226 takes the window of the code at an offset that comes from the MAC.
	{"rsa-oaep", `import "std/crypto/rsa";
import "std/crypto/sha2";
import "std/hex";
import "std/result";

const N: string = "e2488e82714208faa22e7ea0aa5820729683d776f05a7cb49467212db0c884b5825f36d9e059e817e069f5a3f91d06616d9b7c822ded1f082127fc65df3e0b0919e86e65f9a51a5ba4308de9dca40fcc020662e03318f07da851cc6c46883a2a12213b94d2985e7c2afd0a2f4cd278ccfc193f61edc4154e49bc8e7e6383af95";
const D: string = "5a8d528a1caca24f39eb853ce22e15fe0501898dcd2d48ce32bcfa6800609dcaccfb31460b23af5f2eacf861bfe4bf92e97bd95d76e7770d97c71a97e1b8404d89570caa96af17a21837c4aecf99f20e77abb4e3c37997d3612eee3fac3b5cf5ef96aa6d342b5479eb98303d7f3d0ce0b18e6ea97be06e997f4df94d8ac21b59";
const P: string = "f8971e7f101426799d5e58e6862393527ceba7a7a868039a787c9d486a262f3c25166257f2ccd2cb0edb162fbcb645f5ee9547b835f3454b21fef28dc8474f83";
const Q: string = "e9073947614330e625ba0c7f7aba7dc257897546ca2a57e1a27c6b9d8066df669bff867b9333e3421088febd21f04f8571acce7d9777afeaf7b85f03b7eb0107";
const QINV: string = "430a5e2268f2ce9f3dd5d4ebcbf990230c4f896a6d9015e3e21f0daba885855321d4076e3f3e715e977ad8e39f49df1868dfc9766e8534973ad0baaf0e8ad31e";
const C: string = "d6bb2b1652bddb62c747eac83d143e608b753730a4936da9ffe6594ffeb3e4e6283f7ea6d7f10a1d89cc0bdf4927f7af3ee9736fa035cf91f80797cebf3c7acacff97ced06501795c07d669d0f4f995d42a55f9cc5d5d8b00a0291be75204cc074d81386dada61f40d744f5e65ea7d2ef9de3dc9e6e1d85c830991a4967ce423";

function bytes(h: string): u8[] {
  return hex.decode(h).unwrap_or([]);
}

function secret(h: string): u8[] {
  let b = bytes((h));
  __ct_secret(b);
  return b;
}

// 0 when the key decrypts C to 16 bytes that start 00 01 02, else a code.
function decrypts(qinv: [u8], c: [u8]): i32 {
  let n = bytes((N));
  let e = bytes(("010001"));
  let Ok(k) = rsa.private_key(n, e, secret(D), secret(P), secret(Q), qinv) else {
    return 1;
  };
  let Ok(m) = k.decrypt_oaep(sha2.Hash.Sha256, c, "age-encryption.org/v1/ssh-rsa".as_bytes()) else {
    return 2;
  };
  __ct_public(m);
  if (m.len() != 16 || m[1] != 1 as u8 || m[2] != 2 as u8) {
    return 3;
  }
  return 0;
}

function main(): i32 {
  let c = bytes((C));
  let with_file = decrypts(secret(QINV), c);
  if (with_file != 0) {
    return with_file;
  }
  let computed = decrypts([], c);
  if (computed != 0) {
    return 10 + computed;
  }
  let wrong = decrypts(secret(P), c);
  if (wrong != 0) {
    return 20 + wrong;
  }
  if (decrypts(secret(QINV), c.with(0, c[0] ^ 1 as u8)) != 2) {
    return 30;
  }
  let n = bytes((N));
  let e = bytes(("010001"));
  match (rsa.private_key(n, e, secret(P), secret(P), secret(Q), [])) {
    Ok(_) => { return 40; },
    Err(_) => {},
  }
  match (rsa.private_key(n, e, secret(D), secret(Q), secret(Q), [])) {
    Ok(_) => { return 41; },
    Err(_) => {},
  }
  let Ok(k) = rsa.private_key(n, e, secret(D), secret(P), secret(Q), secret(QINV)) else {
    return 42;
  };
  let Ok(sig) = k.sign_pkcs1v15(sha2.Hash.Sha256, "abc".as_bytes()) else {
    return 43;
  };
  __ct_public(sig);
  if (!k.public_key().verify_pkcs1v15(sha2.Hash.Sha256, "abc".as_bytes(), sig)) {
    return 44;
  }
  return 0;
}
`, false},
	{"consteq", `import "std/crypto";

function main(): i32 {
  let a = [1u8, 2u8, 3u8, 4u8];
  let b = [1u8, 2u8, 3u8, 4u8];
  let c = [9u8, 2u8, 3u8, 4u8];
  __ct_secret(a);
  __ct_secret(b);
  __ct_secret(c);
  let verdicts = [if (crypto.consteq(a, b)) { 1u8 } else { 0u8 }, if (crypto.consteq(a, c)) { 1u8 } else { 0u8 }];
  __ct_public(verdicts);
  if (verdicts[0] != 1u8 || verdicts[1] != 0u8) { return 1; }
  return 0;
}
`, false},
	{"pbkdf2", `import "std/crypto";
import "std/hex";

function main(): i32 {
  let secret = [1u8, 2u8, 3u8, 4u8];
  __ct_secret(secret);
  let Ok(out) = crypto.pbkdf2_sha256(secret, "salt".as_bytes(), 2, 40) else { return 1; };
  __ct_public(out);
  if (hex.encode(out) != "5967ce026df98cfd9b8d2bd3753398501cbbf643626a9cbf9dd55d87750a5b692297bcb14c7dd205") { return 1; }
  return 0;
}
`, false},
	{"hkdf", `import "std/crypto";
import "std/hex";

function main(): i32 {
  let secret = [1u8, 2u8, 3u8, 4u8];
  __ct_secret(secret);
  let Ok(a) = crypto.hkdf_sha256("salt".as_bytes(), secret, "info".as_bytes(), 56) else { return 1; };
  let Ok(b) = crypto.hkdf_sha384("salt".as_bytes(), secret, "info".as_bytes(), 56) else { return 1; };
  __ct_public(a);
  if (hex.encode(a) != "9359a1ebf38c25ebceddfd1184c2ad46a434ec2d71c0fb5e1eed9070b0eae5a5f0d40d3c670931f1fff952d68959cd56bf1394afe0254d4f") { return 1; }
  __ct_public(b);
  if (hex.encode(b) != "f0bf686e22d7330b135c6cc1615b72061fbe49a0744925a93dda20304525e8123770a7f4bc95b184109f3719339dcd4dc9dba464a823e996") { return 1; }
  return 0;
}
`, false},
	{"scrypt", `import "std/crypto/scrypt";
import "std/hex";

function main(): i32 {
  let secret = [1u8, 2u8, 3u8, 4u8];
  __ct_secret(secret);
  let Ok(out) = scrypt.key(secret, "salt".as_bytes(), 16, 1, 1, 32) else { return 2; };
  __ct_public(out);
  if (hex.encode(out) != "79637f4217892e213de7567fafdefe379a184234e03cf4b96360fa9cb87fd33e") { return 1; }
  return 0;
}
`, false},
	{"xchacha20poly1305", `import "std/crypto/chacha20poly1305";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  for i in 0..n {
    b = b.with(i, (i * 31 + seed) as u8);
  }
  return b;
}

function main(): i32 {
  let key = filled(32, 7);
  let plain = filled(100, 3);
  __ct_secret(key);
  __ct_secret(plain);
  let Ok(k) = chacha20poly1305.key(key) else { return 2; };
  let nonce = filled(24, 9);
  let Ok(sealed) = k.seal_xchacha(nonce, plain, filled(5, 1)) else { return 3; };
  __ct_public(sealed);
  let Ok(opened) = k.open_xchacha(nonce, sealed, filled(5, 1)) else { return 4; };
  let bad = sealed.with(0, sealed[0] ^ 1u8);
  if let Ok(_) = k.open_xchacha(nonce, bad, filled(5, 1)) { return 5; }
  __ct_public(opened);
  if (opened.len() != 100 || opened[99] != filled(100, 3)[99]) { return 1; }
  return 0;
}
`, false},
	{"sha256", `import "std/crypto";

function filled(n: i32, seed: i32): u8[] {
  let b: u8[] = __alloc_u8(n);
  for i in 0..n {
    b = b.with(i, (i * 13 + seed) as u8);
  }
  return b;
}

function main(): i32 {
  let msg = filled(200, 5);
  let long_key = filled(100, 11);
  __ct_secret(msg);
  __ct_secret(long_key);
  let digest = crypto.sha256(msg);
  let streamed = crypto.sha256_new().update(msg[0:70]).update(msg[70:200]).finish();
  let mac = crypto.hmac_sha256(long_key, msg);
  let lanes = crypto.sha256_new().x8().blocks(filled(512, 1));
  __ct_public(digest);
  __ct_public(streamed);
  __ct_public(mac);
  if (digest.len() != 32 || mac.len() != 32 || digest[0] != streamed[0] || lanes.word(0, 0) == 0u32 && lanes.word(1, 0) == 0u32) { return 1; }
  return 0;
}
`, false},
	{"argon2id", `import "std/crypto/argon2id";

function main(): i32 {
  let password: u8[] = __alloc_u8(21);
  for i in 0..21 {
    password = password.with(i, (i * 17 + 3) as u8);
  }
  __ct_secret(password);
  let p = argon2id.Params { ...argon2id.defaults(), memory_kib: 32, passes: 2, lanes: 1 };
  let Ok(tag) = argon2id.key(password, "somesalt".as_bytes(), p) else { return 2; };
  __ct_public(tag);
  if (tag.len() != 32) { return 1; }
  return 0;
}
`, false},
	{"hotp", `import "std/crypto";

function main(): i32 {
  let key: u8[] = __alloc_u8(20);
  let i: i32 = 0;
  while (i < 20) {
    key = key.with(i, (i * 9 + 1) as u8);
    i = i + 1;
  }
  __ct_secret(key);
  let code: i32 = crypto.hotp_sha256(key, 1, 8);
  let out: u8[] = __alloc_u8(4);
  out = out.with(0, (code & 255) as u8).with(1, (code >> 8 & 255) as u8).with(2, (code >> 16 & 255) as u8).with(3, (code >> 24 & 255) as u8);
  __ct_public(out);
  if (out[0] == 0 as u8 && out[1] == 0 as u8 && out[2] == 0 as u8 && out[3] == 0 as u8) {
    return 1;
  }
  return 0;
}
`, false},
}

const ctUninitialised = "depends on uninitialised value"

func ctCompile(t *testing.T, runner []string, cli, stdlib, target string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	bins := map[string]string{}
	for _, c := range ctGateCases {
		src := filepath.Join(dir, c.name+".fern")
		if err := os.WriteFile(src, []byte(c.src), 0o644); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(dir, c.name)
		cmd := runX86_64Bin(runner, cli, "-target", target, "-o", bin, src, stdlib)
		cmd.Env = ctBuildEnv()
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("self-host CLI -target %s %s: %v\n%s", target, c.name, err, msg)
		}
		if err := os.Chmod(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		bins[c.name] = bin
	}
	return bins
}

// valgrind decodes no SHA extension instruction on x86-64, so a gate binary
// takes the SHA rounds of std/crypto there.
func ctBuildEnv() []string {
	return append(childEnv(), "FERN_DEBUG_NO_SHA_EXT=1")
}

func exitOf(t *testing.T, cmd *exec.Cmd) (int, string) {
	t.Helper()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run %s: %v", cmd.Path, err)
	}
	return cmd.ProcessState.ExitCode(), stderr.String()
}

func ctGate(t *testing.T, valgrind string, bins map[string]string) {
	t.Helper()
	for _, c := range ctGateCases {
		t.Run(c.name, func(t *testing.T) {
			if code, stderr := exitOf(t, exec.Command(bins[c.name])); code != 0 {
				t.Fatalf("native run exited %d, want 0\n%s", code, stderr)
			}
			code, stderr := exitOf(t, exec.Command(valgrind, "--error-exitcode=3", "-q", bins[c.name]))
			if c.flagged {
				if code != 3 || !strings.Contains(stderr, ctUninitialised) {
					t.Fatalf("memcheck exited %d, want 3 with %q: a secret byte steered the program unreported\n%s", code, ctUninitialised, stderr)
				}
				return
			}
			if code != 0 || stderr != "" {
				t.Fatalf("memcheck exited %d, want a clean 0\n%s", code, stderr)
			}
		})
	}
}

func TestSelfHostCtGateX86_64(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("memcheck runs x86-64 binaries only on an x86-64 Linux host")
	}
	valgrind := e2eharness.Valgrind(t)
	cli := buildSelfHostCLI(t)
	ctGate(t, valgrind, ctCompile(t, cli.runner, cli.bin, cli.stdlib, "x86-64-linux"))
	t.Run("examples/age", func(t *testing.T) {
		ageCtGate(t, valgrind, ageGateBinary(t, cli.runner, cli.bin, cli.stdlib, "x86-64-linux"))
	})
}

func TestSelfHostCtGateArm64(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "arm64" {
		t.Skip("memcheck runs arm64 binaries only on an arm64 Linux host; TestSelfHostCtMarksArm64 runs the marks under qemu")
	}
	valgrind := e2eharness.Valgrind(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	cli := e2eharness.BuildSelfHostBinFor(t, dir, "fern.fern", "fern", e2eharness.TargetArm64Linux)
	ctGate(t, valgrind, ctCompile(t, nil, cli, langSrcAbs(t, "internal/stdlib"), "arm64-linux"))
	t.Run("examples/age", func(t *testing.T) {
		ageCtGate(t, valgrind, ageGateBinary(t, nil, cli, langSrcAbs(t, "internal/stdlib"), "arm64-linux"))
	})
}

func TestSelfHostCtMarksWasm(t *testing.T) {
	wasmtime := e2eharness.Wasmtime(t)
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	for _, c := range ctGateCases {
		t.Run(c.name, func(t *testing.T) {
			src := filepath.Join(dir, c.name+".fern")
			if err := os.WriteFile(src, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			if code, stderr := exitOf(t, exec.Command(wasmtime, "run", cli.wasmComponent(t, src, "FERN_STRICT_IR=1"))); code != 0 {
				t.Fatalf("wasmtime run exited %d, want 0\n%s", code, stderr)
			}
		})
	}
}

func TestSelfHostInterpCtMarks(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/interp_run.fern")
	gcc, runner := x86_64Tooling(t)
	driver := buildSelfHostBin(t, gcc, dir, "drivers/interp_run.fern", "interp_run")
	oracle := buildLangBinForInterp(t)
	for _, c := range ctGateCases {
		if strings.HasPrefix(c.src, "import") {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			if got := interpExitStdin(t, oracle, c.src, ""); got != 0 {
				t.Fatalf("Go interpreter exited %d, want 0", got)
			}
			if got := runDriverExit(t, runner, driver, []byte(c.src)); got != 0 {
				t.Fatalf("self-host interpreter exited %d, want 0", got)
			}
		})
	}
}

func TestSelfHostCtMarksArm64(t *testing.T) {
	qemu := e2eharness.Arm64Runner(t)
	cli := buildSelfHostCLI(t)
	for name, bin := range ctCompile(t, cli.runner, cli.bin, cli.stdlib, "arm64-linux") {
		if code, stderr := exitOf(t, e2eharness.RunArm64Bin(qemu, bin)); code != 0 {
			t.Errorf("%s exited %d, want 0\n%s", name, code, stderr)
		}
	}
}
