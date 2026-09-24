import { describe, expect, it } from 'vitest';
import {
  centredView,
  clampView,
  coverScale,
  moveBy,
  photoFileProblem,
  photoMaxBytes,
  photoMaxZoom,
  photoMinZoom,
  sourceRect,
  uploadSide,
  zoomTo,
} from './photo';
import type { CropView } from './photo';

/** A landscape picture in a 200-pixel window: it covers at 0.5. */
const landscape = (over: Partial<CropView> = {}): CropView => ({
  viewport: 200,
  naturalWidth: 800,
  naturalHeight: 400,
  zoom: 1,
  x: -100,
  y: 0,
  ...over,
});

describe('photoFileProblem', () => {
  it('refuses a file over the server cap before anything is sent', () => {
    expect(photoFileProblem({ size: 6 * 1024 * 1024, type: 'image/jpeg' })).toBe('photo_too_large');
    expect(photoFileProblem({ size: photoMaxBytes + 1, type: 'image/png' })).toBe(
      'photo_too_large',
    );
    expect(photoFileProblem({ size: photoMaxBytes, type: 'image/png' })).toBeNull();
  });

  it('refuses a type the server does not decode, and passes the three it does', () => {
    expect(photoFileProblem({ size: 10, type: 'image/gif' })).toBe('photo_type_unsupported');
    expect(photoFileProblem({ size: 10, type: 'image/svg+xml' })).toBe('photo_type_unsupported');
    expect(photoFileProblem({ size: 10, type: '' })).toBe('photo_type_unsupported');
    for (const type of ['image/jpeg', 'image/png', 'image/webp']) {
      expect(photoFileProblem({ size: 10, type })).toBeNull();
    }
  });

  it('reports the size first, since an oversized file is never read', () => {
    expect(photoFileProblem({ size: photoMaxBytes + 1, type: 'image/gif' })).toBe(
      'photo_too_large',
    );
  });
});

describe('the crop window', () => {
  it('covers the window at zoom 1, whichever side is short', () => {
    expect(coverScale(landscape())).toBe(0.5);
    expect(coverScale(landscape({ naturalWidth: 400, naturalHeight: 800 }))).toBe(0.5);
    // A picture smaller than the window is scaled up to fill it.
    expect(coverScale(landscape({ naturalWidth: 100, naturalHeight: 100 }))).toBe(2);
  });

  it('opens centred, with the whole of the short side showing', () => {
    const view = centredView(200, 800, 400);
    expect(view.zoom).toBe(photoMinZoom);
    expect(view.y).toBe(0);
    expect(view.x).toBe(-100);
  });

  it('never lets an edge of the window go uncovered', () => {
    expect(clampView(landscape({ x: 50 })).x).toBe(0);
    expect(clampView(landscape({ x: -1000 })).x).toBe(-200);
    expect(clampView(landscape({ y: -40 })).y).toBe(0);
  });

  it('moves by whole window pixels and stops at the edges', () => {
    expect(moveBy(landscape(), 20, 0).x).toBe(-80);
    expect(moveBy(landscape(), 1000, 0).x).toBe(0);
    expect(moveBy(landscape(), -1000, 0).x).toBe(-200);
    expect(moveBy(landscape(), 0, 30).y).toBe(0);
  });

  it('holds the centre of the window still while zooming', () => {
    const before = landscape();
    const after = zoomTo(before, 2);
    const centre = before.viewport / 2;
    // The point of the picture under the middle of the window is unmoved.
    expect((centre - after.x) / (0.5 * after.zoom)).toBeCloseTo((centre - before.x) / 0.5);
  });

  it('keeps the zoom inside its range', () => {
    expect(zoomTo(landscape(), 0.1).zoom).toBe(photoMinZoom);
    expect(zoomTo(landscape(), 99).zoom).toBe(photoMaxZoom);
  });

  it('reads the source square off the picture, in its own pixels', () => {
    expect(sourceRect(landscape())).toEqual({ x: 200, y: 0, size: 400 });
    // Zoomed in twice, the window shows half as much of the original.
    expect(sourceRect(zoomTo(landscape(), 2)).size).toBe(200);
  });

  it('sends the crop at its own size, never enlarged past the cap', () => {
    expect(uploadSide(landscape())).toBe(400);
    // A 4,000-pixel crop is sent at the cap; a tiny one at its own size.
    expect(uploadSide(landscape({ naturalWidth: 8000, naturalHeight: 4000 }))).toBe(512);
    expect(uploadSide(landscape({ naturalWidth: 120, naturalHeight: 80, x: 0 }))).toBe(80);
  });
});
