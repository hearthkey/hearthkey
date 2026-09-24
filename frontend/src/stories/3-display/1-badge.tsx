import { CheckIcon } from 'lucide-react';
import { Badge } from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Badge',
  description:
    'A small label. code is for an allow pattern or a key fragment; the four state colours carry a status; isTruncatable lets a long one clip inside a cell.',
};

export default function BadgeStory() {
  return (
    <>
      <Example label="Variants">
        <Row>
          <Badge>default</Badge>
          <Badge variant="outline">outline</Badge>
          <Badge variant="shaded">shaded</Badge>
          <Badge variant="code">app/*</Badge>
          <Badge variant="success">
            <CheckIcon />
            success
          </Badge>
          <Badge variant="warning">warning</Badge>
          <Badge variant="danger">danger</Badge>
          <Badge variant="info">info</Badge>
        </Row>
      </Example>
      <Example
        label="Patterns in a row"
        note="the identities table lists every allow pattern as a code badge."
      >
        <Row className="gap-1.5">
          <Badge variant="code">app/*</Badge>
          <Badge variant="code">jellyfin/DB_*</Badge>
          <Badge variant="code">shared/certs/wildcard.example.com</Badge>
        </Row>
      </Example>
      <Example label="Truncated" note="isTruncatable inside a narrow box.">
        <div className="w-48">
          <Badge variant="code" isTruncatable className="max-w-full">
            <span>a/very/long/pattern/that/does/not/fit/in/the/cell/*</span>
          </Badge>
        </div>
      </Example>
    </>
  );
}
