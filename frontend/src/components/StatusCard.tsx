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
            className={`inline-block size-2 rounded-full ${dbOk ? 'bg-emerald-500' : 'bg-red-500'}`}
          />
          {status.database}
        </span>
      </Row>
    </dl>
  )
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <>
      <dt className="text-stone-500">{label}</dt>
      <dd>{children}</dd>
    </>
  )
}
