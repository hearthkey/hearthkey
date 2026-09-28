import { FolderIcon, IdCardIcon, ShieldCheckIcon } from 'lucide-react';
import { StatTile } from '@/components/platform';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Stat tile',
  description:
    'One figure on the home page: label, value and a detail line. render makes the whole tile a link; tone="warning" marks one that wants attention, and its detail still says why.',
};

export default function StatTileStory() {
  return (
    <>
      <Example label="Plain and as a link">
        <Row>
          <StatTile
            className="w-60"
            icon={<FolderIcon />}
            label="Projects"
            value={4}
            detail="11 environments across them"
          />
          <StatTile
            className="w-60"
            render={<a href="#stat-tile" />}
            icon={<IdCardIcon />}
            label="Machine identities"
            value={7}
            detail="2 have never signed in"
          />
        </Row>
      </Example>
      <Example label="Warning, and a value still loading">
        <Row>
          <StatTile
            className="w-60"
            tone="warning"
            icon={<ShieldCheckIcon />}
            label="Two-step verification"
            value="Off"
            detail="Your account signs in with a password alone"
          />
          <StatTile className="w-60" icon={<IdCardIcon />} label="Machine identities" value="–" />
        </Row>
      </Example>
    </>
  );
}
