import { InfoIcon } from 'lucide-react';
import {
  Button,
  IconButton,
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/primitive';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Tooltip',
  description:
    'A hint on hover or focus, dark on light and light on dark, with an arrow. It opens after a short delay and instantly when moving between neighbours.',
};

export default function TooltipStory() {
  return (
    <Example label="Hover or focus">
      <Row>
        {(['top', 'bottom', 'left', 'right'] as const).map((side) => (
          <Tooltip key={side}>
            <TooltipTrigger render={<Button />}>{side}</TooltipTrigger>
            <TooltipContent side={side}>Shown on the {side}</TooltipContent>
          </Tooltip>
        ))}
        <Tooltip>
          <TooltipTrigger
            render={
              <IconButton variant="ghost-muted" size="sm" aria-label="About allow patterns" />
            }
          >
            <InfoIcon />
          </TooltipTrigger>
          <TooltipContent>
            A pattern is a key with * standing for any run of characters, slashes included.
          </TooltipContent>
        </Tooltip>
      </Row>
    </Example>
  );
}
