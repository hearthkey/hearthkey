import { useState } from 'react';
import { Button } from '@/components/primitive';
import { PhotoCropper } from '@/components/platform';
import { ApiError } from '@/lib/api';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Photo cropper',
  description:
    'The square crop of a photo: drag or the arrow keys move it, the slider or + and − zoom, and the three round previews are the sizes an avatar is drawn at. The caller owns the upload, so the dialog only knows isPending and error and stays open on a refusal.',
};

/**
 * A picture to crop, drawn here rather than fetched: a story talks to
 * nothing. Landscape, so there is something to move sideways.
 */
function samplePhoto(): Promise<File> {
  const canvas = document.createElement('canvas');
  canvas.width = 640;
  canvas.height = 420;
  const context = canvas.getContext('2d')!;
  const sky = context.createLinearGradient(0, 0, 0, 420);
  sky.addColorStop(0, '#5b7fa6');
  sky.addColorStop(1, '#c9b8a4');
  context.fillStyle = sky;
  context.fillRect(0, 0, 640, 420);
  context.fillStyle = '#8a9a86';
  context.fillRect(0, 300, 640, 120);
  context.fillStyle = '#e6c9ae';
  context.beginPath();
  context.arc(330, 210, 70, 0, Math.PI * 2);
  context.fill();
  context.fillStyle = '#44515e';
  context.beginPath();
  context.ellipse(330, 420, 150, 130, 0, Math.PI, 0);
  context.fill();
  return new Promise((resolve) => {
    canvas.toBlob(
      (blob) => resolve(new File([blob!], 'sample.jpg', { type: 'image/jpeg' })),
      'image/jpeg',
      0.9,
    );
  });
}

function Demo({ label, fails }: { label: string; fails?: string }) {
  const [file, setFile] = useState<File | null>(null);
  const [isPending, setIsPending] = useState(false);
  const [error, setError] = useState<unknown>(undefined);

  async function open() {
    setError(undefined);
    setFile(await samplePhoto());
  }

  return (
    <>
      <Button onClick={() => void open()}>{label}</Button>
      {file ? (
        <PhotoCropper
          file={file}
          isOpen
          onOpenChange={(isOpen) => !isOpen && setFile(null)}
          isPending={isPending}
          error={error}
          onSave={() => {
            setIsPending(true);
            setError(undefined);
            setTimeout(() => {
              setIsPending(false);
              if (fails) setError(new ApiError(400, fails, 'refused'));
              else setFile(null);
            }, 800);
          }}
          onChooseAnother={() => void open()}
        />
      ) : null}
    </>
  );
}

export default function PhotoCropperStory() {
  return (
    <Example label="Crop a photo" note="the upload takes under a second to answer.">
      <Row>
        <Demo label="Crop" />
        <Demo label="Crop, refused" fails="photo_dimensions_too_large" />
      </Row>
    </Example>
  );
}
