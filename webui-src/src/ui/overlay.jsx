import React, {
  createContext,
  forwardRef,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react';
import { createPortal } from 'react-dom';
import { cx, sxClass } from './sx.js';
import {
  useAnchoredPosition,
  useClickOutside,
  useEscape,
  useFocusTrap,
  useOpenSnapshot,
  usePresence,
  useScrollLock,
} from './hooks.js';

function stopMouse(event) {
  event.stopPropagation();
}

// ---------------------------------------------------------------------------
// Dialog
// ---------------------------------------------------------------------------

// DialogTitle reads this id so every dialog is named by its title
// (aria-labelledby) without callers wiring ids by hand.
const DialogTitleContext = createContext(null);

export const Dialog = forwardRef(function Dialog(
  {
    open,
    onClose,
    fullWidth = false,
    maxWidth = 'sm',
    fullScreen = false,
    presentation = 'auto',
    PaperProps,
    slotProps,
    scroll: _scroll,
    sx,
    className,
    children,
    ...rest
  },
  ref,
) {
  const paperRef = useRef(null);
  const autoTitleId = useId();
  const { mounted, closing } = usePresence(open, 200);
  const content = useOpenSnapshot(open, children);
  const mergedRef = node => {
    paperRef.current = node;
    if (typeof ref === 'function') ref(node);
    else if (ref) ref.current = node;
  };
  useScrollLock(open);
  useFocusTrap(open, paperRef);
  useEscape(event => onClose?.(event, 'escape'), open);

  if (!mounted) return null;
  // presentation:
  //   'auto'       centered dialog; in Android app mode on phones the CSS turns
  //                every non-fullscreen dialog into a bottom sheet.
  //   'sheet'      bottom sheet on phone widths (app or browser), centered
  //                dialog on wider screens.
  //   'fullScreen' full-screen dialog (same as the fullScreen prop).
  const full = fullScreen || presentation === 'fullScreen';
  const sheet = presentation === 'sheet';
  // An explicit aria-label / aria-labelledby from the caller wins; otherwise
  // the dialog is named by its DialogTitle.
  const hasOwnName = Boolean(rest['aria-label'] || rest['aria-labelledby']);
  const titleId = hasOwnName ? undefined : autoTitleId;
  const paperSx = { ...(PaperProps?.sx || {}), ...(slotProps?.paper?.sx || {}), ...(sx || {}) };
  const paperClass = cx(
    'cd-dialog-paper',
    !full && 'cd-glass',
    fullWidth && 'cd-dialog-paper-fullwidth',
    maxWidth && maxWidth !== false && `cd-dialog-max-${maxWidth}`,
    full && 'cd-dialog-paper-fullscreen',
    sheet && 'cd-dialog-paper-sheet',
    PaperProps?.className,
    slotProps?.paper?.className,
    className,
    sxClass(paperSx),
  );
  return createPortal(
    <div
      className={cx(
        'cd-modal-root',
        full && 'cd-modal-root-fullscreen',
        sheet && 'cd-modal-root-sheet',
        closing && 'cd-modal-root-closing',
      )}
    >
      <div
        className="cd-modal-backdrop"
        onClick={
          closing
            ? undefined
            : event => {
                event.stopPropagation();
                onClose?.(event, 'backdropClick');
              }
        }
      />
      <DialogTitleContext.Provider value={titleId}>
        <div
          ref={mergedRef}
          role="dialog"
          aria-modal="true"
          aria-labelledby={titleId}
          tabIndex={-1}
          className={paperClass}
          {...rest}
        >
          {content}
        </div>
      </DialogTitleContext.Provider>
    </div>,
    document.body,
  );
});

export const DialogTitle = forwardRef(function DialogTitle({ id, sx, className, children, ...rest }, ref) {
  const titleId = useContext(DialogTitleContext);
  return (
    <h2 ref={ref} id={id ?? titleId} className={cx('cd-dialog-title', className, sxClass(sx))} {...rest}>
      {children}
    </h2>
  );
});

export const DialogContent = forwardRef(function DialogContent(
  { dividers = false, sx, className, children, ...rest },
  ref,
) {
  return (
    <div
      ref={ref}
      className={cx('cd-dialog-content', dividers && 'cd-dialog-content-dividers', className, sxClass(sx))}
      {...rest}
    >
      {children}
    </div>
  );
});

export const DialogActions = forwardRef(function DialogActions({ sx, className, children, ...rest }, ref) {
  return (
    <div ref={ref} className={cx('cd-dialog-actions', className, sxClass(sx))} {...rest}>
      {children}
    </div>
  );
});

// ---------------------------------------------------------------------------
// Drawer
// ---------------------------------------------------------------------------

export const Drawer = forwardRef(function Drawer(
  {
    open,
    onClose,
    anchor: _anchor = 'left',
    slotProps,
    PaperProps,
    ModalProps: _ModalProps,
    'aria-label': ariaLabel,
    'aria-labelledby': ariaLabelledBy,
    sx,
    className,
    children,
    ...rest
  },
  ref,
) {
  const paperRef = useRef(null);
  const { mounted, closing } = usePresence(open, 200);
  const content = useOpenSnapshot(open, children);
  const mergedRef = node => {
    paperRef.current = node;
    if (typeof ref === 'function') ref(node);
    else if (ref) ref.current = node;
  };
  useScrollLock(open);
  useFocusTrap(open, paperRef);
  useEscape(event => onClose?.(event, 'escape'), open);

  if (!mounted) return null;
  const paperSx = { ...(PaperProps?.sx || {}), ...(slotProps?.paper?.sx || {}), ...(sx || {}) };
  return createPortal(
    <div className={cx('cd-drawer-root', closing && 'cd-drawer-root-closing', className)} {...rest}>
      <div
        className="cd-drawer-backdrop"
        onClick={
          closing
            ? undefined
            : event => {
                event.stopPropagation();
                onClose?.(event, 'backdropClick');
              }
        }
      />
      <div
        ref={mergedRef}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-label={ariaLabel}
        aria-labelledby={ariaLabelledBy}
        className={cx('cd-drawer-paper cd-glass', sxClass(paperSx))}
      >
        {content}
      </div>
    </div>,
    document.body,
  );
});

// ---------------------------------------------------------------------------
// Menu / MenuItem
// ---------------------------------------------------------------------------

const MenuContext = createContext(null);

export const Menu = forwardRef(function Menu(
  {
    anchorEl,
    open,
    onClose,
    anchorOrigin,
    transformOrigin,
    sx,
    className,
    children,
    id,
    slotProps: _slotProps,
    ...rest
  },
  ref,
) {
  const { mounted, closing } = usePresence(open, 150);
  const content = useOpenSnapshot(open, children);
  const [paperRef, position] = useAnchoredPosition({
    open: mounted,
    anchorEl,
    anchorOrigin: anchorOrigin || { vertical: 'bottom', horizontal: 'left' },
    transformOrigin: transformOrigin || { vertical: 'top', horizontal: 'left' },
    offset: 6,
  });
  const mergedRef = node => {
    paperRef.current = node;
    if (typeof ref === 'function') ref(node);
    else if (ref) ref.current = node;
  };
  useEscape(event => onClose?.(event, 'escape'), open);
  useClickOutside(open, [paperRef, anchorEl], event => onClose?.(event, 'clickAway'));
  const previousFocus = useRef(null);

  useEffect(() => {
    if (!open) return undefined;
    previousFocus.current = document.activeElement;
    const raf = requestAnimationFrame(() => {
      paperRef.current?.focus({ preventScroll: true });
    });
    return () => {
      cancelAnimationFrame(raf);
      const prev = previousFocus.current;
      if (prev && prev.focus && document.contains(prev)) prev.focus({ preventScroll: true });
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  if (!mounted) return null;

  const moveFocus = event => {
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
    const node = paperRef.current;
    if (!node) return;
    const items = [...node.querySelectorAll('[role="menuitem"]:not([disabled])')];
    if (items.length === 0) return;
    event.preventDefault();
    const current = items.indexOf(document.activeElement);
    let next;
    if (current === -1) next = event.key === 'ArrowDown' ? 0 : items.length - 1;
    else next = (current + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
    items[next].focus();
  };

  return createPortal(
    <MenuContext.Provider value={{ close: event => onClose?.(event, 'itemClick') }}>
      <div
        ref={mergedRef}
        id={id}
        role="menu"
        tabIndex={-1}
        className={cx('cd-menu-paper', closing && 'cd-menu-paper-closing', className, sxClass(sx))}
        style={position ? { top: position.top, left: position.left } : { visibility: 'hidden' }}
        onKeyDown={moveFocus}
        onClick={stopMouse}
        {...rest}
      >
        {content}
      </div>
    </MenuContext.Provider>,
    document.body,
  );
});

export const MenuItem = forwardRef(function MenuItem(
  { value, selected = false, disabled = false, children, onClick, sx, className, ...rest },
  ref,
) {
  const menu = useContext(MenuContext);
  return (
    <button
      ref={ref}
      type="button"
      role="menuitem"
      data-value={value}
      disabled={disabled}
      className={cx('cd-menu-item', selected && 'cd-menu-item-selected', className, sxClass(sx))}
      onClick={event => {
        onClick?.(event);
        if (menu && !event.defaultPrevented) menu.close(event);
      }}
      {...rest}
    >
      {children}
    </button>
  );
});

// ---------------------------------------------------------------------------
// Popover
// ---------------------------------------------------------------------------

export const Popover = forwardRef(function Popover(
  { open, anchorEl, onClose, anchorOrigin, transformOrigin, slotProps, PaperProps, sx, className, children, ...rest },
  ref,
) {
  const { mounted, closing } = usePresence(open, 150);
  const content = useOpenSnapshot(open, children);
  const [paperRef, position] = useAnchoredPosition({
    open: mounted,
    anchorEl,
    anchorOrigin: anchorOrigin || { vertical: 'bottom', horizontal: 'left' },
    transformOrigin: transformOrigin || { vertical: 'top', horizontal: 'left' },
    offset: 8,
  });
  const mergedRef = node => {
    paperRef.current = node;
    if (typeof ref === 'function') ref(node);
    else if (ref) ref.current = node;
  };
  useEscape(event => onClose?.(event, 'escape'), open);
  useClickOutside(open, [paperRef, anchorEl], event => onClose?.(event, 'clickAway'));
  const previousFocus = useRef(null);

  useEffect(() => {
    if (!open) return undefined;
    previousFocus.current = document.activeElement;
    const raf = requestAnimationFrame(() => paperRef.current?.focus({ preventScroll: true }));
    return () => {
      cancelAnimationFrame(raf);
      const prev = previousFocus.current;
      if (prev && prev.focus && document.contains(prev)) prev.focus({ preventScroll: true });
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  if (!mounted) return null;
  const paperSx = { ...(PaperProps?.sx || {}), ...(slotProps?.paper?.sx || {}), ...(sx || {}) };
  return createPortal(
    <div
      ref={mergedRef}
      tabIndex={-1}
      role="presentation"
      className={cx('cd-popover-paper', closing && 'cd-popover-paper-closing', className, paperSx && sxClass(paperSx))}
      style={position ? { top: position.top, left: position.left } : { visibility: 'hidden' }}
      {...rest}
    >
      {content}
    </div>,
    document.body,
  );
});

// ---------------------------------------------------------------------------
// Tooltip
// ---------------------------------------------------------------------------

export function Tooltip({ title, placement = 'bottom', arrow = true, children, sx, className, ...rest }) {
  const [open, setOpen] = useState(false);
  const anchorRef = useRef(null);
  const bubbleRef = useRef(null);
  const [position, setPosition] = useState(null);
  useEscape(() => setOpen(false), open, false);

  useLayoutEffect(() => {
    if (!open || !title) {
      setPosition(null);
      return undefined;
    }
    const update = () => {
      const anchor = anchorRef.current;
      const bubble = bubbleRef.current;
      if (!anchor || !bubble) return;
      const rect = anchor.getBoundingClientRect();
      const box = bubble.getBoundingClientRect();
      const clamp = (value, min, max) => Math.max(min, Math.min(value, max));
      const left = clamp(rect.left + rect.width / 2 - box.width / 2, 8, window.innerWidth - box.width - 8);
      let top = placement === 'top' ? rect.top - box.height - 8 : rect.bottom + 8;
      if (top < 8) top = rect.bottom + 8;
      if (top + box.height > window.innerHeight - 8) top = Math.max(8, rect.top - box.height - 8);
      setPosition({ left, top, above: top < rect.top });
    };
    update();
    const raf = requestAnimationFrame(update);
    window.addEventListener('resize', update);
    window.addEventListener('scroll', update, true);
    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener('resize', update);
      window.removeEventListener('scroll', update, true);
    };
  }, [open, title, placement]);

  if (!title) {
    return (
      <span ref={anchorRef} className={cx('cd-tooltip-anchor', className)} {...rest}>
        {children}
      </span>
    );
  }

  return (
    <>
      <span
        ref={anchorRef}
        className={cx('cd-tooltip-anchor', className, sxClass(sx))}
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => setOpen(false)}
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        {...rest}
      >
        {children}
      </span>
      {open
        ? createPortal(
            <div
              ref={bubbleRef}
              role="tooltip"
              className="cd-tooltip"
              style={
                position
                  ? { top: position.top, left: position.left, maxWidth: 280 }
                  : { top: -9999, left: -9999, visibility: 'hidden' }
              }
            >
              {arrow ? (
                <span
                  className="cd-tooltip-arrow"
                  style={
                    position?.above ? { bottom: -4, left: 'calc(50% - 4px)' } : { top: -4, left: 'calc(50% - 4px)' }
                  }
                />
              ) : null}
              {title}
            </div>,
            document.body,
          )
        : null}
    </>
  );
}
