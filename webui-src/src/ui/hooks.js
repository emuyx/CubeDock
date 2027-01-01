import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';

// ---------------------------------------------------------------------------
// Escape-key stack: only the topmost overlay reacts to Escape.
// ---------------------------------------------------------------------------

const escapeStack = [];
function handleGlobalKeydown(event) {
  if (event.key !== 'Escape' && event.key !== 'Esc') return;
  const top = escapeStack[escapeStack.length - 1];
  if (!top) return;
  event.stopPropagation();
  top.run(event);
}

function syntheticEscape() {
  if (typeof KeyboardEvent === 'function') {
    return new KeyboardEvent('keydown', {
      key: 'Escape',
      code: 'Escape',
      keyCode: 27,
      which: 27,
      bubbles: true,
      cancelable: true,
    });
  }
  return { key: 'Escape', code: 'Escape', keyCode: 27, which: 27 };
}

// dismissTopOverlay closes the topmost overlay that wants to consume the
// Android back button (dialogs, drawers, menus, popovers, selects and
// autocomplete lists). Tooltips register with back=false so a lingering hint
// does not swallow the back press.
export function dismissTopOverlay() {
  for (let index = escapeStack.length - 1; index >= 0; index -= 1) {
    const entry = escapeStack[index];
    if (!entry.back) continue;
    entry.run(syntheticEscape());
    return true;
  }
  return false;
}

export function useEscape(handler, active = true, back = true) {
  const ref = useRef(handler);
  useEffect(() => {
    ref.current = handler;
  });
  useEffect(() => {
    if (!active) return undefined;
    const entry = { run: event => ref.current(event), back };
    if (escapeStack.length === 0) {
      document.addEventListener('keydown', handleGlobalKeydown, false);
    }
    escapeStack.push(entry);
    return () => {
      const index = escapeStack.indexOf(entry);
      if (index >= 0) escapeStack.splice(index, 1);
      if (escapeStack.length === 0) {
        document.removeEventListener('keydown', handleGlobalKeydown, false);
      }
    };
  }, [active, back]);
}

// ---------------------------------------------------------------------------
// Body scroll lock shared between open modal overlays.
// ---------------------------------------------------------------------------

let scrollLockCount = 0;
let previousOverflow = '';

export function useScrollLock(active) {
  useEffect(() => {
    if (!active || typeof document === 'undefined') return undefined;
    if (scrollLockCount === 0) {
      previousOverflow = document.body.style.overflow;
      document.body.style.overflow = 'hidden';
    }
    scrollLockCount += 1;
    return () => {
      scrollLockCount -= 1;
      if (scrollLockCount === 0) document.body.style.overflow = previousOverflow;
    };
  }, [active]);
}

// ---------------------------------------------------------------------------
// Click / pointer outside detection.
// ---------------------------------------------------------------------------

