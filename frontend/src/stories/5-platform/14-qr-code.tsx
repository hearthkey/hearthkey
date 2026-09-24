import { QrCode } from '@/components/platform';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'QR code',
  description:
    'The authenticator set-up code, encoded in the browser from an otpauth:// URI so the secret never becomes an image URL. value, ecc (L, M, Q or H; M is what an authenticator expects) and quietZone are the props. It is ink on paper in both themes: scanners expect dark on light.',
};

const otpauth =
  'otpauth://totp/Hearthkey:erik%40example.com?secret=JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E&issuer=Hearthkey';

export default function QrCodeStory() {
  return (
    <>
      <Example label="The authenticator URI" note="level M, version 6.">
        <QrCode value={otpauth} label="QR code for the authenticator" />
      </Example>
      <Example label="Error-correction levels" note="more correction needs a larger symbol.">
        <Row>
          <QrCode value={otpauth} ecc="L" label="Level L" className="size-28" />
          <QrCode value={otpauth} ecc="M" label="Level M" className="size-28" />
          <QrCode value={otpauth} ecc="Q" label="Level Q" className="size-28" />
          <QrCode value={otpauth} ecc="H" label="Level H" className="size-28" />
        </Row>
      </Example>
      <Example label="Short text and no quiet zone" note="the border is the component's own.">
        <Row>
          <QrCode value="hearthkey" label="Short text" className="size-28" />
          <QrCode value="hearthkey" quietZone={0} label="No quiet zone" className="size-28" />
        </Row>
      </Example>
    </>
  );
}
