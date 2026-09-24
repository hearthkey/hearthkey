/**
 * A QR code encoder, byte mode, written here rather than taken from a package:
 * the account page draws the authenticator's `otpauth://` URI itself (D06,
 * M6.1) so the server never renders a secret into an image, and this repository
 * takes no new dependency for it.
 *
 * ISO/IEC 18004. Only what that one job needs: byte mode (so any UTF-8 text),
 * the four error-correction levels, versions 1 to 40, and the mask the penalty
 * rules of § 8.8.2 pick. `qr.test.ts` pins the symbol this page actually draws
 * module for module against a matrix from an independent encoder, so a change
 * that moves one module is a change that fails.
 *
 * Every mask makes a readable symbol, and § 8.8.2's third rule is worded loosely
 * enough that encoders disagree about which one scores best: the reading here is
 * the reference implementation's, which counts a scaled ratio and treats the
 * quiet zone outside the symbol as light. Two encoders can therefore differ on
 * some input and both be right; they agree on the one pinned below.
 */

/** Error-correction level: L recovers ~7% of the symbol, M 15%, Q 25%, H 30%. */
export type QrEcc = 'L' | 'M' | 'Q' | 'H';

export interface QrMatrix {
  /** 1 to 40. The symbol is `17 + 4 * version` modules on a side. */
  version: number;
  size: number;
  /** Row-major, `modules[y][x]`; true is a dark module. */
  modules: boolean[][];
}

/** The five-bit format value each level is written with (§ 8.9), not an index. */
const ECC_FORMAT_BITS: Record<QrEcc, number> = { L: 1, M: 0, Q: 3, H: 2 };

/** Error-correction codewords in each block, by level and version (table 13). */
const ECC_CODEWORDS_PER_BLOCK: Record<QrEcc, readonly number[]> = {
  // version:  0   1   2   3   4   5   6   7   8   9  10  11  12  13  14  15  16  17  18  19  20  21  22  23  24  25  26  27  28  29  30  31  32  33  34  35  36  37  38  39  40
  L: [0, 7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28, 28, 28, 30, 30, 26, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30], // prettier-ignore
  M: [0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26, 26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28], // prettier-ignore
  Q: [0, 13, 22, 18, 26, 18, 24, 18, 22, 20, 24, 28, 26, 24, 20, 30, 24, 28, 28, 26, 30, 28, 30, 30, 30, 30, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30], // prettier-ignore
  H: [0, 17, 28, 22, 16, 22, 28, 26, 26, 24, 28, 24, 28, 22, 24, 24, 30, 28, 28, 26, 28, 30, 24, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30], // prettier-ignore
};

/** Error-correction blocks the codewords are split into (table 13). */
const ECC_BLOCKS: Record<QrEcc, readonly number[]> = {
  L: [0, 1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8, 8, 9, 9, 10, 12, 12, 12, 13, 14, 15, 16, 17, 18, 19, 19, 20, 21, 22, 24, 25], // prettier-ignore
  M: [0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49], // prettier-ignore
  Q: [0, 1, 1, 2, 2, 4, 4, 6, 6, 8, 8, 8, 10, 12, 16, 12, 17, 16, 18, 21, 20, 23, 23, 25, 27, 29, 34, 34, 35, 38, 40, 43, 45, 48, 51, 53, 56, 59, 62, 65, 68], // prettier-ignore
  H: [0, 1, 1, 2, 4, 4, 4, 5, 5, 8, 8, 11, 11, 16, 16, 18, 16, 19, 21, 25, 25, 25, 34, 30, 32, 35, 37, 40, 42, 45, 48, 51, 54, 57, 60, 63, 66, 70, 74, 77, 81], // prettier-ignore
};

/** Penalty weights of the four mask rules (§ 8.8.2). */
const PENALTY_N1 = 3;
const PENALTY_N2 = 3;
const PENALTY_N3 = 40;
const PENALTY_N4 = 10;

/** Every module of the symbol that is not a function pattern, in bits. */
function rawDataModules(version: number): number {
  let result = (16 * version + 128) * version + 64;
  if (version >= 2) {
    const alignments = Math.floor(version / 7) + 2;
    result -= (25 * alignments - 10) * alignments - 55;
    if (version >= 7) result -= 36;
  }
  return result;
}

/** The data codewords left once the error-correction blocks have taken theirs. */
function dataCodewords(version: number, ecc: QrEcc): number {
  return (
    Math.floor(rawDataModules(version) / 8) -
    ECC_CODEWORDS_PER_BLOCK[ecc][version]! * ECC_BLOCKS[ecc][version]!
  );
}

