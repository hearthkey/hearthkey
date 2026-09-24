import { describe, expect, it } from 'vitest';
import { encodeQr } from './qr';

/**
 * The otpauth URI the account page draws, and what a QR encoder makes of it in
 * byte mode at level M. The matrix is a known answer, not this encoder's own
 * output written down: it is module for module what an independent
 * implementation of ISO/IEC 18004 produces for `goldenUri`, and a reader
 * decodes that implementation's symbol back to exactly `goldenUri`.
 *
 * A change that moves one module fails here, which is the point: nothing else
 * about a QR code tells you it has stopped scanning.
 */
const goldenUri =
  'otpauth://totp/Hearthkey:erik%40example.com?secret=JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E&issuer=Hearthkey';

const goldenMatrix = [
  '#######.####.##.#.#.###...#...#.#.#######',
  '#.....#.####.#####..#.##..#..##.#.#.....#',
  '#.###.#..##.#.#.#.#....#.##.#.##..#.###.#',
  '#.###.#.####..#.#.#.#.#.####.#....#.###.#',
  '#.###.#..#..##.##.###.#.#..##.##..#.###.#',
  '#.....#....###..#..#.##.##..#####.#.....#',
  '#######.#.#.#.#.#.#.#.#.#.#.#.#.#.#######',
  '........#....#..###.......#####.#........',
  '#.##.###..###.##.#.###..#..#.#.#..#..#.##',
  '.#........##.#..##.#####....####...####.#',
  '....#.###.######.##...#####..##.#.##.#...',
  '.#...#..##.#..##..###....##...#..###....#',
  '##.#.###..#....##.....#.####.#.#...#.####',
  '#...##.#...#.#.#.....#..#.###.##.###...#.',
  '.##.####.##..######..##.#.#..#.####....##',
  '#....#.##....#....####.##..##...#..###..#',
  '.#..####...###..####..#.#...#....#..#....',
  '#..##...####...#.#.#####.##...####.#.....',
  '...#.#####....##.#..##...#.#.##..#.####..',
  '#.#.##.#.#...#.#...#..###.#..#..#..#.##.#',
  '#.#.#.###....#..#.###.###.####...##.#...#',
  '####.#.....##..#.#####.#.##..#.#######.##',
  '..###.###.#.##........####..#.#.#..##.##.',
  '.#..##.#######.##..##.#####...##..##....#',
  '......#.#.#####.##....###.####.##...#....',
  '##..#...#..#.#..#..#....#########....###.',
  '.#...###...##....#.####.#.#....#..####.##',
  '##.#...#...#.##...##.##...#.#.#...#.##.##',
  '.#...##...#..##..###.###.#.#..##.#..##.#.',
  '.##..#.#.##.#..#...#.#.###.#....##...####',
  '#.###.#..#..#######.###.#..#.##.#..####..',
  '...###..#....##..##.#..#.....####.....#.#',
  '.#....#.#.##.#.##.###..#.###..#########.#',
  '........##.#..#....#......####..#...#.#.#',
  '#######.##...#.###...###.....##.#.#.####.',
  '#.....#.##.##..#..##.##.##..#.#.#...##.##',
  '#.###.#...######..#..##..###....#######..',
  '#.###.#.#.#..#.##.##.#...#####.###.####.#',
  '#.###.#.#.#..##.#.##..#.##..#.#....#...##',
  '#.....#..#####..##.#.#.....##.###...#..#.',
  '#######.#.##.....##.###..#.#..####.#...#.',
];

const draw = (text: string, ecc?: 'L' | 'M' | 'Q' | 'H') =>
  encodeQr(text, ecc).modules.map((row) => row.map((dark) => (dark ? '#' : '.')).join(''));

describe('encodeQr', () => {
  it('encodes the account page’s otpauth URI to the golden matrix', () => {
    const code = encodeQr(goldenUri);
    expect([code.version, code.size]).toEqual([6, 41]);
    expect(draw(goldenUri)).toEqual(goldenMatrix);
  });

  it('defaults to level M, the level an authenticator app expects', () => {
    expect(draw(goldenUri, 'M')).toEqual(draw(goldenUri));
  });

  it('is deterministic: the same text twice is the same symbol', () => {
    expect(draw(goldenUri)).toEqual(draw(goldenUri));
  });

  it('picks the smallest version the text fits in', () => {
    // Byte-mode capacity at level M: 14 bytes at version 1, 26 at version 2.
    expect(encodeQr('x'.repeat(14)).version).toBe(1);
    expect(encodeQr('x'.repeat(15)).version).toBe(2);
    expect(encodeQr('x'.repeat(26)).version).toBe(2);
    expect(encodeQr('x'.repeat(27)).version).toBe(3);
  });

  it('needs a larger symbol the more error correction is asked for', () => {
    const text = 'x'.repeat(14);
    expect(encodeQr(text, 'L').version).toBe(1);
    expect(encodeQr(text, 'M').version).toBe(1);
    expect(encodeQr(text, 'Q').version).toBe(2);
    expect(encodeQr(text, 'H').version).toBe(2);
  });

  it('counts UTF-8 bytes, not characters', () => {
    // Four characters, twelve bytes: still version 1, where three-byte
    // characters counted as one each would have left room for many more.
    expect(encodeQr('日本語で').version).toBe(1);
    expect(encodeQr('日本語です').version).toBe(2);
  });

  it('refuses text that does not fit in version 40', () => {
    expect(() => encodeQr('x'.repeat(2332))).toThrow(/too long/);
    expect(() => encodeQr('x'.repeat(2331))).not.toThrow();
  });

  it('draws the function patterns the standard fixes', () => {
    const rows = draw(goldenUri);
    const size = rows.length;
    const dark = (x: number, y: number) => rows[y]![x] === '#';

    // A finder pattern in three corners, each with its light separator.
    for (const [cx, cy] of [
      [3, 3],
      [size - 4, 3],
      [3, size - 4],
    ] as const) {
      expect(dark(cx, cy)).toBe(true);
      expect(dark(cx - 2, cy)).toBe(false);
      expect(dark(cx - 3, cy)).toBe(true);
    }
    // The fourth corner carries an alignment pattern instead: at version 6 its
    // centre is one module in from where a finder's would have been, a dark
    // dot inside a light ring inside a dark square.
    expect(dark(size - 7, size - 7)).toBe(true);
    expect(dark(size - 8, size - 7)).toBe(false);
    expect(dark(size - 9, size - 7)).toBe(true);

    // The timing patterns alternate along row and column six.
    for (let i = 8; i < size - 8; i++) {
      expect(dark(i, 6)).toBe(i % 2 === 0);
      expect(dark(6, i)).toBe(i % 2 === 0);
    }
    // The one module that is dark in every symbol (§ 8.9).
    expect(dark(8, size - 8)).toBe(true);
  });

  it('leaves no module unset', () => {
    const code = encodeQr(goldenUri);
    expect(code.modules).toHaveLength(code.size);
    for (const row of code.modules) {
      expect(row).toHaveLength(code.size);
      expect(row.every((m) => typeof m === 'boolean')).toBe(true);
    }
  });
});
