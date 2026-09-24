import { PencilIcon, RefreshCwIcon, Trash2Icon, XIcon } from 'lucide-react';
import { IconButton, Tooltip, TooltipContent, TooltipTrigger } from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Icon button',
  description:
    'A square button holding one icon. It requires an aria-label, which is also the tooltip text when one is wanted. Same variants and sizes as Button.',
};

const variants = ['primary', 'outline', 'ghost', 'ghost-muted', 'danger'] as const;
const sizes = ['xs', 'sm', 'md', 'lg'] as const;

export default function IconButtonStory() {
  return (
    <>
      <Example label="Variants">
        <Row>
          {variants.map((v) => (
            <IconButton key={v} variant={v} aria-label={v}>
              <PencilIcon />
            </IconButton>
          ))}
        </Row>
      </Example>
      <Example label="Sizes">
        <Row>
          {sizes.map((s) => (
            <IconButton key={s} size={s} aria-label="Close">
              <XIcon />
            </IconButton>
          ))}
        </Row>
      </Example>
      <Example
        label="A row's actions"
        note="ghost-muted xs, the way the identities table uses them."
      >
        <Row className="gap-1">
          <Tooltip>
            <TooltipTrigger
              render={<IconButton variant="ghost-muted" size="xs" aria-label="Edit" />}
            >
              <PencilIcon />
            </TooltipTrigger>
            <TooltipContent>Edit</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger
              render={<IconButton variant="ghost-muted" size="xs" aria-label="Rotate secret" />}
            >
              <RefreshCwIcon />
            </TooltipTrigger>
            <TooltipContent>Rotate secret</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger
              render={<IconButton variant="ghost-muted" size="xs" aria-label="Delete" />}
            >
              <Trash2Icon />
            </TooltipTrigger>
            <TooltipContent>Delete</TooltipContent>
          </Tooltip>
        </Row>
      </Example>
      <Example label="Pending and disabled">
        <Row>
          <IconButton aria-label="Rotate secret" isPending>
            <RefreshCwIcon />
          </IconButton>
          <IconButton aria-label="Delete" variant="danger" isDisabled>
            <Trash2Icon />
          </IconButton>
        </Row>
      </Example>
    </>
  );
}
