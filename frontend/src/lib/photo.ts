/**
 * The picture a person uploads for themselves (D05, M5.3).
 *
 * Nothing here is a security check. The server sniffs the bytes rather than
 * believing a content type, refuses anything over 5 MiB or 8,192 pixels on a
 * side, crops the square from the centre and re-encodes to JPEG on a white
 * ground whatever it receives. What the browser does is a preview and a
 * smaller upload: the crop the person chose, sent as a small JPEG so a phone
 * photo does not travel at full size, and a refusal of a file that is plainly
 * too big before it is read at all.
 */

/** `http.MaxBytesReader` caps the request body here (D05, P2 §4). */
export const photoMaxBytes = 5 * 1024 * 1024;

/**
 * The three types the server decodes. It decides by the bytes, so this list
 * only keeps the file picker tidy and catches the obvious refusal early;
 * anything that slips past is still answered `photo_type_unsupported`.
 */
export const photoTypes = ['image/jpeg', 'image/png', 'image/webp'] as const;

/** The `accept` attribute of the file input. */
export const photoAccept = photoTypes.join(',');

/** What the browser sends: the chosen square, never upscaled past this. */
export const photoUploadSize = 512;
export const photoUploadType = 'image/jpeg';
export const photoUploadQuality = 0.9;

export const photoMinZoom = 1;
export const photoMaxZoom = 4;
/** One step of the zoom slider, and of + or − on the keyboard. */
export const photoZoomStep = 0.1;
/** Page Up and Page Down on the zoom slider. */
export const photoZoomLargeStep = 0.5;
/** How far an arrow key nudges the picture, in viewport pixels. */
export const photoNudge = 8;

/**
 * The code the server would answer with, or null when there is nothing to
 * refuse. Only `size` and `type` are read, so a test needs no real file.
 */
export function photoFileProblem(
  file: Pick<File, 'size' | 'type'>,
): 'photo_too_large' | 'photo_type_unsupported' | null {
  if (file.size > photoMaxBytes) return 'photo_too_large';
  if (!(photoTypes as readonly string[]).includes(file.type)) return 'photo_type_unsupported';
  return null;
}

/**
 * Where the picture sits inside the square crop window. `x` and `y` are the
 * picture's top-left corner relative to the window's, in CSS pixels, and are
 * therefore zero or negative: the window is never uncovered.
 */
export interface CropView {
  /** The side of the square crop window, in CSS pixels. */
  viewport: number;
  naturalWidth: number;
  naturalHeight: number;
  zoom: number;
  x: number;
  y: number;
}

/** The scale at which the picture exactly covers the window. */
export function coverScale(view: CropView): number {
  if (view.naturalWidth <= 0 || view.naturalHeight <= 0) return 1;
  return Math.max(view.viewport / view.naturalWidth, view.viewport / view.naturalHeight);
}

/** The scale the picture is drawn at: covering, times the zoom. */
export function scaleOf(view: CropView): number {
  return coverScale(view) * view.zoom;
}

/** The picture's drawn size, in CSS pixels. */
export function drawnSize(view: CropView): { width: number; height: number } {
  const scale = scaleOf(view);
  return { width: view.naturalWidth * scale, height: view.naturalHeight * scale };
}

/** The same view with its corner pulled back inside the window's edges. */
export function clampView(view: CropView): CropView {
  const { width, height } = drawnSize(view);
  const x = Math.min(0, Math.max(view.viewport - width, view.x));
  const y = Math.min(0, Math.max(view.viewport - height, view.y));
  return { ...view, x, y };
}

/** A view of the whole picture, centred, at the smallest zoom. */
export function centredView(
  viewport: number,
  naturalWidth: number,
  naturalHeight: number,
): CropView {
  const view: CropView = {
    viewport,
    naturalWidth,
    naturalHeight,
    zoom: photoMinZoom,
    x: 0,
    y: 0,
  };
  const { width, height } = drawnSize(view);
  return clampView({ ...view, x: (viewport - width) / 2, y: (viewport - height) / 2 });
}

/**
 * Zooming holds whatever is at the centre of the window still, which is what
 * a slider, a pinch and the + key all want: the face stays where it was.
 */
export function zoomTo(view: CropView, zoom: number): CropView {
  const next = Math.min(photoMaxZoom, Math.max(photoMinZoom, zoom));
  const before = scaleOf(view);
  const after = scaleOf({ ...view, zoom: next });
  const centre = view.viewport / 2;
  return clampView({
    ...view,
    zoom: next,
    x: centre - ((centre - view.x) / before) * after,
    y: centre - ((centre - view.y) / before) * after,
  });
}

/** Dragging, or an arrow key: move the picture by so many window pixels. */
export function moveBy(view: CropView, dx: number, dy: number): CropView {
  return clampView({ ...view, x: view.x + dx, y: view.y + dy });
}

/** The square of the original the window shows, in the picture's own pixels. */
export function sourceRect(view: CropView): { x: number; y: number; size: number } {
  const scale = scaleOf(view);
  // `0 - x` rather than `-x`, so a window at the picture's own corner reads 0
  // and not the negative zero `-x` would give.
  return { x: (0 - view.x) / scale, y: (0 - view.y) / scale, size: view.viewport / scale };
}

/** The side of the JPEG the browser sends: the crop, never enlarged. */
export function uploadSide(view: CropView): number {
  return Math.max(1, Math.min(photoUploadSize, Math.round(sourceRect(view).size)));
}

/**
 * The crop as a JPEG, or null where the browser cannot draw one (no 2D
 * context, as in jsdom, or a `toBlob` that answers nothing). The caller then
 * sends the file as it was: the server crops and re-encodes regardless, so a
 * browser that cannot help only costs bandwidth.
 */
export async function cropToBlob(image: CanvasImageSource, view: CropView): Promise<Blob | null> {
  const canvas = document.createElement('canvas');
  const side = uploadSide(view);
  canvas.width = side;
  canvas.height = side;
  const context = canvas.getContext('2d');
  if (!context || typeof canvas.toBlob !== 'function') return null;
  // The server composites on white as well, so a transparent PNG crops to the
  // same picture here as the one that comes back.
  context.fillStyle = '#ffffff';
  context.fillRect(0, 0, side, side);
  context.imageSmoothingQuality = 'high';
  const source = sourceRect(view);
  context.drawImage(image, source.x, source.y, source.size, source.size, 0, 0, side, side);
  return new Promise<Blob | null>((resolve) => {
    canvas.toBlob((blob) => resolve(blob), photoUploadType, photoUploadQuality);
  });
}
