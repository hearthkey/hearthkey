// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  overwriteGetLocale,
  overwriteSetLocale,
  setLocale as realSetLocale,
} from '@/paraglide/runtime'
import { fakeApi, renderApp, type FakeApi } from '@/test/harness'

async function openPage(api: FakeApi) {
  const app = renderApp(api, '/account')
  await screen.findByRole('heading', { name: 'Profile' })
  return app
}

/** A file the picker accepts; only its size and type are ever looked at here. */
const picture = (bytes: number, name = 'face.jpg', type = 'image/jpeg') =>
  new File([new Uint8Array(bytes)], name, { type })

/** The hidden input the Upload photo button clicks. */
const photoInput = () => document.querySelector<HTMLInputElement>('input[type="file"]')!

/**
 * jsdom fetches no images, so nothing ever fires `load` on the cropper's
 * picture and it would wait for a size forever. This is that load: the
 * natural size a browser would have read, and the event it would have sent.
 */
function loadCroppedPicture(naturalWidth = 900, naturalHeight = 600) {
  const image = document.querySelector<HTMLImageElement>('img[data-slot="photo-cropper-image"]')!
  Object.defineProperty(image, 'naturalWidth', { value: naturalWidth, configurable: true })
  Object.defineProperty(image, 'naturalHeight', { value: naturalHeight, configurable: true })
  fireEvent.load(image)
  return image
}

