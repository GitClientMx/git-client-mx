import { createFakeBackend, FakeBackend } from '../../testing/fake-backend';
import { sendGated } from './prompt-gate';

describe('sendGated', () => {
  let backend: FakeBackend;
  const preview = vi.fn();
  const send = vi.fn();
  const direct = vi.fn();

  beforeEach(() => {
    backend = createFakeBackend();
    preview.mockReset().mockResolvedValue({ prompt: { id: 'p9' }, confirm: true });
    send.mockReset().mockResolvedValue('sent');
    direct.mockReset().mockResolvedValue('direct');
  });

  it('goes straight to the function when the repository does not ask for confirmation', async () => {
    backend.confirmBeforeSending.mockResolvedValue(false);
    const gate = vi.fn();

    expect(await sendGated(backend, '/repo', gate, { preview, send, direct })).toBe('direct');
    expect(gate).not.toHaveBeenCalled();
    expect(preview).not.toHaveBeenCalled();
  });

  it('shows the preview first and sends exactly what was shown, without the struck parts', async () => {
    backend.confirmBeforeSending.mockResolvedValue(true);
    const gate = vi.fn().mockResolvedValue(['file:1']);

    expect(await sendGated(backend, '/repo', gate, { preview, send, direct })).toBe('sent');
    expect(send).toHaveBeenCalledWith('p9', ['file:1']);
    expect(direct).not.toHaveBeenCalled();

    // De poort kan de instelling van deze repository bewaren.
    const setConfirm = gate.mock.calls[0][1] as (confirm: boolean) => Promise<void>;

    await setConfirm(false);
    expect(backend.setConfirmBeforeSending).toHaveBeenCalledWith('/repo', false);
  });

  it('discards the preview and sends nothing when the user cancels', async () => {
    backend.confirmBeforeSending.mockResolvedValue(true);
    const gate = vi.fn().mockResolvedValue(null);

    expect(await sendGated(backend, '/repo', gate, { preview, send, direct })).toBeNull();
    expect(backend.discardPreview).toHaveBeenCalledWith('p9');
    expect(send).not.toHaveBeenCalled();
    expect(direct).not.toHaveBeenCalled();
  });

  it('treats an unknown setting as confirm, and without a gate leaves the refusal to the backend', async () => {
    backend.confirmBeforeSending.mockRejectedValue(new Error('offline'));
    const gate = vi.fn().mockResolvedValue([]);

    await sendGated(backend, '/repo', gate, { preview, send, direct });
    expect(gate).toHaveBeenCalledOnce();

    await sendGated(backend, '/repo', undefined, { preview, send, direct });
    expect(direct).toHaveBeenCalledOnce();
  });
});
