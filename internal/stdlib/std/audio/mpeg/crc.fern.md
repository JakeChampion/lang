# MPEG audio frame checksums

MPEG audio frames protect the last two header bytes and the first `count` payload bits with CRC-16. Layer III protects all side-information bytes. Layer I and Layer II can end the protected region partway through a byte.

```fern
<<*>>=
// This module computes the CRC-16 that protects an MPEG audio frame.

// Four MSB-first shifts of the MPEG polynomial 0x8005 per table entry.
const CRC_NIBBLE: i32[] = [0, 32773, 32783, 10, 32795, 30, 20, 32785, 32819, 54, 60, 32825, 40, 32813, 32807, 34];

function crc_byte(crc: i32, byte: i32): i32 {
  let high = crc << 4 & 65535 ^ CRC_NIBBLE[crc >> 12 ^ byte >> 4];
  return high << 4 & 65535 ^ CRC_NIBBLE[high >> 12 ^ byte & 15];
}

function crc_bit(crc: i32, bit: i32): i32 {
  let feedback = (crc >> 15 ^ bit) & 1;
  return (crc << 1 ^ (if (feedback != 0) { 32773 } else { 0 })) & 65535;
}

pub function checksum(header: [u8], input: [u8], count: i32): i32 {
  let crc = crc_byte(crc_byte(65535, header[0] as i32), header[1] as i32);
  let bytes = count / 8;
  for i in 0..bytes {
    crc = crc_byte(crc, input[i] as i32);
  }
  for i in bytes * 8..count {
    crc = crc_bit(crc, input[i / 8] as i32 >> 7 - i % 8 & 1);
  }
  return crc;
}
```
