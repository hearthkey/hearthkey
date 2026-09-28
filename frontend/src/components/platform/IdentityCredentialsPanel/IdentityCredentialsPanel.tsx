import { useQuery } from '@tanstack/react-query';
import { Button, CopyTextButton } from '@/components/primitive';
import { statusQueryOptions } from '@/lib/api';
import type { IdentityCredentials } from '@/lib/api';
import { m } from '@/paraglide/messages';
import { CopyBox } from '../CopyBox';

/** The one time the secret is readable. Only its own button dismisses it. */
function IdentityCredentialsPanel({
  creds,
  onDone,
}: {
  creds: IdentityCredentials;
  onDone: () => void;
}) {
  // The API origin is this page's origin unless the UI is served elsewhere
  // (HEARTHKEY_WEB_URL), in which case the server line is left to the reader.
  const status = useQuery(statusQueryOptions);
  const server = status.data && !status.data.webUrl ? window.location.origin : null;
  const env = [
    server ? `HEARTHKEY_SERVER=${server}` : null,
    `HEARTHKEY_CLIENT_ID=${creds.clientId}`,
    `HEARTHKEY_CLIENT_SECRET=${creds.clientSecret}`,
  ]
    .filter(Boolean)
    .join('\n');
  return (
    <div className="space-y-5">
      <CopyBox label={m.identities_credentials_client_id()} value={creds.clientId} />
      <CopyBox label={m.identities_credentials_client_secret()} value={creds.clientSecret} />
      <div>
        <div className="mb-1 flex items-center justify-between">
          <span className="text-sm font-medium">{m.identities_credentials_env_title()}</span>
          <CopyTextButton value={env} label={m.identities_credentials_copy_all()} />
        </div>
        <pre
          dir="ltr"
          className="rounded-md border border-border bg-container p-3 font-mono text-[13px] break-all whitespace-pre-wrap select-all"
        >
          {env}
        </pre>
      </div>
      <Button variant="primary" onClick={onDone}>
        {m.identities_credentials_done()}
      </Button>
    </div>
  );
}

export { IdentityCredentialsPanel };
