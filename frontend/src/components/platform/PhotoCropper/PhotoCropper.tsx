import { useEffect, useId, useRef, useState } from 'react';
import type { KeyboardEvent, PointerEvent } from 'react';
import { MinusIcon, PlusIcon } from 'lucide-react';
import {
  Button,
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  FieldError,
  Slider,
  Spinner,
} from '@/components/primitive';
import { describeCode, describeError } from '@/lib/api';
import { cn } from '@/lib/cn';
import {
  centredView,
  cropToBlob,
  drawnSize,
  moveBy,
  photoMaxZoom,
  photoMinZoom,
  photoNudge,
  photoZoomLargeStep,
  photoZoomStep,
  zoomTo,
} from '@/lib/photo';
import type { CropView } from '@/lib/photo';
import { m } from '@/paraglide/messages';

/** The side of the crop window, in CSS pixels. It fits a phone-width dialog. */
const viewport = 256;

/** The three sizes an avatar is drawn at, largest first (M5.3). */
const previewSizes = [56, 32, 24] as const;

export interface PhotoCropperProps {
  /** The picture being cropped. A new file resets the window. */
  file: File;
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  /** The upload the caller owns: the dialog stays open and shows `error`. */
  isPending?: boolean;
  error?: unknown;
  /**
   * The chosen square as a JPEG — or the file unchanged, where the browser
   * cannot draw one. The server crops and re-encodes either way.
   */
  onSave: (photo: Blob) => void;
  /** Reopens the file picker without closing the dialog. */
  onChooseAnother: () => void;
}

/**
 * The square crop of a photo, drawn to a canvas only when it is saved (M5.3).
 * Nothing here is a dependency: the picture is an `<img>` moved by a
 * transform, and the crop is one `drawImage` into an off-screen canvas.
 *
 * The window and the previews are marked `dir="ltr"`. They hold no text, and
 * the geometry is physical — a drag to the right moves the picture to the
 * right whichever way the page reads — so pinning the direction keeps the
 * offsets meaning one thing in both.
 */
