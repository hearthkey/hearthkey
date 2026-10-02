// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  overwriteGetLocale,
  overwriteSetLocale,
  setLocale as realSetLocale,
} from '@/paraglide/runtime';
import { fakeApi, renderApp, storedText } from '@/test/harness';
import type { FakeApi } from '@/test/harness';

async function openPage(api: FakeApi) {
  const app = renderApp(api, '/account');
  await screen.findByRole('heading', { name: 'Profile' });
  return app;
}

/** A file the picker accepts; only its size and type are ever looked at here. */
const picture = (bytes: number, name = 'face.jpg', type = 'image/jpeg') =>
  new File([new Uint8Array(bytes)], name, { type });

/** The hidden input the Upload photo button clicks. */
const photoInput = () => document.querySelector<HTMLInputElement>('input[type="file"]')!;

/**
 * jsdom fetches no images, so nothing ever fires `load` on the cropper's
 * picture and it would wait for a size forever. This is that load: the
 * natural size a browser would have read, and the event it would have sent.
 */
function loadCroppedPicture(naturalWidth = 900, naturalHeight = 600) {
  const image = document.querySelector<HTMLImageElement>('img[data-slot="photo-cropper-image"]')!;
  Object.defineProperty(image, 'naturalWidth', { value: naturalWidth, configurable: true });
  Object.defineProperty(image, 'naturalHeight', { value: naturalHeight, configurable: true });
  fireEvent.load(image);
  return image;
}

/**
 * A browser that can do WebAuthn. jsdom cannot, which is the environment the
 * "controls are absent" test wants; this is the other one, put back by
 * `unstubWebauthn` so nothing leaks into the next test.
 */
function stubWebauthn(create: ReturnType<typeof vi.fn>) {
  vi.stubGlobal('PublicKeyCredential', function PublicKeyCredential() {
    /* only its presence is read */
  });
  vi.stubGlobal(
    'navigator',
    Object.assign(Object.create(navigator), { credentials: { create, get: vi.fn() } }),
  );
}

const unstubWebauthn = () => vi.unstubAllGlobals();

/** Base64url of 37 bytes of authenticator data whose flags byte says the
 * credential is not backed up, which is what "This device only" reads. */
function authenticatorData(flags: number): string {
  const bytes = new Uint8Array(37);
  bytes[32] = flags;
  return btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '');
}

/** What a browser hands back: it serialises itself, as a current one does. */
const fakeCredential = () => ({
  toJSON: () => ({
    id: 'cred-1',
    rawId: 'Y3JlZC0x',
    type: 'public-key',
    authenticatorAttachment: 'platform',
    response: { clientDataJSON: 'e30', authenticatorData: authenticatorData(0x45) },
  }),
});

