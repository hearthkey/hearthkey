import { KeyRoundIcon, LogOutIcon, ServerIcon, ShieldOffIcon } from 'lucide-react';
import {
  Avatar,
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
  DropdownMenuTrigger,
} from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Dropdown menu',
  description:
    'A list of actions under a trigger, with keyboard navigation and type-ahead. Items take onClick; a danger item is coloured; a disabled one is dimmed and skipped.',
};

export default function DropdownMenuStory() {
  return (
    <Example label="Open one">
      <Row>
        <DropdownMenu>
          <DropdownMenuTrigger
            aria-label="Account: Erin"
            className="rounded-full outline-0 focus-visible:ring-2 focus-visible:ring-ring/50"
          >
            <Avatar name="Erin S" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="min-w-56">
            <DropdownMenuLabel>
              <div className="truncate font-medium text-foreground">Erin S</div>
              <div className="truncate">erin@example.com</div>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuItem>
              <KeyRoundIcon />
              Change password…
            </DropdownMenuItem>
            <DropdownMenuItem>
              <ServerIcon />
              Server status…
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem>
              <ShieldOffIcon />
              Sign out everywhere…
            </DropdownMenuItem>
            <DropdownMenuItem>
              <LogOutIcon />
              Sign out
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button />}>Row actions</DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem>
              Edit
              <DropdownMenuShortcut>E</DropdownMenuShortcut>
            </DropdownMenuItem>
            <DropdownMenuItem>Rotate secret</DropdownMenuItem>
            <DropdownMenuItem isDisabled>Export</DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="danger">Delete</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </Row>
    </Example>
  );
}
