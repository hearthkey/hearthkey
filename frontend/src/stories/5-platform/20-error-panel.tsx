import { ErrorPanel } from '@/components/platform';
import { ApiError } from '@/lib/api';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Error panel',
  description:
    "What a page shows when its loader or one of its queries fails and it has nothing more specific to say. This is the router's defaultErrorComponent: the sentence is worded from the error's code through the catalogue, never from the server's own message, Try again re-runs the loaders, and a 404-class code adds the way home, since retrying something that is not there rarely helps. Signed out the same panel sits inside an AuthPanel instead of the shell.",
};

export default function ErrorPanelStory() {
  return (
    <Stack className="gap-8">
      <Example label="A refusal the catalogue words" note="403 permission_denied">
        <ErrorPanel
          error={new ApiError(403, 'permission_denied', 'you do not have permission to do this')}
          onRetry={() => {}}
        />
      </Example>
      <Example label="Not there" note="404 project_not_found, so the way home is offered too">
        <ErrorPanel
          error={new ApiError(404, 'project_not_found', 'no such project')}
          onRetry={() => {}}
          home={<a href="#" />}
        />
      </Example>
      <Example label="A code this build has no sentence for" note="the code is shown in brackets">
        <ErrorPanel
          error={new ApiError(400, 'brand_new_code', 'something the server said in English')}
          onRetry={() => {}}
        />
      </Example>
      <Example label="Retrying" note="Try again is pending while the loaders run again">
        <ErrorPanel
          error={
            new ApiError(503, 'unavailable', 'temporarily unavailable', {
              reason: 'database',
            })
          }
          onRetry={() => {}}
          isRetrying
        />
      </Example>
    </Stack>
  );
}