function PhotoCropper({
  file,
  isOpen,
  onOpenChange,
  isPending = false,
  error,
  onSave,
  onChooseAnother,
}: PhotoCropperProps) {
  const [view, setView] = useState<CropView | null>(null);
  const [isUnreadable, setIsUnreadable] = useState(false);
  const image = useRef<HTMLImageElement>(null);
  const hintId = useId();
  /** Live pointers on the window: one drags, two pinch. */
  const pointers = useRef(new Map<number, { x: number; y: number }>());
  const pinch = useRef<{ distance: number; zoom: number } | null>(null);

  // One object URL per file, revoked when that file is no longer the one on
  // screen. A different file resets the window during render, which is
  // React's own answer to a prop-driven reset: an effect would first paint
  // the new picture through the old window's numbers.
  const [source, setSource] = useState(() => ({ file, url: URL.createObjectURL(file) }));
  if (source.file !== file) {
    setSource({ file, url: URL.createObjectURL(file) });
    setView(null);
    setIsUnreadable(false);
  }
  useEffect(() => {
    const { url } = source;
    return () => URL.revokeObjectURL(url);
  }, [source]);

  const url = source.url;
  const drawn = view ? drawnSize(view) : null;

  function nudge(event: KeyboardEvent<HTMLDivElement>) {
    const step = event.shiftKey ? photoNudge * 3 : photoNudge;
    const moves: Record<string, [number, number]> = {
      ArrowLeft: [-step, 0],
      ArrowRight: [step, 0],
      ArrowUp: [0, -step],
      ArrowDown: [0, step],
    };
    const move = moves[event.key];
    if (move) {
      setView((current) => (current ? moveBy(current, move[0], move[1]) : current));
    } else if (event.key === '+' || event.key === '=') {
      setView((current) => (current ? zoomTo(current, current.zoom + photoZoomStep) : current));
    } else if (event.key === '-' || event.key === '_') {
      setView((current) => (current ? zoomTo(current, current.zoom - photoZoomStep) : current));
    } else {
      return;
    }
    event.preventDefault();
  }

  function startPointer(event: PointerEvent<HTMLDivElement>) {
    if (!view) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    pointers.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
  }

  function movePointer(event: PointerEvent<HTMLDivElement>) {
    const previous = pointers.current.get(event.pointerId);
    if (!previous) return;
    pointers.current.set(event.pointerId, { x: event.clientX, y: event.clientY });
    const points = [...pointers.current.values()];
    if (points.length >= 2) {
      const distance = Math.hypot(points[0]!.x - points[1]!.x, points[0]!.y - points[1]!.y);
      const start = pinch.current;
      if (!start || start.distance === 0) {
        pinch.current = { distance, zoom: view?.zoom ?? photoMinZoom };
        return;
      }
      const ratio = distance / start.distance;
      setView((current) => (current ? zoomTo(current, start.zoom * ratio) : current));
      return;
    }
    pinch.current = null;
    const dx = event.clientX - previous.x;
    const dy = event.clientY - previous.y;
    setView((current) => (current ? moveBy(current, dx, dy) : current));
  }

  function endPointer(event: PointerEvent<HTMLDivElement>) {
    pointers.current.delete(event.pointerId);
    if (pointers.current.size < 2) pinch.current = null;
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
  }

  async function save() {
    if (!view || !image.current) return;
    const cropped = await cropToBlob(image.current, view);
    onSave(cropped ?? file);
  }

  const problem = isUnreadable
    ? describeCode('photo_unreadable')
    : error
      ? describeError(error)
      : null;

  return (
    <Dialog
      open={isOpen}
      onOpenChange={(open) => {
        if (!open && !isPending) onOpenChange(false);
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.photo_cropper_title()}</DialogTitle>
        </DialogHeader>
        <div className="flex flex-col items-center gap-4">
          <div
            dir="ltr"
            role="group"
            tabIndex={0}
            aria-label={m.photo_cropper_area_label()}
            aria-describedby={hintId}
            data-slot="photo-cropper-window"
            onKeyDown={nudge}
            onPointerDown={startPointer}
            onPointerMove={movePointer}
            onPointerUp={endPointer}
            onPointerCancel={endPointer}
            className={cn(
              'relative max-w-full touch-none overflow-hidden rounded-lg bg-container select-none',
              'cursor-grab outline-0 focus-visible:ring-2 focus-visible:ring-ring/50',
            )}
            style={{ width: viewport, height: viewport }}
          >
            <img
              ref={image}
              src={url}
              alt=""
              aria-hidden="true"
              draggable={false}
              data-slot="photo-cropper-image"
              onLoad={(event) => {
                const loaded = event.currentTarget;
                if (loaded.naturalWidth > 0 && loaded.naturalHeight > 0) {
                  setView(centredView(viewport, loaded.naturalWidth, loaded.naturalHeight));
                } else {
                  setIsUnreadable(true);
                }
              }}
              onError={() => setIsUnreadable(true)}
              className="absolute top-0 start-0 max-w-none origin-top-left"
              style={
                view && drawn
                  ? {
                      width: drawn.width,
                      height: drawn.height,
                      transform: `translate(${view.x}px, ${view.y}px)`,
                    }
                  : { opacity: 0 }
              }
            />
            {/* The circle the avatar will show, over a dimmed square. */}
            <div
              aria-hidden="true"
              className="pointer-events-none absolute inset-0 rounded-full shadow-[0_0_0_9999px_rgba(0,0,0,0.45)] ring-2 ring-white/70"
            />
            {view || isUnreadable ? null : (
              <div className="absolute inset-0 flex items-center justify-center">
                <Spinner className="text-accent" />
              </div>
            )}
          </div>
          <p id={hintId} className="sr-only">
            {m.photo_cropper_area_hint()}
          </p>
          <div className="flex w-full items-center gap-3">
            <MinusIcon aria-hidden="true" className="size-4 shrink-0 text-accent" />
            <Slider
              label={m.photo_cropper_zoom()}
              min={photoMinZoom}
              max={photoMaxZoom}
              step={photoZoomStep}
              largeStep={photoZoomLargeStep}
              disabled={!view}
              value={view?.zoom ?? photoMinZoom}
              onValueChange={(zoom) =>
                setView((current) => (current ? zoomTo(current, zoom) : current))
              }
            />
            <PlusIcon aria-hidden="true" className="size-4 shrink-0 text-accent" />
          </div>
          <div className="flex w-full items-center gap-3">
            <span className="flex-1 text-sm text-accent">{m.photo_cropper_preview()}</span>
            {previewSizes.map((size) => (
              <span
                key={size}
                dir="ltr"
                aria-hidden="true"
                data-slot="photo-cropper-preview"
                className="relative shrink-0 overflow-hidden rounded-full bg-container"
                style={{ width: size, height: size }}
              >
                {view && drawn ? (
                  <img
                    src={url}
                    alt=""
                    draggable={false}
                    className="absolute top-0 start-0 max-w-none origin-top-left"
                    style={{
                      width: (drawn.width * size) / viewport,
                      height: (drawn.height * size) / viewport,
                      transform: `translate(${(view.x * size) / viewport}px, ${(view.y * size) / viewport}px)`,
                    }}
                  />
                ) : null}
              </span>
            ))}
          </div>
          <FieldError className="w-full">{problem}</FieldError>
        </div>
        <DialogFooter className="justify-between">
          <Button variant="ghost" onClick={onChooseAnother} isDisabled={isPending}>
            {m.photo_cropper_choose_another()}
          </Button>
          <div className="flex flex-wrap justify-end gap-2">
            <Button onClick={() => onOpenChange(false)} isDisabled={isPending}>
              {m.common_cancel()}
            </Button>
            <Button
              variant="primary"
              isPending={isPending}
              isDisabled={!view}
              onClick={() => void save()}
            >
              {m.photo_cropper_save()}
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export { PhotoCropper };
