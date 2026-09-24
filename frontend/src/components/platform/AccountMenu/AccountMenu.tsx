import { useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery } from '@tanstack/react-query';
import { CheckIcon, LogOutIcon, ShieldIcon, UserRoundIcon } from 'lucide-react';
import {
  Avatar,
  Badge,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/primitive';
import { ConfirmDialog } from '../ConfirmDialog';
import { accountQueryOptions, ApiError, logout } from '@/lib/api';
import { forgetSession } from '@/lib/guard';
import { localeNames, pickableLocales } from '@/lib/locale';
import { userLabel } from '@/lib/session';
import type { Session } from '@/lib/session';
import { m } from '@/paraglide/messages';
import { getLocale, setLocale } from '@/paraglide/runtime';
import type { Locale } from '@/paraglide/runtime';

/**
 * The account menu (M5.1): the photo, a link to the page and to its Security
 * section with a two-step badge, the language picker kept for speed, and
 * sign-out. Everything else that used to live here (change password, sign
 * out everywhere, server status) has a fuller home on `/account` now, or has
 * simply gone (D05).
 */
export function AccountMenu({ session }: { session: Session }) {
  const [retrying, setRetrying] = useState(false);
  const navigate = useNavigate();

  // Fetched here, not passed in, since the menu sits in the shell of every
  // signed-in page and the badge should be right wherever it is opened from.
  const account = useQuery(accountQueryOptions);
  const twoStepOn =
    !!account.data && (account.data.user.mfa.totp || account.data.user.mfa.passkeys > 0);

  /**
   * The server clears the cookie only when it has revoked the session, so a
   * failed request leaves this device signed in and the caller says so; the
   * signed-out screen would otherwise promise something that did not happen.
   * A 401 means the session is already gone and only the memory of it remains.
   */
  async function signOut() {
    try {
      await logout();
    } catch (e) {
      if (!(e instanceof ApiError && e.status === 401)) throw e;
    }
    forgetSession();
    await navigate({ to: '/login', search: {} });
  }

  const here = useMutation({ mutationFn: signOut, onError: () => setRetrying(true) });
  const name = userLabel(session.user);

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={m.account_menu_label({ name })}
          className="rounded-full outline-0 focus-visible:ring-2 focus-visible:ring-ring/50"
        >
          <Avatar name={name} photoUrl={session.user.photoUrl} />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="min-w-56">
          <DropdownMenuLabel>
            <div className="truncate font-medium text-foreground">
              <bdi>{name}</bdi>
            </div>
            <div className="truncate" dir="ltr">
              {session.user.email}
            </div>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuItem render={<Link to="/account" />}>
            <UserRoundIcon />
            {m.account_link()}
          </DropdownMenuItem>
          <DropdownMenuItem render={<Link to="/account" hash="security" />}>
            <ShieldIcon />
            {m.account_security_link()}
            {twoStepOn ? (
              <Badge variant="success" className="ms-auto">
                {m.account_two_step_badge()}
              </Badge>
            ) : null}
          </DropdownMenuItem>
          <LanguageMenu />
          <DropdownMenuSeparator />
          <DropdownMenuItem onClick={() => here.mutate()}>
            <LogOutIcon />
            {m.account_sign_out()}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <ConfirmDialog
        isOpen={retrying}
        onOpenChange={(o) => {
          if (o) return;
          here.reset();
          setRetrying(false);
        }}
        onConfirm={() => here.mutate()}
        title={m.account_sign_out_failed_title()}
        description={m.account_sign_out_failed_description()}
        confirmLabel={m.account_sign_out_retry()}
        variant="primary"
        isPending={here.isPending}
        error={here.error}
      />
    </>
  );
}

/**
 * The language picker. `setLocale` saves the choice under hearthkey.locale and
 * reloads the document, which is the right behaviour for a settings change: no
 * component has to subscribe to the locale, and the session restores itself on
 * load exactly as it does on any other page view.
 */
function LanguageMenu() {
  const current = getLocale();
  if (pickableLocales.length < 2) return null;
  return (
    <>
      <DropdownMenuSeparator />
      <DropdownMenuLabel>{m.account_language()}</DropdownMenuLabel>
      <DropdownMenuGroup>
        {pickableLocales.map((locale: Locale) => (
          <DropdownMenuItem
            key={locale}
            role="menuitemradio"
            aria-checked={locale === current}
            onClick={() => void setLocale(locale)}
          >
            {locale === current ? <CheckIcon /> : <span className="size-4" />}
            {localeNames[locale]}
          </DropdownMenuItem>
        ))}
      </DropdownMenuGroup>
    </>
  );
}
