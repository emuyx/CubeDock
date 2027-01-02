import { useCallback, useRef, useState } from 'react';
import { refreshServer } from './serverStore.js';
import { useToast } from './App.jsx';

// useMutation centralises the busy → action → toast → refresh flow used by page
// actions (replacing per-page setBusy + notify + refreshServer code). `busy`
// holds the key of the in-flight action so a button can show labels such as
// 启动中… for its own key; `error` keeps the last failure message for an inline
// alert. A successful run refreshes the shared status store (unless
// refresh: false) and shows an optional success toast. A failure shows an
// error toast (unless silent) and sets the inline error; formatError may
// rewrite the message (e.g. to add rollback guidance). A newer run supersedes
// an older one, so a slow failure cannot clear a newer busy state or error.
export function useMutation() {
  const notify = useToast();
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');
  const seqRef = useRef(0);

  const run = useCallback(
    async (key, action, options = {}) => {
      const { success = '', refresh = true, silent = false, formatError } = options;
      const seq = ++seqRef.current;
      setBusy(key);
      setError('');
      try {
        const result = await action();
        if (refresh) await refreshServer();
        if (success) notify(success, 'success');
        return { ok: true, result };
      } catch (failure) {
        const message = (formatError ? formatError(failure) : '') || failure?.message || '操作失败';
        if (!silent) notify(message, 'error');
        if (seq === seqRef.current) setError(message);
        return { ok: false, error: message };
      } finally {
        if (seq === seqRef.current) setBusy('');
      }
    },
    [notify],
  );

  const clearError = useCallback(() => setError(''), []);

  return { run, busy, error, clearError };
}

export default useMutation;
