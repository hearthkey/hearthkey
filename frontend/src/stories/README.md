# The stories directory

Development fixtures for the component gallery, served by `pnpm dev` at
`http://localhost:5173/stories/` and reachable from the Development group in the app's left
navigation. Nothing here is part of a release: the production build takes `index.html` alone,
so `stories/index.html` and everything under this directory stay out of `dist/`.

A story is a small React component showing one thing from the library, rendered through the
real stylesheet and the real components, so what a story shows is what a page would show. It
talks to no server; anything asynchronous is faked in the story with a timer.

## The format

There is no story manifest. A file is a story, and everything the gallery needs comes from
the file itself.

```tsx
import { Button } from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Button',
  description: 'Five variants and four sizes. Outline is the default.',
};

export default function ButtonStory() {
  return (
    <Example label="Variants">
      <Row>
        <Button variant="primary">primary</Button>
        <Button>outline</Button>
      </Row>
    </Example>
  );
}
```

- **Group** is the directory. `4-overlays/` becomes "Overlays" in the sidebar.
- **Name** is `story.name`. Without one, the file name is used, title-cased.
- **Description** is `story.description`. It says what the story shows and names the props
  it exercises, in a sentence or two.
- **Order** comes from the numeric prefix on directories and file names. `2-` sorts before
  `10-`. The prefix is dropped from the display name and from the URL, so
  `4-overlays/3-sheet.tsx` is `#/overlays/sheet`.

The gallery finds files matching `src/stories/<digits>-<group>/<digits>-<name>.tsx`. Its own
files under `gallery/` have no prefix and are never listed. `gallery/helpers.tsx` has
`Example` (a labelled panel), `Row` and `Stack`.

## The groups

| Group           | Holds                                                                                                                  |
| --------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `0-foundations` | the colour tokens and the type scale                                                                                   |
| `1-buttons`     | Button, IconButton, the copy buttons                                                                                   |
| `2-forms`       | Input, TextArea, Field and its parts, SecretField, Select, Checkbox, SegmentedControl, Switch, RadioGroup, ColorPicker |
| `3-display`     | Badge, Table, Tabs, Avatar, Breadcrumb, KeyName, Spinner, Separator, Icon                                              |
| `4-overlays`    | Dialog, AlertDialog, Sheet, DropdownMenu, Tooltip                                                                      |
| `5-platform`    | PageHeader, ConfirmDialog, CopyBox, StatusCard, AuthPanel, Ember                                                       |

## Viewing

The top bar picks a width for the frame: full, a side panel's width, or a phone's, and a
reading direction, LTR or RTL. Both are remembered. The direction switch sets `dir` on the
document as well as on the preview, so popups and sheets, which render through a portal,
follow it too. Colours follow the OS colour scheme, the same as the app; there is no
toggle. Vite reloads a story as it is saved.

**Check every component in RTL before committing.** Flip the switch and look: nothing
should sit against the wrong edge, no icon that depicts an object should be mirrored, and
no arrow or chevron should point the wrong way. The lint rule catches a physical utility;
only a person catches a layout that is technically logical and still reads wrong.

## Adding one

Drop a file in a group directory; it appears in the sidebar on the next reload. A story
earns its place by being the smallest example that shows the thing. Prefer adding one to a
group over growing an existing story past a screenful, and add a group when a component
belongs to none of these. A new component in `src/components` gets a story in the same
commit.
