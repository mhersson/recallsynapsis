import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import Dialog from './Dialog.tsx'

afterEach(() => vi.restoreAllMocks())

it('opens as a modal dialog of the browser, named by its title', () => {
  const showModal = vi.spyOn(HTMLDialogElement.prototype, 'showModal')
  render(<Dialog title="New project" onClose={() => {}}>body</Dialog>)
  expect(screen.getByRole('dialog', { name: 'New project' })).toHaveAttribute('open')
  expect(showModal).toHaveBeenCalledTimes(1)
})

it('the cancel that Escape sends asks to close the dialog, and does not close it', () => {
  const onClose = vi.fn()
  render(<Dialog title="New project" onClose={onClose}>body</Dialog>)
  expect(fireEvent(screen.getByRole('dialog'), new Event('cancel', { cancelable: true }))).toBe(false)
  expect(onClose).toHaveBeenCalledTimes(1)
})

it('is closed while it is still in the page', () => {
  const connected: boolean[] = []
  vi.spyOn(HTMLDialogElement.prototype, 'close').mockImplementation(function (this: HTMLDialogElement) {
    connected.push(this.isConnected)
  })
  const { unmount } = render(<Dialog title="New project" onClose={() => {}}>body</Dialog>)
  unmount()
  expect(connected).toEqual([true])
})

it('Escape asks the owner to close it and is kept from the browser', () => {
  const onClose = vi.fn()
  render(
    <Dialog title="New project" onClose={onClose}>
      <button>Keep</button>
    </Dialog>,
  )
  expect(fireEvent.keyDown(screen.getByRole('button'), { key: 'Escape' })).toBe(false)
  expect(onClose).toHaveBeenCalledTimes(1)
  expect(screen.getByRole('dialog')).toHaveAttribute('open')
})

it('a request to close an inner dialog, by Escape or a cancel, reaches it alone', () => {
  const outer = vi.fn()
  const inner = vi.fn()
  render(
    <Dialog title="The form" onClose={outer}>
      <Dialog title="The question" onClose={inner}>
        <button>Keep editing</button>
      </Dialog>
    </Dialog>,
  )
  fireEvent.keyDown(screen.getByRole('button'), { key: 'Escape' })
  fireEvent(screen.getByRole('dialog', { name: 'The question' }), new Event('cancel', { cancelable: true }))
  expect(inner).toHaveBeenCalledTimes(2)
  expect(outer).not.toHaveBeenCalled()
})

it('one the browser closes unasked opens again while it is shown, and stays closed once it is not', () => {
  const close = HTMLDialogElement.prototype.close
  const { unmount } = render(<Dialog title="New project" onClose={() => {}}>body</Dialog>)
  const dialog = screen.getByRole('dialog')
  close.call(dialog)
  fireEvent(dialog, new Event('close'))
  expect(dialog).toHaveAttribute('open')

  unmount()
  fireEvent(dialog, new Event('close'))
  expect(dialog).not.toHaveAttribute('open')
})
