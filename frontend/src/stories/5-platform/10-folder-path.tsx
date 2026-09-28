import { useState } from 'react';
import { FolderPath } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Folder path',
  description:
    'Where in the project’s folder tree the secrets page is. The tree is shared by every environment, so the path names no environment; each step of it is a link back up. A path reads one way whatever the page does: it keeps its direction and its order when the gallery’s direction switch flips the layout.',
};

function Walkable({ start, summary }: { start: string; summary?: string }) {
  const [path, setPath] = useState(start);
  return (
    <FolderPath
      path={path}
      summary={summary}
      linkTo={(to) => (
        <a
          href="#/platform/folder-path"
          onClick={(e) => {
            e.preventDefault();
            setPath(to);
          }}
        />
      )}
    />
  );
}

export default function FolderPathStory() {
  return (
    <Stack>
      <Example label="Inside a folder" note="every step but the last one walks back up.">
        <Walkable start="/jellyfin" summary="2 folders · 3 keys" />
      </Example>
      <Example label="Deeper" note="the path wraps rather than scrolling the page sideways.">
        <Walkable start="/media/jellyfin/db/replicas" summary="1 key" />
      </Example>
      <Example label="At the root of the project">
        <Walkable start="/" summary="4 folders" />
      </Example>
    </Stack>
  );
}
