import { Badge, Button } from '@/components/primitive';
import { AccountCard } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Account card',
  description:
    'One section of the account page: a title, an optional badge and section-level actions, saved on its own. `padded` false drops the body padding for a card whose content is a table.',
};

export default function AccountCardStory() {
  return (
    <Stack>
      <Example label="A card of fields">
        <AccountCard id="story-profile" title="Profile">
          <p className="text-sm text-accent">Fields and a Save button go here.</p>
        </AccountCard>
      </Example>
      <Example label="With a badge and section actions">
        <AccountCard
          id="story-security"
          title="Security"
          badge={<Badge variant="success">Two-step verification is on</Badge>}
          actions={<Button size="sm">Add passkey</Button>}
        >
          <p className="text-sm text-accent">Authenticator, passkeys and recovery codes.</p>
        </AccountCard>
      </Example>
      <Example label="Unpadded, for a table">
        <AccountCard
          id="story-sessions"
          title="Sessions"
          padded={false}
          actions={
            <Button variant="ghost" size="sm">
              Sign out everywhere else
            </Button>
          }
        >
          <p className="p-4 text-sm text-accent">A table sits here with no extra padding.</p>
        </AccountCard>
      </Example>
    </Stack>
  );
}
