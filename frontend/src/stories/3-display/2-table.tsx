import { PencilIcon, Trash2Icon } from 'lucide-react';
import {
  Badge,
  CopyButton,
  IconButton,
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { KeyName } from '@/components/platform';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Table',
  description:
    'The list every page is built around. Rows with an onClick get a pointer; the action column is end-aligned and never wraps; numeric cells use tabular figures. TableEmpty is the one-row message for nothing here.',
};

const secrets = [
  { key: 'app/DATABASE_URL', comment: 'seed', version: 3, updated: '2 minutes ago' },
  { key: 'app/API_KEY', comment: '', version: 1, updated: 'yesterday' },
  {
    key: 'jellyfin/DB_PASSWORD',
    comment: 'rotated after the move',
    version: 12,
    updated: 'last week',
  },
];

export default function TableStory() {
  return (
    <>
      <Example label="Secrets" note="clickable rows, a numeric column, relative times.">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Key</TableHead>
              <TableHead>Comment</TableHead>
              <TableHead variant="numeric">Version</TableHead>
              <TableHead>Updated</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {secrets.map((s) => (
              <TableRow key={s.key} onClick={() => undefined}>
                <TableCell>
                  <KeyName name={s.key} />
                </TableCell>
                <TableCell isTruncatable className="text-accent">
                  {s.comment || <span className="text-muted">—</span>}
                </TableCell>
                <TableCell variant="numeric">{s.version}</TableCell>
                <TableCell className="text-accent">{s.updated}</TableCell>
              </TableRow>
            ))}
          </TableBody>
          <TableCaption>3 keys</TableCaption>
        </Table>
      </Example>
      <Example label="Identities" note="badges, a copyable id, and an action column.">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>Client id</TableHead>
              <TableHead>May read</TableHead>
              <TableHead variant="action">
                <span className="sr-only">Actions</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow>
              <TableCell>deploy-bot</TableCell>
              <TableCell className="font-mono text-[13px]">
                97264f6c-8c1b-4324-8444-9a7d295dfe2d <CopyButton value="97264f6c" />
              </TableCell>
              <TableCell>
                <Badge variant="code">app/*</Badge>
              </TableCell>
              <TableCell variant="action">
                <IconButton variant="ghost-muted" size="xs" aria-label="Edit">
                  <PencilIcon />
                </IconButton>
                <IconButton variant="ghost-muted" size="xs" aria-label="Delete">
                  <Trash2Icon />
                </IconButton>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </Example>
      <Example label="Empty">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Key</TableHead>
              <TableHead>Comment</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableEmpty colSpan={2}>No secrets yet. Create one with the button above.</TableEmpty>
          </TableBody>
        </Table>
      </Example>
    </>
  );
}
