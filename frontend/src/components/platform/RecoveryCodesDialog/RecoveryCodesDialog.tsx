import * as React from 'react';
import { DownloadIcon, PrinterIcon } from 'lucide-react';
import {
  Button,
  Checkbox,
  CopyTextButton,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/primitive';
import { m } from '@/paraglide/messages';
import { ConfirmDialog } from '../ConfirmDialog';

/** What Download saves. A file name, not a sentence: the same in every locale. */
const fileName = 'hearthkey-recovery-codes.txt';

interface RecoveryCodesDialogProps {
  /**
   * The ten codes, or null when there is nothing to show. They are held by
   * the caller in component state and shown once: they are never in the query
   * cache, never in storage, never in a URL, and the server will not send
   * them again (D06, M6.1).
   */
  codes: string[] | null;
  /** Clears the caller's copy of the codes and closes the dialog. */
  onDone: () => void;
}

const asText = (codes: string[]) => `${m.recovery_codes_file_heading()}\n\n${codes.join('\n')}\n`;

/** Saves the codes as a file built here; the server is never asked twice. */
function download(codes: string[]) {
  if (typeof URL.createObjectURL !== 'function') return;
  const url = URL.createObjectURL(new Blob([asText(codes)], { type: 'text/plain;charset=utf-8' }));
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName;
  document.body.append(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

/**
 * Prints the codes alone, through a frame of their own, so the print is the
 * codes rather than a screenshot of the account page. The document is built
 * as nodes with text, never written as markup, so a code is text whatever it
 * contains.
 */
function print(codes: string[]) {
  const frame = document.createElement('iframe');
  frame.setAttribute('aria-hidden', 'true');
  frame.setAttribute('title', m.recovery_codes_print_frame());
  frame.style.cssText = 'position:fixed;width:0;height:0;border:0;visibility:hidden';
  document.body.append(frame);
  const doc = frame.contentDocument;
  const view = frame.contentWindow;
  if (!doc || !view) {
    frame.remove();
    return;
  }
  const style = doc.createElement('style');
  style.textContent = 'body{font:14px system-ui;margin:2cm}pre{font-size:16px;line-height:2}';
  const heading = doc.createElement('h1');
  heading.textContent = m.recovery_codes_file_heading();
  const list = doc.createElement('pre');
  list.textContent = codes.join('\n');
  doc.head.append(style);
  doc.body.append(heading, list);
  const done = () => frame.remove();
  view.addEventListener('afterprint', done);
  try {
    view.focus();
    view.print();
  } catch {
    // A browser that will not print simply prints nothing; Copy and Download
    // are still there, and the codes stay on screen.
  }
  setTimeout(done, 60_000);
}

/**
 * The ten recovery codes, shown once (M6.1). It cannot be dismissed by the
 * backdrop, and Done waits for the person to say they have saved them;
 * closing any other way asks first, because the codes do not come back.
 */
function RecoveryCodesDialog({ codes, onDone }: RecoveryCodesDialogProps) {
  const [saved, setSaved] = React.useState(false);
  const [confirmingClose, setConfirmingClose] = React.useState(false);

  function finish() {
    setSaved(false);
    setConfirmingClose(false);
    onDone();
  }

  return (
    <>
      <Dialog
        open={codes !== null}
        // The pointer cannot dismiss it, and every other way out asks rather
        // than closing: a stray key press must not take ten codes with it.
        // `open` is controlled, so refusing here is what keeps it open.
        disablePointerDismissal
        onOpenChange={(open) => {
          if (open) return;
          if (saved) finish();
          else setConfirmingClose(true);
        }}
      >
        <DialogContent className="max-w-lg">
          <DialogHeader>
            <DialogTitle>{m.recovery_codes_title()}</DialogTitle>
            <DialogDescription>{m.recovery_codes_description()}</DialogDescription>
          </DialogHeader>
          <ul
            dir="ltr"
            aria-label={m.recovery_codes_list_label()}
            className="grid grid-cols-2 gap-x-4 gap-y-1 rounded-md border border-border bg-container p-4 font-mono text-sm select-all"
          >
            {(codes ?? []).map((code) => (
              <li key={code}>{code}</li>
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            <CopyTextButton value={codes ? asText(codes) : ''} />
            <Button size="sm" onClick={() => codes && download(codes)}>
              <DownloadIcon />
              {m.recovery_codes_download()}
            </Button>
            <Button size="sm" onClick={() => codes && print(codes)}>
              <PrinterIcon />
              {m.recovery_codes_print()}
            </Button>
          </div>
          <Checkbox checked={saved} onCheckedChange={setSaved}>
            {m.recovery_codes_saved_checkbox()}
          </Checkbox>
          <DialogFooter>
            <p className="me-auto self-center text-xs text-accent">{m.recovery_codes_once()}</p>
            <Button variant="primary" isDisabled={!saved} onClick={finish}>
              {m.recovery_codes_done()}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        isOpen={confirmingClose}
        onOpenChange={setConfirmingClose}
        title={m.recovery_codes_close_confirm_title()}
        description={m.recovery_codes_close_confirm_description()}
        confirmLabel={m.recovery_codes_close_confirm_action()}
        onConfirm={finish}
      />
    </>
  );
}

export { RecoveryCodesDialog };
export type { RecoveryCodesDialogProps };
