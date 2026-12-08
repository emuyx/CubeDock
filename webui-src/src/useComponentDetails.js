import { useEffect, useState } from 'react';
import { getComponentDetails } from './api.js';

// useComponentDetails resolves names for configured component ids. A negative
// account index means no signed session is available; callers fall back to the
// raw ids.
export default function useComponentDetails(accountIndex, ids) {
  const key = ids.join(',');
  const [details, setDetails] = useState({});
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    const currentIDs = key ? key.split(',') : [];
    if (!currentIDs.length || accountIndex < 0) {
      setDetails({});
      setLoading(false);
      return undefined;
    }
    let cancelled = false;
    setLoading(true);
    getComponentDetails(accountIndex, currentIDs)
      .then(result => {
        if (cancelled) return;
        const map = {};
        (result.components || []).forEach(component => {
          map[String(component.item_id)] = component;
        });
        setDetails(map);
      })
      .catch(() => {
        if (!cancelled) setDetails({});
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [key, accountIndex]);

  return { details, loading };
}
