import React, {
  Children,
  cloneElement,
  createContext,
  forwardRef,
  isValidElement,
  useContext,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react';
import { cx, sxClass } from './sx.js';

// ---------------------------------------------------------------------------
// List
// ---------------------------------------------------------------------------

const ListDenseContext = createContext(false);

export const List = forwardRef(function List(
  { dense = false, disablePadding = false, component: Component = 'div', sx, className, children, ...rest },
  ref,
) {
  const mergedSx = { ...(disablePadding ? { p: 0 } : null), ...(sx || {}) };
  return (
    <ListDenseContext.Provider value={dense}>
      <Component ref={ref} className={cx('cd-list', dense && 'cd-list-dense', className, sxClass(mergedSx))} {...rest}>
        {children}
      </Component>
    </ListDenseContext.Provider>
  );
});

export const ListItem = forwardRef(function ListItem(
  { component: Component = 'div', sx, className, children, ...rest },
  ref,
) {
  return (
    <Component ref={ref} className={cx('cd-list-item', className, sxClass(sx))} {...rest}>
      {children}
    </Component>
  );
});

export const ListItemButton = forwardRef(function ListItemButton(
  {
    component: Component = 'button',
    selected = false,
    disabled = false,
    type = 'button',
    sx,
    className,
    children,
    onClick,
    ...rest
  },
  ref,
) {
  const isButton = Component === 'button';
  return (
    <Component
      ref={ref}
      type={isButton ? type : undefined}
      disabled={isButton ? disabled || undefined : undefined}
      aria-disabled={!isButton && disabled ? true : undefined}
      aria-selected={selected || undefined}
      className={cx('cd-list-item-button', selected && 'cd-list-item-selected', className, sxClass(sx))}
      onClick={disabled ? undefined : onClick}
      {...rest}
    >
      {children}
    </Component>
  );
});

export const ListItemIcon = forwardRef(function ListItemIcon({ sx, className, children, ...rest }, ref) {
  return (
    <span ref={ref} className={cx('cd-list-item-icon', className, sxClass(sx))} {...rest}>
      {children}
    </span>
  );
});

export const ListItemAvatar = forwardRef(function ListItemAvatar({ sx, className, children, ...rest }, ref) {
  return (
    <span ref={ref} className={cx('cd-list-item-avatar', className, sxClass(sx))} {...rest}>
      {children}
    </span>
  );
});

export const ListItemText = forwardRef(function ListItemText(
  { primary, secondary, slotProps, sx, className, children, ...rest },
  ref,
) {
  return (
    <span ref={ref} className={cx('cd-list-text', className, sxClass(sx))} {...rest}>
      {primary !== undefined && primary !== null ? (
        <span className={cx('cd-list-text-primary', slotProps?.primary && sxClass(slotProps.primary))}>{primary}</span>
      ) : null}
      {secondary !== undefined && secondary !== null ? (
        <span className={cx('cd-list-text-secondary', slotProps?.secondary && sxClass(slotProps.secondary))}>
          {secondary}
        </span>
      ) : null}
      {children}
    </span>
  );
});

// ---------------------------------------------------------------------------
// Table
// ---------------------------------------------------------------------------

const TableHeadContext = createContext(false);

export const Table = forwardRef(function Table(
  { size = 'medium', stickyHeader = false, sx, className, children, ...rest },
  ref,
) {
  return (
    <table
      ref={ref}
      className={cx(
        'cd-table',
        size === 'small' && 'cd-table-small',
        stickyHeader && 'cd-table-sticky',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      {children}
    </table>
  );
});

export const TableContainer = forwardRef(function TableContainer({ sx, className, children, ...rest }, ref) {
  return (
    <div ref={ref} className={cx('cd-table-wrap', className, sxClass(sx))} {...rest}>
      {children}
    </div>
  );
});

export const TableHead = forwardRef(function TableHead({ sx, className, children, ...rest }, ref) {
  return (
    <TableHeadContext.Provider value={true}>
      <thead ref={ref} className={cx('cd-table-head', className, sxClass(sx))} {...rest}>
        {children}
      </thead>
    </TableHeadContext.Provider>
  );
});

export const TableBody = forwardRef(function TableBody({ sx, className, children, ...rest }, ref) {
  return (
    <tbody ref={ref} className={cx('cd-table-body', className, sxClass(sx))} {...rest}>
      {children}
    </tbody>
  );
});

export const TableRow = forwardRef(function TableRow(
  { hover = false, selected = false, sx, className, children, ...rest },
  ref,
) {
  return (
    <tr
      ref={ref}
      className={cx(
        'cd-table-row',
        hover && 'cd-table-row-hover',
        selected && 'cd-table-row-selected',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      {children}
    </tr>
  );
});

export const TableCell = forwardRef(function TableCell(
  { align, colSpan, component, sx, className, children, ...rest },
  ref,
) {
  const inHead = useContext(TableHeadContext);
  const Component = component || (inHead ? 'th' : 'td');
  const alignStyle = align ? { textAlign: align } : null;
  return (
    <Component
      ref={ref}
      colSpan={colSpan}
      className={cx('cd-table-cell', className, sxClass(sx))}
      style={alignStyle}
      {...rest}
    >
      {children}
    </Component>
  );
});

// ---------------------------------------------------------------------------
// Tabs
// ---------------------------------------------------------------------------

const TAB_NAV_KEYS = ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'];

export const Tabs = forwardRef(function Tabs(
  {
    value,
    onChange,
    variant = 'standard',
    allowScrollButtonsMobile: _allowScrollButtonsMobile,
    scrollButtons: _scrollButtons,
    centered: _centered = false,
    id,
    sx,
    className,
    children,
    ...rest
  },
  ref,
) {
  const autoId = useId();
  const baseId = id || autoId;
  const listRef = useRef(null);
  const mergedRef = node => {
    listRef.current = node;
    if (typeof ref === 'function') ref(node);
    else if (ref) ref.current = node;
  };
  const [indicator, setIndicator] = useState(null);
  const touch = useRef(null);
  const descriptors = Children.toArray(children).map((child, index) => ({
    child,
    value: isValidElement(child) && child.props.value !== undefined ? child.props.value : index,
    disabled: !!(isValidElement(child) && child.props.disabled),
  }));
  const activeIndex = descriptors.findIndex(item => item.value === value);
  const firstEnabled = descriptors.findIndex(item => !item.disabled);

  // WAI-ARIA tabs pattern: arrow keys / Home / End move between enabled tabs
  // (automatic activation) while Tab only stops on the selected tab (roving
  // tabindex). Disabled tabs are skipped.
  const onKeyDown = event => {
    if (!TAB_NAV_KEYS.includes(event.key)) return;
    const enabled = descriptors.map((item, index) => ({ ...item, index })).filter(item => !item.disabled);
    if (enabled.length === 0) return;
    event.preventDefault();
    const position = enabled.findIndex(item => item.index === activeIndex);
    let next;
    if (event.key === 'Home') next = enabled[0];
    else if (event.key === 'End') next = enabled[enabled.length - 1];
    else {
      const forward = event.key === 'ArrowRight' || event.key === 'ArrowDown';
      const step = forward ? 1 : -1;
      next = position === -1 ? enabled[0] : enabled[(position + step + enabled.length) % enabled.length];
    }
    if (next.value !== value) onChange?.(event, next.value);
    listRef.current?.querySelector(`[data-tab-index="${next.index}"]`)?.focus();
  };

  useLayoutEffect(() => {
    const node = listRef.current;
    if (!node) return undefined;
    const measure = () => {
      const active = node.querySelector('.cd-tab-active');
      if (!active) {
        setIndicator(null);
        return;
      }
      const box = node.getBoundingClientRect();
      const rect = active.getBoundingClientRect();
      const cs = getComputedStyle(node);
      const borderLeft = parseFloat(cs.borderLeftWidth) || 0;
      setIndicator({ left: rect.left - box.left + node.scrollLeft - borderLeft, width: rect.width });
    };
    measure();
    const raf = requestAnimationFrame(measure);
    const observer = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(measure) : null;
    observer?.observe(node);
    window.addEventListener('resize', measure);
    return () => {
      cancelAnimationFrame(raf);
      observer?.disconnect();
      window.removeEventListener('resize', measure);
    };
  }, [value, children]);

  const selectIndex = (event, index) => {
    const target = descriptors[index];
    if (!target || target.disabled || target.value === value) return;
    onChange?.(event, target.value);
  };
  const onTouchStart = event => {
    if (event.touches.length !== 1) {
      touch.current = null;
      return;
    }
    const point = event.touches[0];
    touch.current = { x: point.clientX, y: point.clientY };
  };
  const onTouchEnd = event => {
    const start = touch.current;
    touch.current = null;
    if (!start || activeIndex === -1) return;
    const point = event.changedTouches?.[0];
    if (!point) return;
    const dx = point.clientX - start.x;
    const dy = point.clientY - start.y;
    if (Math.abs(dx) < 36 || Math.abs(dx) < Math.abs(dy) * 1.4) return;
    if (event.cancelable) event.preventDefault();
    selectIndex(event, activeIndex + (dx < 0 ? 1 : -1));
  };

  return (
    <div
      ref={mergedRef}
      role="tablist"
      onKeyDown={onKeyDown}
      onTouchStart={onTouchStart}
      onTouchEnd={onTouchEnd}
      className={cx(
        'cd-tabs',
        variant === 'fullWidth' && 'cd-tabs-fullwidth',
        variant === 'scrollable' && 'cd-tabs-scrollable',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      {descriptors.map((item, index) => {
        const { child, value: tabValue } = item;
        if (!isValidElement(child)) return child;
        const active = value === tabValue;
        return cloneElement(child, {
          __index: index,
          __selected: active,
          __tabbable: active || (activeIndex === -1 && index === firstEnabled),
          __tabId: `${baseId}-tab-${index}`,
          __panelId: `${baseId}-panel-${index}`,
          onClick: event => {
            child.props.onClick?.(event);
            if (!event.defaultPrevented && tabValue !== value) onChange?.(event, tabValue);
          },
        });
      })}
      {indicator ? (
        <span
          className="cd-tabs-indicator"
          aria-hidden="true"
          style={{ width: indicator.width, transform: `translateX(${indicator.left}px)` }}
        />
      ) : null}
    </div>
  );
});

export const Tab = forwardRef(function Tab(
  {
    label,
    value: _value,
    __index,
    __selected = false,
    __tabbable,
    __tabId,
    __panelId,
    disabled = false,
    onClick,
    sx,
    className,
    children,
    ...rest
  },
  ref,
) {
  return (
    <button
      ref={ref}
      type="button"
      role="tab"
      id={__tabId}
      aria-selected={__selected}
      aria-controls={__panelId}
      tabIndex={__tabbable === undefined ? undefined : __tabbable ? 0 : -1}
      data-tab-index={__index}
      disabled={disabled}
      onClick={onClick}
      className={cx('cd-tab', __selected && 'cd-tab-active', className, sxClass(sx))}
      {...rest}
    >
      {label ?? children}
    </button>
  );
});

// TabPanel renders the content of one tab. Pass the same `owner` id as the
// Tabs `id` (and the tab's 0-based index) to link aria-controls and
// aria-labelledby in both directions.
export const TabPanel = forwardRef(function TabPanel({ owner, index = 0, sx, className, children, ...rest }, ref) {
  const linked = Boolean(owner) && Number.isInteger(index);
  return (
    <div
      ref={ref}
      role="tabpanel"
      id={linked ? `${owner}-panel-${index}` : undefined}
      aria-labelledby={linked ? `${owner}-tab-${index}` : undefined}
      className={cx('cd-tab-panel', className, sxClass(sx))}
      {...rest}
    >
      {children}
    </div>
  );
});

// ---------------------------------------------------------------------------
// ToggleButtonGroup / ToggleButton
// ---------------------------------------------------------------------------

const ToggleContext = createContext(null);

export const ToggleButtonGroup = forwardRef(function ToggleButtonGroup(
  {
    exclusive = false,
    value,
    defaultValue,
    onChange,
    disabled = false,
    size = 'medium',
    color: _color,
    fullWidth = false,
    sx,
    className,
    children,
    ...rest
  },
  ref,
) {
  const controlled = value !== undefined;
  const [inner, setInner] = useState(() => defaultValue ?? (exclusive ? null : []));
  const current = controlled ? value : inner;
  const groupRef = useRef(null);
  const drag = useRef(null);
  const suppressClick = useRef(false);
  const [indicator, setIndicator] = useState(null);
  const mergedRef = node => {
    groupRef.current = node;
    if (typeof ref === 'function') ref(node);
    else if (ref) ref.current = node;
  };

  const setValue = (event, nextValue, force = false) => {
    let next;
    if (exclusive) {
      if (nextValue === null || nextValue === undefined) next = null;
      else if (force) next = nextValue;
      else next = current === nextValue ? null : nextValue;
    } else {
      const list = Array.isArray(current) ? current : [];
      if (force) next = list.includes(nextValue) ? list : [...list, nextValue];
      else next = list.includes(nextValue) ? list.filter(item => item !== nextValue) : [...list, nextValue];
    }
    if (!controlled) setInner(next);
    onChange?.(event, next);
  };
  const toggle = (event, nextValue) => {
    if (suppressClick.current) {
      suppressClick.current = false;
      return;
    }
    setValue(event, nextValue, false);
  };

  useLayoutEffect(() => {
    const node = groupRef.current;
    if (!node) return undefined;
    const measure = () => {
      const active = node.querySelector('.cd-toggle-selected');
      if (!active) {
        setIndicator(null);
        return;
      }
      const box = node.getBoundingClientRect();
      const rect = active.getBoundingClientRect();
      const cs = getComputedStyle(node);
      const borderLeft = parseFloat(cs.borderLeftWidth) || 0;
      const borderTop = parseFloat(cs.borderTopWidth) || 0;
      setIndicator({
        left: rect.left - box.left - borderLeft,
        top: rect.top - box.top - borderTop,
        width: rect.width,
        height: rect.height,
      });
    };
    measure();
    const raf = requestAnimationFrame(measure);
    const observer = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(measure) : null;
    observer?.observe(node);
    window.addEventListener('resize', measure);
    return () => {
      cancelAnimationFrame(raf);
      observer?.disconnect();
      window.removeEventListener('resize', measure);
    };
  }, [current, children]);

  const descriptors = Children.toArray(children)
    .filter(isValidElement)
    .map(child => ({ value: child.props.value, disabled: !!child.props.disabled }));

  const selectUnderPointer = (clientX, clientY, event) => {
    const node = groupRef.current;
    if (!node) return;
    const hit = document.elementFromPoint(clientX, clientY)?.closest?.('.cd-toggle');
    if (!hit || !node.contains(hit)) return;
    const index = Number(hit.getAttribute('data-toggle-index'));
    const item = Number.isInteger(index) ? descriptors[index] : null;
    if (!item || item.disabled || item.value === undefined || item.value === current) return;
    suppressClick.current = true;
    window.CubeDockNative?.haptic?.();
    setValue(event, item.value, true);
  };
  const onPointerDown = event => {
    suppressClick.current = false;
    if (disabled || !exclusive) return;
    const hit = event.target?.closest?.('.cd-toggle');
    if (!hit || hit.disabled) return;
    drag.current = { pointerId: event.pointerId, startX: event.clientX, startY: event.clientY, active: false };
  };
  const onPointerMove = event => {
    const session = drag.current;
    if (!session || session.pointerId !== event.pointerId) return;
    if (event.pointerType === 'mouse' && event.buttons === 0) {
      drag.current = null;
      return;
    }
    if (!session.active) {
      const moved = Math.hypot(event.clientX - session.startX, event.clientY - session.startY);
      if (moved < 8) return;
      session.active = true;
    }
    selectUnderPointer(event.clientX, event.clientY, event);
  };
  const endDrag = () => {
    drag.current = null;
    if (suppressClick.current) {
      setTimeout(() => {
        suppressClick.current = false;
      }, 60);
    }
  };

  return (
    <div
      ref={mergedRef}
      role="group"
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={endDrag}
      onPointerCancel={endDrag}
      className={cx(
        'cd-toggle-group',
        size === 'small' && 'cd-toggle-group-size-small',
        fullWidth && 'cd-toggle-group-fullwidth',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      {indicator ? (
        <span
          className="cd-toggle-indicator"
          aria-hidden="true"
          style={{
            width: indicator.width,
            height: indicator.height,
            transform: `translate(${indicator.left}px, ${indicator.top}px)`,
          }}
        />
      ) : null}
      <ToggleContext.Provider value={{ current, exclusive, disabled, toggle }}>
        {Children.map(children, (child, index) =>
          isValidElement(child) ? cloneElement(child, { __groupIndex: index }) : child,
        )}
      </ToggleContext.Provider>
    </div>
  );
});

export const ToggleButton = forwardRef(function ToggleButton(
  { value, selected, disabled = false, onClick, sx, className, children, __groupIndex, ...rest },
  ref,
) {
  const ctx = useContext(ToggleContext);
  const isSelected = ctx
    ? ctx.exclusive
      ? ctx.current === value
      : Array.isArray(ctx.current) && ctx.current.includes(value)
    : !!selected;
  const isDisabled = disabled || (ctx && ctx.disabled);
  return (
    <button
      ref={ref}
      type="button"
      aria-pressed={isSelected}
      disabled={isDisabled}
      data-toggle-index={__groupIndex}
      className={cx('cd-toggle', isSelected && 'cd-toggle-selected', className, sxClass(sx))}
      onClick={event => {
        onClick?.(event);
        if (!event.defaultPrevented && ctx) ctx.toggle(event, value ?? null);
      }}
      {...rest}
    >
      {children}
    </button>
  );
});

// ---------------------------------------------------------------------------
// Accordion
// ---------------------------------------------------------------------------

const AccordionContext = createContext(null);

export const Accordion = forwardRef(function Accordion(
  {
    expanded,
    defaultExpanded = false,
    onChange,
    disabled = false,
    disableGutters: _disableGutters,
    square: _square,
    elevation: _elevation,
    sx,
    className,
    children,
    ...rest
  },
  ref,
) {
  const controlled = expanded !== undefined;
  const [inner, setInner] = useState(defaultExpanded);
  const isOpen = controlled ? expanded : inner;
  const toggle = event => {
    const next = !isOpen;
    if (!controlled) setInner(next);
    onChange?.(event, next);
  };
  return (
    <div ref={ref} className={cx('cd-accordion', className, sxClass(sx))} {...rest}>
      <AccordionContext.Provider value={{ expanded: isOpen, toggle, disabled }}>{children}</AccordionContext.Provider>
    </div>
  );
});

export const AccordionSummary = forwardRef(function AccordionSummary(
  { expandIcon, children, sx, className, onClick, ...rest },
  ref,
) {
  const ctx = useContext(AccordionContext);
  const expanded = ctx?.expanded;
  return (
    <button
      ref={ref}
      type="button"
      aria-expanded={expanded}
      disabled={ctx?.disabled}
      className={cx('cd-accordion-summary', expanded && 'cd-accordion-summary-expanded', className, sxClass(sx))}
      onClick={event => {
        onClick?.(event);
        if (!event.defaultPrevented) ctx?.toggle(event);
      }}
      {...rest}
    >
      <span className="cd-accordion-summary-content">{children}</span>
      {expandIcon ? <span className="cd-accordion-icon">{expandIcon}</span> : null}
    </button>
  );
});

export const AccordionDetails = forwardRef(function AccordionDetails({ sx, className, children, ...rest }, ref) {
  const ctx = useContext(AccordionContext);
  const expanded = ctx ? ctx.expanded : true;
  return (
    <div ref={ref} hidden={!expanded} className={cx('cd-accordion-details', className, sxClass(sx))} {...rest}>
      {children}
    </div>
  );
});

// ---------------------------------------------------------------------------
// Stepper
// ---------------------------------------------------------------------------

const StepperContext = createContext({ activeStep: 0, count: 0 });

export const Stepper = forwardRef(function Stepper(
  { activeStep = 0, alternativeLabel = true, sx, className, children, ...rest },
  ref,
) {
  const items = Children.toArray(children);
  return (
    <div
      ref={ref}
      className={cx('cd-stepper', alternativeLabel && 'cd-stepper-alternative', className, sxClass(sx))}
      {...rest}
    >
      <StepperContext.Provider value={{ activeStep, count: items.length }}>
        {items.map((child, index) => (isValidElement(child) ? cloneElement(child, { __index: index }) : child))}
      </StepperContext.Provider>
    </div>
  );
});

export const Step = forwardRef(function Step({ __index = 0, sx, className, children, ...rest }, ref) {
  const { activeStep, count } = useContext(StepperContext);
  const status = __index < activeStep ? 'completed' : __index === activeStep ? 'active' : 'upcoming';
  return (
    <div ref={ref} className={cx('cd-step', `cd-step-${status}`, className, sxClass(sx))} {...rest}>
      {__index < count - 1 ? <span className="cd-step-connector" aria-hidden="true" /> : null}
      <span className="cd-step-circle">{__index + 1}</span>
      {children}
    </div>
  );
});

export const StepLabel = forwardRef(function StepLabel({ children, sx, className, ...rest }, ref) {
  return (
    <span ref={ref} className={cx('cd-step-label', className, sxClass(sx))} {...rest}>
      {children}
    </span>
  );
});