/** Where the alignment patterns sit, as coordinates on both axes (§ 6.3.5). */
function alignmentPositions(version: number): number[] {
  if (version === 1) return [];
  const count = Math.floor(version / 7) + 2;
  const step = version === 32 ? 26 : Math.ceil((version * 4 + 4) / (count * 2 - 2)) * 2;
  const result = [6];
  for (let pos = version * 4 + 10; result.length < count; pos -= step) result.splice(1, 0, pos);
  return result;
}

// Arithmetic in GF(256) with the QR code's primitive polynomial x^8 + x^4 +
// x^3 + x^2 + 1, which is what makes the Reed-Solomon remainder below a
// remainder rather than ordinary long division.

function gfMultiply(x: number, y: number): number {
  let z = 0;
  for (let i = 7; i >= 0; i--) {
    z = (z << 1) ^ ((z >>> 7) * 0x11d);
    z ^= ((y >>> i) & 1) * x;
  }
  return z & 0xff;
}

/** The generator polynomial of the given degree, highest term left out. */
function rsDivisor(degree: number): number[] {
  const result = new Array<number>(degree).fill(0);
  result[degree - 1] = 1;
  let root = 1;
  for (let i = 0; i < degree; i++) {
    for (let j = 0; j < degree; j++) {
      result[j] = gfMultiply(result[j]!, root);
      if (j + 1 < degree) result[j] ^= result[j + 1]!;
    }
    root = gfMultiply(root, 0x02);
  }
  return result;
}

/** The error-correction codewords for one block. */
function rsRemainder(data: readonly number[], divisor: readonly number[]): number[] {
  const result = new Array<number>(divisor.length).fill(0);
  for (const byte of data) {
    const factor = byte ^ result.shift()!;
    result.push(0);
    for (const [i, coefficient] of divisor.entries()) {
      result[i] ^= gfMultiply(coefficient, factor);
    }
  }
  return result;
}

/** The bit stream of one byte-mode segment, padded to the version's capacity. */
function bitStream(bytes: Uint8Array, version: number, ecc: QrEcc): number[] {
  const bits: number[] = [];
  const push = (value: number, length: number) => {
    for (let i = length - 1; i >= 0; i--) bits.push((value >>> i) & 1);
  };
  push(0b0100, 4); // byte mode
  push(bytes.length, version <= 9 ? 8 : 16);
  for (const byte of bytes) push(byte, 8);

  const capacity = dataCodewords(version, ecc) * 8;
  push(0, Math.min(4, capacity - bits.length)); // terminator
  push(0, (8 - (bits.length % 8)) % 8); // to a whole codeword
  for (let pad = 0xec; bits.length < capacity; pad ^= 0xec ^ 0x11) push(pad, 8);
  return bits;
}

/** Data and error-correction codewords, split into blocks and interleaved. */
function interleave(bits: readonly number[], version: number, ecc: QrEcc): number[] {
  const data: number[] = [];
  for (let i = 0; i < bits.length; i += 8) {
    let byte = 0;
    for (let j = 0; j < 8; j++) byte = (byte << 1) | bits[i + j]!;
    data.push(byte);
  }

  const blockCount = ECC_BLOCKS[ecc][version]!;
  const eccLength = ECC_CODEWORDS_PER_BLOCK[ecc][version]!;
  const total = Math.floor(rawDataModules(version) / 8);
  const shortBlocks = blockCount - (total % blockCount);
  const shortLength = Math.floor(total / blockCount) - eccLength;

  const divisor = rsDivisor(eccLength);
  const blocks: { data: number[]; ecc: number[] }[] = [];
  for (let i = 0, offset = 0; i < blockCount; i++) {
    const length = shortLength + (i < shortBlocks ? 0 : 1);
    const block = data.slice(offset, offset + length);
    offset += length;
    blocks.push({ data: block, ecc: rsRemainder(block, divisor) });
  }

  // Every block's data codeword i, then every block's codeword i + 1, and the
  // error-correction codewords the same way once the data is spent (§ 8.6).
  // The long blocks are the ones with a codeword at the last data position,
  // where the short blocks have nothing to give.
  const result: number[] = [];
  const longest = shortLength + (shortBlocks < blockCount ? 1 : 0);
  for (let i = 0; i < longest; i++) {
    for (const block of blocks) if (i < block.data.length) result.push(block.data[i]!);
  }
  for (let i = 0; i < eccLength; i++) {
    for (const block of blocks) result.push(block.ecc[i]!);
  }
  return result;
}

/** The symbol under construction: its modules and which of them are fixed. */
interface Canvas {
  size: number;
  modules: boolean[][];
  isFunction: boolean[][];
}

function blank(size: number): Canvas {
  return {
    size,
    modules: Array.from({ length: size }, () => new Array<boolean>(size).fill(false)),
    isFunction: Array.from({ length: size }, () => new Array<boolean>(size).fill(false)),
  };
}

