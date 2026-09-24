import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';
import type { ServerStatus } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

export function StatusCard({ status }: { status: ServerStatus }) {
  const dbOk = status.database === 'ok';
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
      <Row label={m.status_version()}>
        <code>{status.version}</code>
      </Row>
      <Row label={m.status_commit()}>
        <code>{status.commit}</code>
      </Row>
      <Row label={m.status_built()}>{status.date}</Row>
      <Row label={m.status_uptime()}>{status.uptime}</Row>
      <Row label={m.status_web_ui()}>
        {status.webUrl ? (
          <Rich
            text={m.status_web_ui_external({ url: status.webUrl })}
            tags={{ code: (s) => <code>{s}</code> }}
          />
        ) : (
          <code>{status.ui}</code>
        )}
      </Row>
      <Row label={m.status_data_key()}>
        <code>{m.status_data_key_value({ version: status.dataKeyVersion })}</code>
      </Row>
      <Row label={m.status_database()}>
        <span className="inline-flex items-center gap-2">
          <span
            className={cn('inline-block size-2 rounded-full', dbOk ? 'bg-success' : 'bg-danger')}
          />
          {dbOk ? m.status_database_ok() : m.status_database_unavailable()}
        </span>
      </Row>
    </dl>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-accent">{label}</dt>
      <dd>{children}</dd>
    </>
  );
}
