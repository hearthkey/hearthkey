import { Button, FieldDescription, Spinner } from '@/components/primitive';

/** A list to pick one principal from. */
export function Choices({
  options,
  chosen,
  onChoose,
  empty,
  isPending,
}: {
  options: { id: string; name: string; note?: string }[];
  chosen: string | undefined;
  onChoose: (option: { id: string; name: string }) => void;
  empty: string;
  isPending?: boolean;
}) {
  if (isPending) return <Spinner className="text-accent" />;
  if (options.length === 0) return <FieldDescription>{empty}</FieldDescription>;
  return (
    <ul className="max-h-56 space-y-1 overflow-y-auto rounded-md border border-border p-1">
      {options.map((option) => (
        <li key={option.id}>
          <Button
            isFullWidth
            variant={chosen === option.id ? 'primary' : 'ghost'}
            aria-pressed={chosen === option.id}
            className="justify-between"
            onClick={() => onChoose(option)}
          >
            <bdi className="truncate">{option.name}</bdi>
            {option.note ? (
              <bdi dir="ltr" className="truncate text-xs opacity-80">
                {option.note}
              </bdi>
            ) : null}
          </Button>
        </li>
      ))}
    </ul>
  );
}
