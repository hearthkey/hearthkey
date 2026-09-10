import type { ReactNode } from 'react'
import { cn } from '@/lib/cn'
import type { ServerStatus } from '@/lib/api'

export function StatusCard({ status }: { status: ServerStatus }) {
  const dbOk = status.database === 'ok'
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
      <Row label="Version">
        <code>{status.version}</code>
      </Row>
      <Row label="Commit">
        <code>{status.commit}</code>
      </Row>
      <Row label="Built">{status.date}</Row>
      <Row label="Uptime">{status.uptime}</Row>
      <Row label="Web UI">
        {status.webUrl ? (
          <>
            external at <code>{status.webUrl}</code>
          </>
        ) : (
          <code>{status.ui}</code>
        )}
      </Row>
      <Row label="Data key">
        <code>v{status.dataKeyVersion}</code>
      </Row>
      <Row label="Database">
        <span className="inline-flex items-center gap-2">
          <span
            className={cn('inline-block size-2 rounded-full', dbOk ? 'bg-success' : 'bg-danger')}
          />
          {status.database}
        </span>
      </Row>
    </dl>
  )
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-accent">{label}</dt>
      <dd>{children}</dd>
    </>
  )
}