export function useClickOutside(active, refs, handler) {
  const callback = useRef(handler);
  useEffect(() => {
    callback.current = handler;
  });
  useEffect(() => {
    if (!active) return undefined;
    const onPointerDown = event => {
      const target = event.target;
      for (const ref of refs) {
        const node = ref && 'current' in ref ? ref.current : ref;
        if (node && node.contains && node.contains(target)) return;
      }
      callback.current(event);
    };
    document.addEventListener('mousedown', onPointerDown, true);
    document.addEventListener('touchstart', onPointerDown, true);
    return () => {
      document.removeEventListener('mousedown', onPointerDown, true);
      document.removeEventListener('touchstart', onPointerDown, true);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active]);
}

// ---------------------------------------------------------------------------
// Anchored floating positioning (menus, popovers, selects, tooltips).
// Returns [nodeRef, style] where style is a fixed-position coordinate object.
// ---------------------------------------------------------------------------

export function useAnchoredPosition({
  open,
  anchorEl,
  anchorOrigin = { vertical: 'bottom', horizontal: 'left' },
  transformOrigin = { vertical: 'top', horizontal: 'left' },
  offset = 6,
  matchWidth = false,
}) {
  const nodeRef = useRef(null);
  const [position, setPosition] = useState(null);
  const anchorV = anchorOrigin?.vertical || 'bottom';
  const anchorH = anchorOrigin?.horizontal || 'left';
  const originV = transformOrigin?.vertical || 'top';
  const originH = transformOrigin?.horizontal || 'left';

  const update = useCallback(() => {
    const node = nodeRef.current;
    const anchor = anchorEl && typeof anchorEl === 'object' && 'current' in anchorEl ? anchorEl.current : anchorEl;
    if (!anchor || typeof window === 'undefined') return;
    const rect = anchor.getBoundingClientRect();
    if (!node) return;
    const paper = node.getBoundingClientRect();
    const width = matchWidth ? rect.width : paper.width;
    const height = paper.height;
    const ax = anchorH === 'center' ? rect.left + rect.width / 2 : anchorH === 'right' ? rect.right : rect.left;
    const ay = anchorV === 'center' ? rect.top + rect.height / 2 : anchorV === 'bottom' ? rect.bottom : rect.top;
    let left = originH === 'center' ? ax - width / 2 : originH === 'right' ? ax - width : ax;
    let top = originV === 'center' ? ay - height / 2 : originV === 'bottom' ? ay - height - offset : ay + offset;
    const pad = 8;
    left = Math.max(pad, Math.min(left, window.innerWidth - width - pad));
    top = Math.max(pad, Math.min(top, window.innerHeight - height - pad));
    setPosition({ top, left, width: matchWidth ? rect.width : undefined });
  }, [anchorEl, anchorV, anchorH, originV, originH, offset, matchWidth]);

  useLayoutEffect(() => {
    if (!open) {
      setPosition(null);
      return undefined;
    }
    update();
    const raf = requestAnimationFrame(update);
    window.addEventListener('resize', update);
    window.addEventListener('scroll', update, true);
    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener('resize', update);
      window.removeEventListener('scroll', update, true);
    };
  }, [open, update]);

  // Re-run after children render if the node mounts one tick later.
  useEffect(() => {
    if (open && !position && nodeRef.current) update();
  }, [open, position, update]);

  return [nodeRef, position];
}

// ---------------------------------------------------------------------------
// Focus trap for dialogs / drawers.
// ---------------------------------------------------------------------------

const FOCUSABLE_SELECTOR =
  'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

export function useFocusTrap(active, containerRef, restoreRef) {
  useEffect(() => {
    if (!active || typeof document === 'undefined') return undefined;
    const previouslyFocused = restoreRef?.current ?? document.activeElement;
    const timer = setTimeout(() => {
      const node = containerRef.current;
      if (!node) return;
      if (node.contains(document.activeElement)) return;
      const autofocus = node.querySelector('[autofocus], [data-autofocus]');
      if (autofocus) {
        autofocus.focus();
        return;
      }
      node.focus({ preventScroll: true });
    }, 0);

    const onKeyDown = event => {
      if (event.key !== 'Tab') return;
      const node = containerRef.current;
      if (!node) return;
      const items = [...node.querySelectorAll(FOCUSABLE_SELECTOR)].filter(
        el => !el.hasAttribute('disabled') && el.offsetParent !== null,
      );
      if (items.length === 0) {
        event.preventDefault();
        node.focus();
        return;
      }
      const first = items[0];
      const last = items[items.length - 1];
      if (event.shiftKey && (document.activeElement === first || document.activeElement === node)) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };
    document.addEventListener('keydown', onKeyDown, true);
    return () => {
      clearTimeout(timer);
      document.removeEventListener('keydown', onKeyDown, true);
      if (previouslyFocused && previouslyFocused.focus && document.contains(previouslyFocused)) {
        previouslyFocused.focus({ preventScroll: true });
      }
    };
  }, [active, containerRef, restoreRef]);
}

// ---------------------------------------------------------------------------
// Overlay presence: keep an overlay mounted briefly after close so it can play
// an exit animation, and remember its last open children.
// ---------------------------------------------------------------------------

export function usePresence(open, duration = 200) {
  const [mounted, setMounted] = useState(open);
  const [closing, setClosing] = useState(false);
  useEffect(() => {
    let timer;
    if (open) {
      setMounted(true);
      setClosing(false);
    } else if (mounted) {
      setClosing(true);
      timer = setTimeout(() => {
        setMounted(false);
        setClosing(false);
      }, duration);
    }
    return () => clearTimeout(timer);
  }, [open, mounted, duration]);
  return { mounted: open || mounted, closing: !open && closing };
}

export function useOpenSnapshot(open, value) {
  const [snapshot, setSnapshot] = useState(value);
  useEffect(() => {
    if (open) setSnapshot(value);
  }, [open, value]);
  return open ? value : snapshot;
}