function setFunction(canvas: Canvas, x: number, y: number, dark: boolean) {
  if (x < 0 || y < 0 || x >= canvas.size || y >= canvas.size) return;
  canvas.modules[y]![x] = dark;
  canvas.isFunction[y]![x] = true;
}

/** A finder pattern and its separator, centred on the given module. */
function drawFinder(canvas: Canvas, cx: number, cy: number) {
  for (let dy = -4; dy <= 4; dy++) {
    for (let dx = -4; dx <= 4; dx++) {
      const distance = Math.max(Math.abs(dx), Math.abs(dy));
      setFunction(canvas, cx + dx, cy + dy, distance !== 2 && distance !== 4);
    }
  }
}

function drawAlignment(canvas: Canvas, cx: number, cy: number) {
  for (let dy = -2; dy <= 2; dy++) {
    for (let dx = -2; dx <= 2; dx++) {
      setFunction(canvas, cx + dx, cy + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1);
    }
  }
}

/** The fifteen format bits, BCH(15, 5) protected and masked (§ 8.9). */
function formatBits(ecc: QrEcc, mask: number): number {
  const data = (ECC_FORMAT_BITS[ecc] << 3) | mask;
  let rem = data;
  for (let i = 0; i < 10; i++) rem = (rem << 1) ^ ((rem >>> 9) * 0x537);
  return ((data << 10) | rem) ^ 0x5412;
}

/** The eighteen version bits, BCH(18, 6) protected, on version 7 and up. */
function versionBits(version: number): number {
  let rem = version;
  for (let i = 0; i < 12; i++) rem = (rem << 1) ^ ((rem >>> 11) * 0x1f25);
  return (version << 12) | rem;
}

function drawFormat(canvas: Canvas, ecc: QrEcc, mask: number) {
  const bits = formatBits(ecc, mask);
  const bit = (i: number) => ((bits >>> i) & 1) === 1;
  const size = canvas.size;
  // The first copy runs beside the top-left finder, the second is split
  // between the other two, so a damaged corner still leaves one readable.
  for (let i = 0; i <= 5; i++) setFunction(canvas, 8, i, bit(i));
  setFunction(canvas, 8, 7, bit(6));
  setFunction(canvas, 8, 8, bit(7));
  setFunction(canvas, 7, 8, bit(8));
  for (let i = 9; i < 15; i++) setFunction(canvas, 14 - i, 8, bit(i));

  for (let i = 0; i < 8; i++) setFunction(canvas, size - 1 - i, 8, bit(i));
  for (let i = 8; i < 15; i++) setFunction(canvas, 8, size - 15 + i, bit(i));
  setFunction(canvas, 8, size - 8, true); // the module that is always dark
}

function drawFunctionPatterns(canvas: Canvas, version: number, ecc: QrEcc) {
  const size = canvas.size;
  for (let i = 0; i < size; i++) {
    const dark = i % 2 === 0;
    setFunction(canvas, 6, i, dark);
    setFunction(canvas, i, 6, dark);
  }
  drawFinder(canvas, 3, 3);
  drawFinder(canvas, size - 4, 3);
  drawFinder(canvas, 3, size - 4);

  const positions = alignmentPositions(version);
  for (const [i, cy] of positions.entries()) {
    for (const [j, cx] of positions.entries()) {
      // The three corners already carry a finder pattern.
      const corner =
        (i === 0 && j === 0) ||
        (i === 0 && j === positions.length - 1) ||
        (i === positions.length - 1 && j === 0);
      if (!corner) drawAlignment(canvas, cx, cy);
    }
  }

  drawFormat(canvas, ecc, 0); // a placeholder; the chosen mask is written later
  if (version >= 7) {
    const bits = versionBits(version);
    for (let i = 0; i < 18; i++) {
      const dark = ((bits >>> i) & 1) === 1;
      const a = size - 11 + (i % 3);
      const b = Math.floor(i / 3);
      setFunction(canvas, a, b, dark);
      setFunction(canvas, b, a, dark);
    }
  }
}

/** The codewords, laid in the two-module-wide zigzag from the bottom right. */
function drawCodewords(canvas: Canvas, codewords: readonly number[]) {
  const size = canvas.size;
  let i = 0;
  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5; // the vertical timing pattern is not a column
    for (let vertical = 0; vertical < size; vertical++) {
      for (let j = 0; j < 2; j++) {
        const x = right - j;
        const upward = ((right + 1) & 2) === 0;
        const y = upward ? size - 1 - vertical : vertical;
        if (!canvas.isFunction[y]![x] && i < codewords.length * 8) {
          canvas.modules[y]![x] = ((codewords[i >>> 3]! >>> (7 - (i & 7))) & 1) === 1;
          i++;
        }
      }
    }
  }
}

