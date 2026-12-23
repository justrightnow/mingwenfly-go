import { useCallback, useEffect, useRef, useState } from 'react';
import { errorMessage } from '../format';

export function usePageStatus() {
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const timer = useRef<number | null>(null);

  useEffect(() => () => {
    if (timer.current !== null) window.clearTimeout(timer.current);
  }, []);

  const showNotice = useCallback((message: string) => {
    setNotice(message);
    setError('');
    if (timer.current !== null) window.clearTimeout(timer.current);
    if (message) timer.current = window.setTimeout(() => setNotice(''), 5000);
  }, []);

  const reportError = useCallback((err: unknown) => {
    setError(errorMessage(err));
    setNotice('');
  }, []);

  const clearStatus = useCallback(() => {
    setError('');
    setNotice('');
  }, []);

  return { error, setError, notice, setNotice, showNotice, reportError, clearStatus };
}

export function useAsyncTask() {
  const [busy, setBusy] = useState(false);
  const seq = useRef(0);

  const run = useCallback(async <T,>(fn: () => Promise<T>, onSuccess?: (value: T) => void, onError?: (err: unknown) => void) => {
    const id = ++seq.current;
    setBusy(true);
    try {
      const value = await fn();
      if (id === seq.current) onSuccess?.(value);
      return value;
    } catch (err) {
      if (id === seq.current) onError?.(err);
      return undefined;
    } finally {
      if (id === seq.current) setBusy(false);
    }
  }, []);

  return { busy, run };
}