describe('account page', () => {
  it('shows all six sections as in-page anchors', async () => {
    await openPage(fakeApi({ signedIn: true }))
    const anchors: Record<string, string> = {
      Profile: '#profile',
      'Sign-in': '#sign-in',
      Security: '#security',
      Sessions: '#sessions',
      Preferences: '#preferences',
      'Your access': '#access',
    }
    for (const [label, href] of Object.entries(anchors)) {
      expect(screen.getByRole('link', { name: label })).toHaveAttribute('href', href)
    }
  })

  describe('profile', () => {
    it('saves changed names and reflects the new name in the shell', async () => {
      const api = fakeApi({ signedIn: true })
      await openPage(api)
      const user = userEvent.setup()
      const displayName = screen.getByLabelText(/^Display name/)
      await user.clear(displayName)
      await user.type(displayName, 'Countess')
      await user.click(screen.getByRole('button', { name: 'Save' }))

      await waitFor(() =>
        expect(api.find('PATCH', '/api/v1/account')).toEqual([
          expect.objectContaining({ body: { displayName: 'Countess' } }),
        ]),
      )
      expect(await screen.findByRole('button', { name: 'Account: Countess' })).toBeInTheDocument()
    })

    it('keeps Save disabled until something actually changes', async () => {
      await openPage(fakeApi({ signedIn: true }))
      expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()
    })

    it('offers to remove a photo only once one is set', async () => {
      const withPhoto = fakeApi({ signedIn: true, session: { photoUrl: '/api/v1/users/u1/photo' } })
      await openPage(withPhoto)
      expect(screen.getByRole('button', { name: 'Remove' })).toBeInTheDocument()
    })

    it('draws initials when the photo the URL names is gone', async () => {
      const withPhoto = fakeApi({
        signedIn: true,
        session: { photoUrl: '/api/v1/users/u1/photo?v=1a2b3c4d' },
      })
      await openPage(withPhoto)
      // The Profile card's own avatar; the shell's top bar draws another.
      const holder = document.querySelector('[data-slot="account-photo-drop"]')!
      // The photo was removed on another device, so its immutable URL 404s.
      fireEvent.error(holder.querySelector('img[data-slot="avatar"]')!)
      await waitFor(() => expect(holder.querySelector('img[data-slot="avatar"]')).toBeNull())
      expect(holder.querySelector('[data-slot="avatar"]')).toHaveTextContent('AL')
    })
  })

  describe('the photo cropper', () => {
    afterEach(() => overwriteGetLocale(() => 'en'))

    it('refuses a file larger than the server takes, before any request', async () => {
      const api = fakeApi({ signedIn: true })
      await openPage(api)
      const user = userEvent.setup()
      await user.upload(photoInput(), picture(6 * 1024 * 1024))

      expect(await screen.findByText('That image is larger than 5 MB.')).toBeInTheDocument()
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
      expect(api.find('PUT', '/api/v1/account/photo')).toHaveLength(0)
    })

    it('opens on a chosen file and uploads the crop as image bytes', async () => {
      const api = fakeApi({ signedIn: true })
      await openPage(api)
      const user = userEvent.setup()
      await user.upload(photoInput(), picture(2048))

      const dialog = await screen.findByRole('dialog')
      expect(within(dialog).getByText('Crop your photo')).toBeInTheDocument()
      loadCroppedPicture()
      await user.click(within(dialog).getByRole('button', { name: 'Save photo' }))

      await waitFor(() => expect(api.find('PUT', '/api/v1/account/photo')).toHaveLength(1))
      // The one call in the app whose body is bytes rather than JSON (P2 §4).
      const [call] = api.find('PUT', '/api/v1/account/photo')
      expect(call!.body).toBeInstanceOf(Blob)
      expect((call!.body as Blob).type).toBe('image/jpeg')
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    })

    it('opens when a file is dropped on the picture', async () => {
      await openPage(fakeApi({ signedIn: true }))
      const target = document.querySelector('[data-slot="account-photo-drop"]')!
      fireEvent.drop(target, { dataTransfer: { files: [picture(2048)] } })
      expect(await screen.findByText('Crop your photo')).toBeInTheDocument()
    })

    it('moves with the arrow keys and zooms from the slider', async () => {
      await openPage(fakeApi({ signedIn: true }))
      const user = userEvent.setup()
      await user.upload(photoInput(), picture(2048))
      await screen.findByRole('dialog')
      const image = loadCroppedPicture(900, 600)

      // 900 × 600 covers a 256-pixel window at 0.4266…, so it opens 384 wide
      // and centred: 64 pixels of it hang off each side.
      expect(image.style.transform).toBe('translate(-64px, 0px)')
      const area = screen.getByRole('group', { name: 'Crop area' })
      area.focus()
      await user.keyboard('{ArrowRight}')
      expect(image.style.transform).toBe('translate(-56px, 0px)')
      // Down does nothing: the short side already fits exactly.
      await user.keyboard('{ArrowDown}')
      expect(image.style.transform).toBe('translate(-56px, 0px)')

      const before = image.style.width
      const zoom = screen.getByRole('slider', { name: 'Zoom' })
      zoom.focus()
      await user.keyboard('{ArrowRight}')
      expect(parseFloat(image.style.width)).toBeGreaterThan(parseFloat(before))
    })

    it('shows the server refusal inside the dialog and stays open', async () => {
      const api = fakeApi({
        signedIn: true,
        account: { photoUploadError: 'photo_dimensions_too_large' },
      })
      await openPage(api)
      const user = userEvent.setup()
      await user.upload(photoInput(), picture(2048))
      const dialog = await screen.findByRole('dialog')
      loadCroppedPicture()
      await user.click(within(dialog).getByRole('button', { name: 'Save photo' }))

      expect(
        await within(dialog).findByText('That image is too large. Try a smaller one.'),
      ).toBeInTheDocument()
      expect(screen.getByRole('dialog')).toBeInTheDocument()
      expect(within(dialog).getByRole('button', { name: 'Save photo' })).toBeInTheDocument()
    })

    it('takes every word of the dialog from the catalogue', async () => {
      overwriteGetLocale(() => 'en-XA')
      renderApp(fakeApi({ signedIn: true }), '/account')
      // The Profile card is titled in the pseudolocale too, so the page is
      // found by the one thing on it that carries no words.
      await waitFor(() => expect(photoInput()).not.toBeNull())
      const user = userEvent.setup()
      await user.upload(photoInput(), picture(2048))
      const dialog = await screen.findByRole('dialog')
      loadCroppedPicture()
      const text = dialog.textContent ?? ''
      expect(text).toMatch(/\[[^\]]*[À-ӿ]/)
      expect(text).not.toContain('Crop your photo')
      expect(text).not.toContain('Save photo')
      expect(text).not.toContain('Choose another')
    })
  })

  describe('sign-in', () => {
    it('shows the pending email banner and cancels it', async () => {
      const api = fakeApi({
        signedIn: true,
        account: {
          pendingEmail: { email: 'ada@newdomain.example', expiresAt: '2026-09-13T10:00:00.000Z' },
        },
      })
      await openPage(api)
      expect(screen.getByText('ada@newdomain.example')).toBeInTheDocument()
      const user = userEvent.setup()
      await user.click(screen.getByRole('button', { name: 'Cancel change' }))
      await waitFor(() => expect(api.find('DELETE', '/api/v1/account/email')).toHaveLength(1))
      await waitFor(() =>
        expect(screen.queryByText('ada@newdomain.example')).not.toBeInTheDocument(),
      )
    })

    it('changes the email with the current password', async () => {
      const api = fakeApi({ signedIn: true })
      await openPage(api)
      const user = userEvent.setup()
      await user.click(screen.getAllByRole('button', { name: 'Change…' })[0])
      const dialog = await screen.findByRole('dialog', { name: 'Change your email' })
      await user.type(within(dialog).getByLabelText('New email'), 'ada@newdomain.example')
      await user.type(within(dialog).getByLabelText('Current password'), 'correct horse battery')
      await user.click(within(dialog).getByRole('button', { name: 'Send confirmation link' }))

      await waitFor(() => expect(api.find('POST', '/api/v1/account/email')).toHaveLength(1))
      expect(await screen.findByText('ada@newdomain.example')).toBeInTheDocument()
    })

    it('reads the email as text with no button when mail is not configured', async () => {
      await openPage(fakeApi({ signedIn: true, account: { mailConfigured: false } }))
      expect(
        await screen.findByText('Ask an administrator to change your email.'),
      ).toBeInTheDocument()
    })

    it('changes the password, clearing the dialog on every close', async () => {
      const api = fakeApi({ signedIn: true })
      await openPage(api)
      const user = userEvent.setup()
      await user.click(screen.getAllByRole('button', { name: 'Change…' })[1])
      let dialog = await screen.findByRole('dialog', { name: 'Change password' })
      await user.type(within(dialog).getByLabelText('Current password'), 'correct horse battery')
      await user.type(within(dialog).getByLabelText(/^New password/), 'new password 1')
      await user.type(within(dialog).getByLabelText('Confirm new password'), 'new password 1')
      await user.click(within(dialog).getByRole('button', { name: 'Change password' }))
      await within(dialog).findByText('Password changed. Your other sessions have been signed out.')
      await user.click(within(dialog).getByRole('button', { name: 'Done' }))
      await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

      await user.click(screen.getAllByRole('button', { name: 'Change…' })[1])
      dialog = await screen.findByRole('dialog', { name: 'Change password' })
      expect(within(dialog).getByLabelText('Current password')).toHaveValue('')
    })
  })

  describe('security', () => {
    it('is a placeholder, with the two-step badge once it is on', async () => {
      await openPage(fakeApi({ signedIn: true, account: { mfa: { totp: true } } }))
      expect(screen.getByText('2-step on')).toBeInTheDocument()
      expect(
        screen.getByText('Two-step verification, passkeys and recovery codes will be here soon.'),
      ).toBeInTheDocument()
    })
  })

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
      })
      const app = await openPage(api)
      await screen.findByText('Firefox on Linux')
      expect(document.body.textContent).not.toMatch(/hk[a-z]_/)

      const user = userEvent.setup()
      await user.click(screen.getByRole('button', { name: 'Sign out' }))
      await waitFor(() =>
        expect(api.find('DELETE', '/api/v1/account/sessions/sess-2')).toHaveLength(1),
      )
      await waitFor(() => expect(screen.queryByText('Safari on iPhone')).not.toBeInTheDocument())
      expect(app.location().pathname).toBe('/account')
    })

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
      })
      await openPage(api)
      const user = userEvent.setup()
      await user.click(screen.getByRole('button', { name: 'Sign out everywhere else' }))
      const dialog = await screen.findByRole('alertdialog')
      await user.click(within(dialog).getByRole('button', { name: 'Sign out everywhere else' }))
      await waitFor(() =>
        expect(api.find('POST', '/api/v1/account/sessions:revoke-others')).toHaveLength(1),
      )
      expect(api.account.sessions).toHaveLength(1)
    })

    it('lists a pending CLI login with Deny', async () => {
      const api = fakeApi({
        signedIn: true,
        cliLogins: [
          {
            id: 'req-1',
            label: 'laptop',
            userCode: 'BCDF-GHJK',
            startedFrom: '192.0.2.10',
            status: 'pending',
          },
        ],
      })
      await openPage(api)
      expect(await screen.findByText('Awaiting approval')).toBeInTheDocument()
      const user = userEvent.setup()
      await user.click(screen.getByRole('button', { name: 'Deny' }))
      await waitFor(() => expect(api.find('POST', '/api/v1/auth/cli/req-1/deny')).toHaveLength(1))
      await waitFor(() => expect(screen.queryByText('Awaiting approval')).not.toBeInTheDocument())
    })
  })

  describe('preferences', () => {
    it('persists a language change across a fresh session in a new fakeApi instance', async () => {
      const api = fakeApi({ signedIn: true })
      await openPage(api)
      const user = userEvent.setup()
      await user.selectOptions(screen.getByLabelText('Language'), 'Pseudolocale')
      await waitFor(() =>
        expect(api.find('PATCH', '/api/v1/account')).toEqual([
          expect.objectContaining({ body: { locale: 'en-XA' } }),
        ]),
      )
      expect(api.account.locale).toBe('en-XA')

      // A brand new browser, nothing remembered locally, against a server
      // that already recorded the choice: `restoreSession` applies it.
      const calls: string[] = []
      overwriteSetLocale((locale) => {
        calls.push(locale)
      })
      try {
        const fresh = fakeApi({ signedIn: true, account: { locale: 'en-XA' } })
        renderApp(fresh, '/account')
        await waitFor(() => expect(calls).toContain('en-XA'))
      } finally {
        overwriteSetLocale(realSetLocale)
      }
    })
  })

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
      })
      await openPage(api)
      expect(screen.getByText('Homelab')).toBeInTheDocument()
      expect(screen.getByText('Admin')).toBeInTheDocument()
      expect(screen.getByText('Direct')).toBeInTheDocument()
      expect(screen.getByText('Developer')).toBeInTheDocument()
      expect(screen.getByText(/until \d/)).toBeInTheDocument()
      expect(screen.getByText('Via platform')).toBeInTheDocument()
      expect(screen.getByText('Ops')).toBeInTheDocument()
      expect(screen.getByText('Reaches no projects yet')).toBeInTheDocument()
    })

    it('badges an instance admin', async () => {
      await openPage(fakeApi({ signedIn: true, session: { instanceRole: 'admin' } }))
      expect(screen.getByText('Instance admin')).toBeInTheDocument()
    })
  })
})
