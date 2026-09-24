import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { DirectionProvider } from '@base-ui/react/direction-provider';
import { Gallery, useStoriesDirection } from './gallery/Gallery';
import { getLocale } from '../paraglide/runtime';
import '../styles.css';

document.documentElement.lang = getLocale();

/** The gallery's direction comes from its own toggle, not from a locale. */
function Stories() {
  const [direction, setDirection] = useStoriesDirection();
  return (
    <DirectionProvider direction={direction}>
      <Gallery direction={direction} onDirectionChange={setDirection} />
    </DirectionProvider>
  );
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Stories />
  </StrictMode>,
);
