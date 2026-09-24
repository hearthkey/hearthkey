import * as React from 'react';
import { cn } from '@/lib/cn';
import { encodeQr } from '@/lib/qr';
import type { QrEcc } from '@/lib/qr';

interface QrCodeProps extends Omit<React.ComponentProps<'svg'>, 'children'> {
  /** The text to encode. For the account page this is an `otpauth://` URI. */
  value: string;
  /** Error-correction level; M is what an authenticator app's code uses. */
  ecc?: QrEcc;
  /** Light modules around the symbol. Four is the quiet zone the standard asks for. */
  quietZone?: number;
  /** What a screen reader reads instead of the symbol, which it cannot scan. */
  label: string;
}

/** One `<path>` for every dark module, with runs of them merged into one rectangle. */
function pathFor(modules: readonly (readonly boolean[])[], offset: number): string {
  const parts: string[] = [];
  for (const [y, row] of modules.entries()) {
    let run = 0;
    for (let x = 0; x <= row.length; x++) {
      if (row[x]) {
        run++;
        continue;
      }
      if (run > 0) parts.push(`M${x - run + offset} ${y + offset}h${run}v1h-${run}z`);
      run = 0;
    }
  }
  return parts.join('');
}

/**
 * A QR code drawn in the browser (D06, M6.1): the server sends the
 * `otpauth://` URI and never renders the secret into an image, so the secret
 * is never a URL anything could log or cache.
 *
 * It is ink on paper, not part of the colour scheme: dark modules on a light
 * field in both themes, because a scanner expects that polarity and an
 * inverted symbol is not read by every phone.
 */
function QrCode({ value, ecc = 'M', quietZone = 4, label, className, ...props }: QrCodeProps) {
  const { size, modules } = React.useMemo(() => encodeQr(value, ecc), [value, ecc]);
  const total = size + quietZone * 2;
  return (
    <svg
      data-slot="qr-code"
      role="img"
      aria-label={label}
      viewBox={`0 0 ${total} ${total}`}
      shapeRendering="crispEdges"
      className={cn('size-40 rounded-md border border-border', className)}
      {...props}
    >
      <rect width={total} height={total} fill="#ffffff" />
      <path d={pathFor(modules, quietZone)} fill="#000000" />
    </svg>
  );
}

export { QrCode };
export type { QrCodeProps };