describe('account page', () => {
  it('shows the default error screen when the account fails to load', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/account', 403, 'permission_denied');
    renderApp(api, '/account');

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  it('says which organization manages an owned account, and nothing for an instance-level one', async () => {
    const owned = fakeApi({
      signedIn: true,
      session: { instanceRole: null, organization: { id: 'o1', slug: 'acme', name: 'Acme' } },
    });
    const first = await openPage(owned);
    const line = await screen.findByText(/^Managed by/);
    expect(line.closest('p')).toHaveTextContent(/^Managed by Acme\./);
    expect(within(line.closest('p')!).getByText('Acme').closest('bdi')).not.toBeNull();
    first.unmount();

    await openPage(fakeApi({ signedIn: true }));
    expect(screen.queryByText(/^Managed by/)).not.toBeInTheDocument();
  });

  it('shows all six sections as in-page anchors', async () => {
    await openPage(fakeApi({ signedIn: true }));
    const anchors: Record<string, string> = {
      Profile: '#profile',
      'Sign-in': '#sign-in',
      Security: '#security',
      Sessions: '#sessions',
      Preferences: '#preferences',
      'Your access': '#access',
    };
    for (const [label, href] of Object.entries(anchors)) {
      expect(screen.getByRole('link', { name: label })).toHaveAttribute('href', href);
    }
  });

  describe('profile', () => {
    it('saves changed names and reflects the new name in the shell', async () => {
      const api = fakeApi({ signedIn: true });
      await openPage(api);
      const user = userEvent.setup();
      const displayName = screen.getByLabelText(/^Display name/);
      await user.clear(displayName);
      await user.type(displayName, 'Countess');
      await user.click(screen.getByRole('button', { name: 'Save' }));

      await waitFor(() =>
        expect(api.find('PATCH', '/api/v1/account')).toEqual([
          expect.objectContaining({ body: { displayName: 'Countess' } }),
        ]),
      );
      expect(await screen.findByRole('button', { name: 'Account: Countess' })).toBeInTheDocument();
    });

    it('keeps Save disabled until something actually changes', async () => {
      await openPage(fakeApi({ signedIn: true }));
      expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    });

    it('offers to remove a photo only once one is set', async () => {
      const withPhoto = fakeApi({
        signedIn: true,
        session: { photoUrl: '/api/v1/users/u1/photo' },
      });
      await openPage(withPhoto);
      expect(screen.getByRole('button', { name: 'Remove' })).toBeInTheDocument();
    });

    it('draws initials when the photo the URL names is gone', async () => {
      const withPhoto = fakeApi({
        signedIn: true,
        session: { photoUrl: '/api/v1/users/u1/photo?v=1a2b3c4d' },
      });
      await openPage(withPhoto);
      // The Profile card's own avatar; the shell's top bar draws another.
      const holder = document.querySelector('[data-slot="account-photo-drop"]')!;
      // The photo was removed on another device, so its immutable URL 404s.
      fireEvent.error(holder.querySelector('img[data-slot="avatar"]')!);
      await waitFor(() => expect(holder.querySelector('img[data-slot="avatar"]')).toBeNull());
      expect(holder.querySelector('[data-slot="avatar"]')).toHaveTextContent('AL');
    });
  });

  describe('the photo cropper', () => {
    afterEach(() => overwriteGetLocale(() => 'en'));

    it('refuses a file larger than the server takes, before any request', async () => {
      const api = fakeApi({ signedIn: true });
      await openPage(api);
      const user = userEvent.setup();
      await user.upload(photoInput(), picture(6 * 1024 * 1024));

      expect(await screen.findByText('That image is larger than 5 MB.')).toBeInTheDocument();
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
      expect(api.find('PUT', '/api/v1/account/photo')).toHaveLength(0);
    });

    it('opens on a chosen file and uploads the crop as image bytes', async () => {
      const api = fakeApi({ signedIn: true });
      await openPage(api);
      const user = userEvent.setup();
      await user.upload(photoInput(), picture(2048));

      const dialog = await screen.findByRole('dialog');
      expect(within(dialog).getByText('Crop your photo')).toBeInTheDocument();
      loadCroppedPicture();
      await user.click(within(dialog).getByRole('button', { name: 'Save photo' }));

      await waitFor(() => expect(api.find('PUT', '/api/v1/account/photo')).toHaveLength(1));
      // The one call in the app whose body is bytes rather than JSON.
      const [call] = api.find('PUT', '/api/v1/account/photo');
      expect(call!.body).toBeInstanceOf(Blob);
      expect((call!.body as Blob).type).toBe('image/jpeg');
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    });

    it('opens when a file is dropped on the picture', async () => {
      await openPage(fakeApi({ signedIn: true }));
      const target = document.querySelector('[data-slot="account-photo-drop"]')!;
      fireEvent.drop(target, { dataTransfer: { files: [picture(2048)] } });
      expect(await screen.findByText('Crop your photo')).toBeInTheDocument();
    });

    it('moves with the arrow keys and zooms from the slider', async () => {
      await openPage(fakeApi({ signedIn: true }));
      const user = userEvent.setup();
      await user.upload(photoInput(), picture(2048));
      await screen.findByRole('dialog');
      const image = loadCroppedPicture(900, 600);

      // 900 × 600 covers a 256-pixel window at 0.4266…, so it opens 384 wide
      // and centred: 64 pixels of it hang off each side.
      expect(image.style.transform).toBe('translate(-64px, 0px)');
      const area = screen.getByRole('group', { name: 'Crop area' });
      area.focus();
      await user.keyboard('{ArrowRight}');
      expect(image.style.transform).toBe('translate(-56px, 0px)');
      // Down does nothing: the short side already fits exactly.
      await user.keyboard('{ArrowDown}');
      expect(image.style.transform).toBe('translate(-56px, 0px)');

      const before = image.style.width;
      const zoom = screen.getByRole('slider', { name: 'Zoom' });
      zoom.focus();
      await user.keyboard('{ArrowRight}');
      expect(parseFloat(image.style.width)).toBeGreaterThan(parseFloat(before));
    });

    it('shows the server refusal inside the dialog and stays open', async () => {
      const api = fakeApi({
        signedIn: true,
        account: { photoUploadError: 'photo_dimensions_too_large' },
      });
      await openPage(api);
      const user = userEvent.setup();
      await user.upload(photoInput(), picture(2048));
      const dialog = await screen.findByRole('dialog');
      loadCroppedPicture();
      await user.click(within(dialog).getByRole('button', { name: 'Save photo' }));

      expect(
        await within(dialog).findByText('That image is too large. Try a smaller one.'),
      ).toBeInTheDocument();
      expect(screen.getByRole('dialog')).toBeInTheDocument();
      expect(within(dialog).getByRole('button', { name: 'Save photo' })).toBeInTheDocument();
    });

    it('takes every word of the dialog from the catalogue', async () => {
      overwriteGetLocale(() => 'en-XA');
      renderApp(fakeApi({ signedIn: true }), '/account');
      // The Profile card is titled in the pseudolocale too, so the page is
      // found by the one thing on it that carries no words.
      await waitFor(() => expect(photoInput()).not.toBeNull());
      const user = userEvent.setup();
      await user.upload(photoInput(), picture(2048));
      const dialog = await screen.findByRole('dialog');
      loadCroppedPicture();
      const text = dialog.textContent ?? '';
      expect(text).toMatch(/\[[^\]]*[À-ӿ]/);
      expect(text).not.toContain('Crop your photo');
      expect(text).not.toContain('Save photo');
      expect(text).not.toContain('Choose another');
    });
  });

  describe('sign-in', () => {
    it('shows the pending email banner and cancels it', async () => {
      const api = fakeApi({
        signedIn: true,
        account: {
          pendingEmail: { email: 'ada@newdomain.example', expiresAt: '2026-09-13T10:00:00.000Z' },
        },
      });
      await openPage(api);
      expect(screen.getByText('ada@newdomain.example')).toBeInTheDocument();
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'Cancel change' }));
      await waitFor(() => expect(api.find('DELETE', '/api/v1/account/email')).toHaveLength(1));
      await waitFor(() =>
        expect(screen.queryByText('ada@newdomain.example')).not.toBeInTheDocument(),
      );
    });

    it('changes the email with the current password', async () => {
      const api = fakeApi({ signedIn: true });
      await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getAllByRole('button', { name: 'Change…' })[0]);
      const dialog = await screen.findByRole('dialog', { name: 'Change your email' });
      await user.type(within(dialog).getByLabelText('New email'), 'ada@newdomain.example');
      await user.type(within(dialog).getByLabelText('Current password'), 'correct horse battery');
      await user.click(within(dialog).getByRole('button', { name: 'Send confirmation link' }));

      await waitFor(() => expect(api.find('POST', '/api/v1/account/email')).toHaveLength(1));
      expect(await screen.findByText('ada@newdomain.example')).toBeInTheDocument();
    });

    it('reads the email as text with no button when mail is not configured', async () => {
      await openPage(fakeApi({ signedIn: true, account: { mailConfigured: false } }));
      expect(
        await screen.findByText('Ask an administrator to change your email.'),
      ).toBeInTheDocument();
    });

    it('changes the password, clearing the dialog on every close', async () => {
      const api = fakeApi({ signedIn: true });
      await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getAllByRole('button', { name: 'Change…' })[1]);
      let dialog = await screen.findByRole('dialog', { name: 'Change password' });
      await user.type(within(dialog).getByLabelText('Current password'), 'correct horse battery');
      await user.type(within(dialog).getByLabelText(/^New password/), 'new password 1');
      await user.type(within(dialog).getByLabelText('Confirm new password'), 'new password 1');
      await user.click(within(dialog).getByRole('button', { name: 'Change password' }));
      await within(dialog).findByText(
        'Password changed. Your other sessions have been signed out.',
      );
      await user.click(within(dialog).getByRole('button', { name: 'Done' }));
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

      await user.click(screen.getAllByRole('button', { name: 'Change…' })[1]);
      dialog = await screen.findByRole('dialog', { name: 'Change password' });
      expect(within(dialog).getByLabelText('Current password')).toHaveValue('');
    });
  });

  describe('security', () => {
    const enrolled = () => ({
      signedIn: true as const,
      mfa: {
        totp: { confirmedAt: '2026-09-12T10:00:00.000Z', lastUsedAt: '2026-09-19T10:00:00.000Z' },
        passkeys: [
          { id: 'pk-1', name: 'ThinkPad', synced: false, lastUsedAt: '2026-09-20T09:58:00.000Z' },
          { id: 'pk-2', name: 'iCloud Keychain', synced: true },
        ],
        recoveryCodesRemaining: 8,
      },
    });

    it('lists the authenticator, the passkeys and the codes left', async () => {
      await openPage(fakeApi(enrolled()));
      expect(screen.getByText('Two-step verification is on')).toBeInTheDocument();
      expect(screen.getByText('Authenticator app')).toBeInTheDocument();
      expect(screen.getByText(/^Added .* · last used/)).toBeInTheDocument();
      expect(screen.getByText('ThinkPad')).toBeInTheDocument();
      expect(screen.getByText('This device only')).toBeInTheDocument();
      expect(screen.getByText('iCloud Keychain')).toBeInTheDocument();
      expect(screen.getByText('Synced')).toBeInTheDocument();
      expect(screen.getByText('never used')).toBeInTheDocument();
      expect(screen.getByText('8 of 10 left')).toBeInTheDocument();
    });

    it('offers to set one up, with no codes yet, when nothing is enrolled', async () => {
      await openPage(fakeApi({ signedIn: true }));
      expect(screen.queryByText('Two-step verification is on')).not.toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Set up…' })).toBeInTheDocument();
      expect(
        screen.getByText('You get ten of them when you add your first step.'),
      ).toBeInTheDocument();
      // Nothing to recover yet, so there is nothing to regenerate either.
      expect(screen.queryByRole('button', { name: 'Make new codes…' })).not.toBeInTheDocument();
    });

    it('greys the passkeys row with the reason when the server has them off', async () => {
      await openPage(fakeApi({ signedIn: true, mfa: { passkeysAvailable: false } }));
      expect(
        screen.getByText('Needs HTTPS and a public URL to be set on this server.'),
      ).toBeInTheDocument();
      expect(screen.queryByRole('button', { name: /Add passkey/ })).not.toBeInTheDocument();
    });

    it('leaves out the passkey control where the browser cannot do WebAuthn', async () => {
      // jsdom has no WebAuthn, so this is the untouched environment: the
      // control is absent rather than present and broken.
      expect(window.PublicKeyCredential).toBeUndefined();
      await openPage(fakeApi(enrolled()));
      expect(screen.queryByRole('button', { name: /Add passkey/ })).not.toBeInTheDocument();
      // The passkeys themselves are still listed and still removable: taking
      // one away needs no authenticator.
      expect(screen.getByText('ThinkPad')).toBeInTheDocument();
    });

    it('sets up an authenticator, shows the codes once, and caches neither', async () => {
      const api = fakeApi({ signedIn: true });
      const app = await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'Set up…' }));

      const dialog = await screen.findByRole('dialog', { name: 'Set up an authenticator app' });
      // The QR code is drawn here from the URI; the server renders no image.
      expect(
        within(dialog).getByRole('img', { name: 'QR code for your authenticator app' }),
      ).toBeInTheDocument();
      expect(within(dialog).getByText(/JBSW Y3DP/)).toBeInTheDocument();

      const code = within(dialog).getByLabelText(/Enter the 6-digit code/);
      expect(code).toHaveAttribute('inputmode', 'numeric');
      expect(code).toHaveAttribute('autocomplete', 'one-time-code');
      expect(code).toHaveAttribute('dir', 'ltr');

      await user.type(code, '000000');
      await user.click(within(dialog).getByRole('button', { name: 'Turn on' }));
      await within(dialog).findByText(/That code is not right/);

      await user.clear(code);
      await user.type(code, '492031');
      await user.click(within(dialog).getByRole('button', { name: 'Turn on' }));

      const codes = await screen.findByRole('dialog', { name: 'Save your recovery codes' });
      expect(within(codes).getByText('c0k2-m9qx-c4vd-8rt0')).toBeInTheDocument();
      // Done waits for the person to say they have them.
      expect(within(codes).getByRole('button', { name: 'Done' })).toBeDisabled();
      await user.click(within(codes).getByRole('checkbox', { name: 'I have saved these codes' }));
      await user.click(within(codes).getByRole('button', { name: 'Done' }));
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());

      // Acceptance: neither the secret nor a code is anywhere a later page
      // could read it back.
      const cached = JSON.stringify([
        app.queryClient
          .getQueryCache()
          .getAll()
          .map((q) => q.state.data),
        app.queryClient
          .getMutationCache()
          .getAll()
          .map((mut) => mut.state.data),
      ]);
      expect(cached).not.toContain('JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E');
      expect(cached).not.toContain('c0k2-m9qx-c4vd-8rt0');
      // Nor in storage, the address bar or what the router remembers of it.
      // The secret and the codes are held to the same rule: everything this
      // browser put away, as one string, holds neither of them.
      expect(storedText()).not.toContain('JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E');
      expect(storedText()).not.toContain('c0k2-');
      expect(app.location().href).toBe('/account');
      expect(JSON.stringify(app.location().state)).not.toContain(
        'JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E',
      );
      expect(JSON.stringify(app.location().state)).not.toContain('c0k2-');
      expect(screen.getByText('10 of 10 left')).toBeInTheDocument();
    });

    it('asks before closing the codes dialog without the checkbox', async () => {
      const api = fakeApi({
        signedIn: true,
        mfa: { totp: { confirmedAt: '2026-09-12T10:00:00.000Z', lastUsedAt: null } },
      });
      await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'Make new codes…' }));
      await user.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', {
          name: 'Make new codes',
        }),
      );
      const codes = await screen.findByRole('dialog', { name: 'Save your recovery codes' });
      await user.click(within(codes).getByRole('button', { name: 'Close' }));

      const confirm = await screen.findByRole('alertdialog', { name: 'Close without saving?' });
      expect(within(confirm).getByText('You can make new codes later.')).toBeInTheDocument();
      await user.click(within(confirm).getByRole('button', { name: 'Close anyway' }));
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    });

    it('raises step-up once and finishes the action without asking again', async () => {
      const api = fakeApi({
        signedIn: true,
        mfa: {
          totp: { confirmedAt: '2026-09-12T10:00:00.000Z', lastUsedAt: null },
          stepUpRequired: true,
        },
      });
      await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'Remove' }));
      await user.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Remove' }),
      );

      const stepUp = await screen.findByRole('dialog', { name: "Confirm it's you" });
      expect(
        within(stepUp).getByText('You are about to remove your authenticator app.'),
      ).toBeInTheDocument();
      await user.type(within(stepUp).getByLabelText('Password'), 'correct horse battery');
      await user.type(within(stepUp).getByLabelText('Code from your authenticator app'), '492031');
      await user.click(within(stepUp).getByRole('button', { name: 'Confirm' }));

      // The person clicked Remove once; the action ran twice, refused and then
      // through, with no second trip to the row.
      await waitFor(() => expect(api.find('DELETE', '/api/v1/account/mfa/totp')).toHaveLength(2));
      expect(api.mfa.totp).toBeNull();
      await waitFor(() =>
        expect(screen.getByRole('button', { name: 'Set up…' })).toBeInTheDocument(),
      );
    });

    it('leaves everything alone, and words no failure, when step-up is cancelled', async () => {
      const api = fakeApi({
        signedIn: true,
        mfa: {
          totp: { confirmedAt: '2026-09-12T10:00:00.000Z', lastUsedAt: null },
          stepUpRequired: true,
        },
      });
      await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'Remove' }));
      await user.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Remove' }),
      );
      const stepUp = await screen.findByRole('dialog', { name: "Confirm it's you" });
      await user.click(within(stepUp).getByRole('button', { name: 'Cancel' }));

      await waitFor(() =>
        expect(screen.queryByRole('dialog', { name: "Confirm it's you" })).not.toBeInTheDocument(),
      );
      expect(api.mfa.totp).not.toBeNull();
      // Saying no is not a failure, so nothing is worded as one.
      expect(screen.queryByText(/Confirm it is you/)).not.toBeInTheDocument();
      expect(api.find('DELETE', '/api/v1/account/mfa/totp')).toHaveLength(1);
    });

    it('adds a passkey, and says so plainly when the prompt is dismissed', async () => {
      const api = fakeApi({ signedIn: true });
      const app = await openPage(api);
      const create = vi.fn();
      stubWebauthn(create);
      try {
        // The first attempt is the person dismissing their browser's prompt.
        create.mockRejectedValueOnce(new DOMException('no', 'NotAllowedError'));
        create.mockResolvedValueOnce(fakeCredential());
        // Rendered again so the card sees the stubbed browser.
        app.unmount();
        await openPage(api);
        const user = userEvent.setup();
        await user.click(screen.getByRole('button', { name: /Add passkey/ }));

        const dialog = await screen.findByRole('dialog', { name: 'Add a passkey' });
        await within(dialog).findByText('That did not work. Nothing was added.');
        await user.click(within(dialog).getByRole('button', { name: 'Try again' }));

        const naming = await screen.findByRole('dialog', { name: 'Name this passkey' });
        expect(within(naming).getByLabelText('Name')).toHaveValue('This device');
        expect(within(naming).getByText('This device only')).toBeInTheDocument();
        await user.click(within(naming).getByRole('button', { name: 'Save' }));

        await waitFor(() => expect(api.find('POST', '/api/v1/account/passkeys')).toHaveLength(1));
        expect(api.mfa.passkeys.map((k) => k.name)).toEqual(['This device']);
        // The first passkey earns the ten codes, shown here and only here.
        await screen.findByRole('dialog', { name: 'Save your recovery codes' });
      } finally {
        unstubWebauthn();
      }
    });

    it('renames and removes a passkey', async () => {
      const api = fakeApi(enrolled());
      await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'Actions for ThinkPad' }));
      await screen.findByRole('menu');
      await user.click(screen.getByRole('menuitem', { name: 'Rename…' }));

      const rename = await screen.findByRole('dialog', { name: 'Rename this passkey' });
      const field = within(rename).getByLabelText('Name');
      await user.clear(field);
      await user.type(field, 'Work laptop');
      await user.click(within(rename).getByRole('button', { name: 'Save' }));
      await waitFor(() =>
        expect(api.find('PATCH', '/api/v1/account/passkeys/pk-1')).toHaveLength(1),
      );
      expect(await screen.findByText('Work laptop')).toBeInTheDocument();

      await user.click(screen.getByRole('button', { name: 'Actions for Work laptop' }));
      await screen.findByRole('menu');
      await user.click(screen.getByRole('menuitem', { name: 'Remove' }));
      await user.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Remove' }),
      );
      await waitFor(() =>
        expect(api.find('DELETE', '/api/v1/account/passkeys/pk-1')).toHaveLength(1),
      );
      await waitFor(() => expect(screen.queryByText('Work laptop')).not.toBeInTheDocument());
    });
  });

  describe('sessions', () => {
    it('exposes no token, and removes a revoked row without reloading', async () => {
      const api = fakeApi({
        signedIn: true,
        account: {
          sessions: [
            {
              id: 'sess-1',
              kind: 'browser',
              label: '',
              userAgent: 'Mozilla/5.0 (X11; Linux x86_64) Firefox/128.0',
              createdFrom: '10.0.0.23',
              authMethods: ['passkey'],
              current: true,
              createdAt: '2026-09-12T09:00:00.000Z',
              lastUsedAt: '2026-09-12T10:00:00.000Z',
              expiresAt: '2026-10-12T10:00:00.000Z',
            },
            {
              id: 'sess-2',
              kind: 'browser',
              label: '',
              userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5) Version/17.5 Safari/605.1.15',
              createdFrom: '10.0.0.41',
              authMethods: ['pwd', 'otp'],
              createdAt: '2026-09-18T09:00:00.000Z',
              lastUsedAt: '2026-09-19T09:00:00.000Z',
              expiresAt: '2026-10-12T10:00:00.000Z',
            },
          ],
        },
      });
      const app = await openPage(api);
      await screen.findByText('Firefox on Linux');
      expect(document.body.textContent).not.toMatch(/hk[a-z]_/);

      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'Sign out' }));
      await waitFor(() =>
        expect(api.find('DELETE', '/api/v1/account/sessions/sess-2')).toHaveLength(1),
      );
      await waitFor(() => expect(screen.queryByText('Safari on iPhone')).not.toBeInTheDocument());
      expect(app.location().pathname).toBe('/account');
    });

    it('signs out everywhere else behind a confirmation', async () => {
      const api = fakeApi({
        signedIn: true,
        account: {
          sessions: [
            {
              id: 'sess-1',
              kind: 'browser',
              label: '',
              userAgent: 'Mozilla/5.0 (X11; Linux x86_64) Firefox/128.0',
              createdFrom: '10.0.0.23',
              authMethods: ['pwd'],
              current: true,
              createdAt: '2026-09-12T09:00:00.000Z',
              lastUsedAt: '2026-09-12T10:00:00.000Z',
              expiresAt: '2026-10-12T10:00:00.000Z',
            },
            {
              id: 'sess-2',
              kind: 'cli',
              label: 'erik@thinkpad',
              userAgent: 'hearthkey-cli/1.0',
              createdFrom: '10.0.0.23',
              authMethods: ['pwd'],
              createdAt: '2026-09-12T09:00:00.000Z',
              lastUsedAt: '2026-09-12T09:01:00.000Z',
              expiresAt: '2026-10-12T10:00:00.000Z',
            },
          ],
        },
      });
      await openPage(api);
      await screen.findByText('Firefox on Linux');
      expect(screen.getByText('CLI')).toBeInTheDocument();
      expect(screen.getByText('erik@thinkpad')).toBeInTheDocument();
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'Sign out everywhere else' }));
      const dialog = await screen.findByRole('alertdialog');
      await user.click(within(dialog).getByRole('button', { name: 'Sign out everywhere else' }));
      await waitFor(() =>
        expect(api.find('POST', '/api/v1/account/sessions:revoke-others')).toHaveLength(1),
      );
      expect(api.account.sessions).toHaveLength(1);
    });
  });

  describe('preferences', () => {
    it('persists a language change across a fresh session in a new fakeApi instance', async () => {
      const api = fakeApi({ signedIn: true });
      await openPage(api);
      const user = userEvent.setup();
      await user.selectOptions(screen.getByLabelText('Language'), 'Pseudolocale');
      await waitFor(() =>
        expect(api.find('PATCH', '/api/v1/account')).toEqual([
          expect.objectContaining({ body: { locale: 'en-XA' } }),
        ]),
      );
      expect(api.account.locale).toBe('en-XA');

      // A brand new browser, nothing remembered locally, against a server
      // that already recorded the choice: `restoreSession` applies it.
      const calls: string[] = [];
      overwriteSetLocale((locale) => {
        calls.push(locale);
      });
      try {
        const fresh = fakeApi({ signedIn: true, account: { locale: 'en-XA' } });
        renderApp(fresh, '/account');
        await waitFor(() => expect(calls).toContain('en-XA'));
      } finally {
        overwriteSetLocale(realSetLocale);
      }
    });
  });

  describe('your access', () => {
    it('shows projects with their roles and groups that reach nothing yet', async () => {
      const api = fakeApi({
        signedIn: true,
        account: {
          groups: [
            { id: 'g1', slug: 'platform', name: 'Platform' },
            { id: 'g2', slug: 'ops', name: 'Ops' },
          ],
          projects: [
            {
              id: 'p1',
              slug: 'homelab',
              name: 'Homelab',
              viaGroups: [],
              roles: [{ role: 'admin', temporaryAccessEndTime: null }],
            },
            {
              id: 'p2',
              slug: 'platform',
              name: 'Platform',
              viaGroups: ['platform'],
              roles: [{ role: 'member', temporaryAccessEndTime: '2026-09-20T18:00:00.000Z' }],
            },
          ],
        },
      });
      await openPage(api);
      expect(screen.getByText('Homelab')).toBeInTheDocument();
      expect(screen.getByText('Admin')).toBeInTheDocument();
      expect(screen.getByText('Direct')).toBeInTheDocument();
      expect(screen.getByText('Developer')).toBeInTheDocument();
      expect(screen.getByText(/until \d/)).toBeInTheDocument();
      expect(screen.getByText('Via platform')).toBeInTheDocument();
      expect(screen.getByText('Ops')).toBeInTheDocument();
      expect(screen.getByText('Reaches no projects yet')).toBeInTheDocument();
    });

    it('badges an instance admin', async () => {
      await openPage(fakeApi({ signedIn: true, session: { instanceRole: 'admin' } }));
      expect(screen.getByText('Instance admin')).toBeInTheDocument();
    });
  });
});
