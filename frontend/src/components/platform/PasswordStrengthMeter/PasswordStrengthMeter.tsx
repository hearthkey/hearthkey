import { cn } from '@/lib/cn';

export type PasswordStrengthScore = 0 | 1 | 2 | 3 | 4;

/**
 * A rough, local estimate from length and character variety. The password
 * never leaves the field for this: it is a quiet hint, never a gate, and
 * never sent anywhere. The server's own policy is what actually decides
 * whether a password is accepted, worded by `password_weak` when it is not.
 */
export function passwordStrengthScore(password: string): PasswordStrengthScore {
  if (password.length === 0) return 0;
  const classes = [/[a-z]/, /[A-Z]/, /[0-9]/, /[^A-Za-z0-9]/].filter((re) =>
    re.test(password),
  ).length;
  let score = 0;
  if (password.length >= 8) score++;
  if (password.length >= 12) score++;
  if (classes >= 3) score++;
  return Math.min(score, 4) as PasswordStrengthScore;
}

function barColor(score: PasswordStrengthScore, filled: boolean) {
  if (!filled) return 'bg-foreground/10';
  return score <= 1 ? 'bg-danger' : score === 2 ? 'bg-warning' : 'bg-success';
}

const segments = [1, 2, 3, 4] as const;

/**
 * Four segments filled left to right beside a password field. Purely
 * visual and `aria-hidden`: the field's own error carries whatever the
 * server's policy actually requires.
 */
function PasswordStrengthMeter({ password, className }: { password: string; className?: string }) {
  const score = passwordStrengthScore(password);
  return (
    <div
      data-slot="password-strength-meter"
      aria-hidden="true"
      className={cn('mt-1.5 flex gap-1', className)}
    >
      {segments.map((n) => (
        <span key={n} className={cn('h-1 flex-1 rounded-full', barColor(score, n <= score))} />
      ))}
    </div>
  );
}

export { PasswordStrengthMeter };