function maskAt(mask: number, x: number, y: number): boolean {
  switch (mask) {
    case 0:
      return (x + y) % 2 === 0;
    case 1:
      return y % 2 === 0;
    case 2:
      return x % 3 === 0;
    case 3:
      return (x + y) % 3 === 0;
    case 4:
      return (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0;
    case 5:
      return ((x * y) % 2) + ((x * y) % 3) === 0;
    case 6:
      return (((x * y) % 2) + ((x * y) % 3)) % 2 === 0;
    default:
      return (((x + y) % 2) + ((x * y) % 3)) % 2 === 0;
  }
}

/** Flips every data module the mask selects; applying it twice undoes it. */
function applyMask(canvas: Canvas, mask: number) {
  for (let y = 0; y < canvas.size; y++) {
    for (let x = 0; x < canvas.size; x++) {
      if (!canvas.isFunction[y]![x] && maskAt(mask, x, y)) {
        canvas.modules[y]![x] = !canvas.modules[y]![x];
      }
    }
  }
}

/** Rule 3: the 1:1:3:1:1 finder ratio with four light modules to one side. */
function countFinderLookalikes(history: readonly number[]): number {
  const core = history[1]!;
  const ratio =
    core > 0 &&
    history[2] === core &&
    history[3] === core * 3 &&
    history[4] === core &&
    history[5] === core;
  return (
    (ratio && history[0]! >= core * 4 && history[6]! >= core ? 1 : 0) +
    (ratio && history[6]! >= core * 4 && history[0]! >= core ? 1 : 0)
  );
}

/** How badly a masked symbol reads, by the four rules of § 8.8.2. */
function penalty(canvas: Canvas): number {
  const size = canvas.size;
  const dark = (x: number, y: number) => canvas.modules[y]![x]!;
  let score = 0;

  for (const byRow of [true, false]) {
    for (let a = 0; a < size; a++) {
      let runColour = false;
      let runLength = 0;
      const history = [0, 0, 0, 0, 0, 0, 0];
      let first = true;
      // The run that opens the line is widened by the light area before the
      // symbol, which is what lets a lookalike against the border count.
      const record = (length: number) => {
        history.pop();
        history.unshift(first ? length + size : length);
        first = false;
      };
      for (let b = 0; b < size; b++) {
        const value = byRow ? dark(b, a) : dark(a, b);
        if (value === runColour) {
          runLength++;
          if (runLength === 5) score += PENALTY_N1;
          else if (runLength > 5) score++;
        } else {
          record(runLength);
          if (!runColour) score += countFinderLookalikes(history) * PENALTY_N3;
          runColour = value;
          runLength = 1;
        }
      }
      // The line ends against the light area outside the symbol, which closes
      // whatever run was open and makes one last pattern possible.
      if (runColour) {
        record(runLength);
        runLength = 0;
      }
      record(runLength + size);
      score += countFinderLookalikes(history) * PENALTY_N3;
    }
  }

  for (let y = 0; y < size - 1; y++) {
    for (let x = 0; x < size - 1; x++) {
      const corner = dark(x, y);
      if (corner === dark(x + 1, y) && corner === dark(x, y + 1) && corner === dark(x + 1, y + 1)) {
        score += PENALTY_N2;
      }
    }
  }

  let darkCount = 0;
  for (const row of canvas.modules) for (const module of row) if (module) darkCount++;
  const total = size * size;
  // How far the proportion of dark modules strays from half, in steps of 5%.
  score += (Math.ceil(Math.abs(darkCount * 20 - total * 10) / total) - 1) * PENALTY_N4;
  return score;
}

/** Encodes `text` as a QR symbol, picking the smallest version that fits. */
export function encodeQr(text: string, ecc: QrEcc = 'M'): QrMatrix {
  const bytes = new TextEncoder().encode(text);
  let version = 1;
  for (; version <= 40; version++) {
    const header = 4 + (version <= 9 ? 8 : 16);
    if (dataCodewords(version, ecc) * 8 >= header + bytes.length * 8) break;
  }
  if (version > 40) throw new Error('qr: text too long');

  const size = version * 4 + 17;
  const canvas = blank(size);
  drawFunctionPatterns(canvas, version, ecc);
  drawCodewords(canvas, interleave(bitStream(bytes, version, ecc), version, ecc));

  let best = 0;
  let bestPenalty = Infinity;
  for (let mask = 0; mask < 8; mask++) {
    applyMask(canvas, mask);
    drawFormat(canvas, ecc, mask);
    const score = penalty(canvas);
    if (score < bestPenalty) {
      bestPenalty = score;
      best = mask;
    }
    applyMask(canvas, mask);
  }
  applyMask(canvas, best);
  drawFormat(canvas, ecc, best);
  return { version, size, modules: canvas.modules };
}
