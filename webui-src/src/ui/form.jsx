import React, {
  Children,
  Fragment,
  forwardRef,
  isValidElement,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from 'react';
import { createPortal } from 'react-dom';
import { cx, sxClass } from './sx.js';
import { ArrowDropDown, Check, Remove } from './icons.jsx';
import { Chip } from './feedback.jsx';
import { useAnchoredPosition, useClickOutside, useEscape } from './hooks.js';

function assignRef(target, node) {
  if (!target) return;
  if (typeof target === 'function') target(node);
  else target.current = node;
}

// ---------------------------------------------------------------------------
// TextField
// ---------------------------------------------------------------------------

export const TextField = forwardRef(function TextField(
  {
    variant = 'outlined',
    label,
    helperText,
    error = false,
    size = 'medium',
    fullWidth = false,
    select = false,
    multiline = false,
    rows,
    maxRows: _maxRows,
    minRows,
    type = 'text',
    value,
    defaultValue,
    onChange,
    onKeyDown,
    onBlur,
    onFocus,
    onPaste,
    placeholder,
    disabled = false,
    required = false,
    autoFocus = false,
    autoComplete,
    name,
    id,
    slotProps,
    InputProps,
    inputProps,
    InputLabelProps: _InputLabelProps,
    sx,
    className,
    style,
    inputRef,
    children,
    ...rest
  },
  ref,
) {
  const generatedId = useId();
  const fieldId = id || `cd-field-${generatedId.replace(/:/g, '')}`;
  const inputSlot = slotProps?.input || InputProps || {};
  const htmlInputSlot = slotProps?.htmlInput || inputProps || {};
  const hasLabel = label !== undefined && label !== null && label !== '';
  const rootClass = cx(
    'cd-field',
    `cd-field-${variant}`,
    size === 'small' && 'cd-field-size-small',
    fullWidth && 'cd-field-full',
    error && 'cd-field-error',
    disabled && 'cd-field-disabled',
    className,
    sxClass(sx),
  );
  const boxClass = cx('cd-field-box', inputSlot.className, inputSlot.sx ? sxClass(inputSlot.sx) : '');
  const {
    startAdornment,
    endAdornment,
    readOnly,
    disableUnderline: _disableUnderline,
    sx: _inputSx,
    className: _inputClassName,
    ...inputSlotRest
  } = inputSlot;
  const { ref: htmlRef, style: htmlStyle, ...htmlRest } = htmlInputSlot;

  let control;
  if (select) {
    control = (
      <Select
        value={value}
        defaultValue={defaultValue}
        onChange={onChange}
        disabled={disabled}
        size={size}
        name={name}
        id={fieldId}
        fullWidth
      >
        {children}
      </Select>
    );
  } else if (multiline) {
    control = (
      <textarea
        ref={node => {
          assignRef(inputRef, node);
          assignRef(htmlRef, node);
        }}
        id={fieldId}
        name={name}
        className="cd-field-input"
        style={htmlStyle}
        value={value}
        defaultValue={defaultValue}
        onChange={onChange}
        onKeyDown={onKeyDown}
        onBlur={onBlur}
        onFocus={onFocus}
        onPaste={onPaste}
        placeholder={placeholder}
        disabled={disabled}
        required={required}
        readOnly={readOnly}
        autoFocus={autoFocus}
        autoComplete={autoComplete}
        rows={rows ?? minRows ?? 3}
        {...inputSlotRest}
        {...htmlRest}
      />
    );
  } else {
    control = (
      <input
        ref={node => {
          assignRef(inputRef, node);
          assignRef(htmlRef, node);
        }}
        id={fieldId}
        name={name}
        type={type}
        className="cd-field-input"
        style={htmlStyle}
        value={value}
        defaultValue={defaultValue}
        onChange={onChange}
        onKeyDown={onKeyDown}
        onBlur={onBlur}
        onFocus={onFocus}
        onPaste={onPaste}
        placeholder={placeholder}
        disabled={disabled}
        required={required}
        readOnly={readOnly}
        autoFocus={autoFocus}
        autoComplete={autoComplete}
        {...inputSlotRest}
        {...htmlRest}
      />
    );
  }

  return (
    <div ref={ref} className={rootClass} style={style} {...rest}>
      {hasLabel ? (
        <label className="cd-field-label" htmlFor={fieldId}>
          {label}
          {required ? <span className="cd-field-required"> *</span> : null}
        </label>
      ) : null}
      <div className={boxClass}>
        {startAdornment ?? null}
        {control}
        {endAdornment ?? null}
      </div>
      {helperText ? (
        <span className={cx('cd-field-helper', error && 'cd-field-helper-error')}>{helperText}</span>
      ) : null}
    </div>
  );
});

export const InputAdornment = forwardRef(function InputAdornment(
  { position: _position = 'end', sx, className, children, ...rest },
  ref,
) {
  return (
    <span ref={ref} className={cx('cd-adornment', className, sxClass(sx))} {...rest}>
      {children}
    </span>
  );
});

// ---------------------------------------------------------------------------
// Select (custom dropdown; children are MenuItem elements)
// ---------------------------------------------------------------------------

function collectOptions(children, out = []) {
  Children.forEach(children, child => {
    if (!isValidElement(child)) return;
    if (child.type === Fragment) {
      collectOptions(child.props.children, out);
      return;
    }
    if (child.props && 'value' in child.props) {
      out.push({ value: child.props.value, label: child.props.children, disabled: !!child.props.disabled });
    } else if (child.props && child.props.children) {
      collectOptions(child.props.children, out);
    }
  });
  return out;
}

export const Select = forwardRef(function Select(
  {
    value,
    defaultValue,
    onChange,
    children,
    disabled = false,
    size: _size = 'medium',
    sx,
    className,
    fullWidth: _fullWidth,
    displayEmpty = false,
    name,
    id,
    labelId,
    startAdornment,
    onOpen,
    onClose,
    ...rest
  },
  ref,
) {
  const options = useMemo(() => collectOptions(children), [children]);
  const controlled = value !== undefined;
  const [innerValue, setInnerValue] = useState(defaultValue);
  const current = controlled ? value : innerValue;
  const selected = options.find(option => option.value === current);
  const [open, setOpen] = useState(false);
  const triggerRef = useRef(null);
  const [paperRef, position] = useAnchoredPosition({
    open,
    anchorEl: triggerRef,
    anchorOrigin: { vertical: 'bottom', horizontal: 'left' },
    transformOrigin: { vertical: 'top', horizontal: 'left' },
    offset: 4,
    matchWidth: true,
  });
  const mergedRef = node => {
    triggerRef.current = node;
    if (typeof ref === 'function') ref(node);
    else if (ref) ref.current = node;
  };
  useEscape(() => {
    setOpen(false);
    onClose?.();
  }, open);
  useClickOutside(open, [triggerRef, paperRef], () => {
    setOpen(false);
    onClose?.();
  });

  useEffect(() => {
    if (!open) return undefined;
    const raf = requestAnimationFrame(() => {
      const node = paperRef.current;
      if (!node) return;
      const selectedNode =
        node.querySelector('[aria-selected="true"]') || node.querySelector('[role="option"]:not(.cd-option-disabled)');
      selectedNode?.focus({ preventScroll: true });
    });
    return () => cancelAnimationFrame(raf);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const openMenu = () => {
    if (disabled) return;
    setOpen(true);
    onOpen?.();
  };
  const closeMenu = () => {
    setOpen(false);
    onClose?.();
  };
  const commit = (option, event) => {
    if (option.disabled) return;
    if (!controlled) setInnerValue(option.value);
    onChange?.({ target: { value: option.value, name } }, option);
    closeMenu();
    triggerRef.current?.focus({ preventScroll: true });
  };

  const onTriggerKeyDown = event => {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp' || event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      if (!open) openMenu();
    }
  };
  const onListKeyDown = event => {
    const node = paperRef.current;
    if (!node) return;
    const items = [...node.querySelectorAll('[role="option"]:not(.cd-option-disabled)')];
    if (items.length === 0) return;
    const currentIndex = items.indexOf(document.activeElement);
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const delta = event.key === 'ArrowDown' ? 1 : -1;
      const next =
        currentIndex === -1 ? (delta > 0 ? 0 : items.length - 1) : (currentIndex + delta + items.length) % items.length;
      items[next].focus({ preventScroll: true });
    } else if (event.key === 'Home' || event.key === 'End') {
      event.preventDefault();
      items[event.key === 'Home' ? 0 : items.length - 1].focus({ preventScroll: true });
    } else if (event.key === 'Tab') {
      closeMenu();
    }
  };

  const showPlaceholder =
    !selected && (displayEmpty || true) && (current === '' || current === undefined || current === null);
  const displayLabel = selected
    ? selected.label
    : current !== '' && current !== undefined && current !== null && !displayEmpty
      ? String(current)
      : '';

  return (
    <div className={cx('cd-select', open && 'cd-select-open', className, sxClass(sx))} {...rest}>
      <button
        ref={mergedRef}
        id={id}
        type="button"
        className="cd-select-trigger"
        role="combobox"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-labelledby={labelId}
        disabled={disabled}
        onClick={() => (open ? closeMenu() : openMenu())}
        onKeyDown={onTriggerKeyDown}
      >
        {startAdornment ?? null}
        <span className={cx('cd-select-value', showPlaceholder && !displayLabel && 'cd-select-placeholder')}>
          {displayLabel || '请选择'}
        </span>
        <span className="cd-select-chevron" aria-hidden="true">
          <ArrowDropDown />
        </span>
      </button>
      {open
        ? createPortal(
            <div
              ref={paperRef}
              role="listbox"
              tabIndex={-1}
              className="cd-menu-paper"
              style={
                position ? { top: position.top, left: position.left, width: position.width } : { visibility: 'hidden' }
              }
              onKeyDown={onListKeyDown}
            >
              {options.map(option => (
                <button
                  key={String(option.value)}
                  type="button"
                  role="option"
                  aria-selected={option === selected}
                  disabled={option.disabled}
                  className={cx(
                    'cd-option',
                    option === selected && 'cd-option-selected',
                    option.disabled && 'cd-option-disabled',
                  )}
                  onMouseDown={event => event.preventDefault()}
                  onClick={event => commit(option, event)}
                >
                  {option.label}
                </button>
              ))}
            </div>,
            document.body,
          )
        : null}
    </div>
  );
});

// ---------------------------------------------------------------------------
// Autocomplete
// ---------------------------------------------------------------------------

export const Autocomplete = forwardRef(function Autocomplete(
  {
    options = [],
    value,
    defaultValue,
    inputValue,
    onChange,
    onInputChange,
    freeSolo = false,
    multiple = false,
    disabled = false,
    getOptionLabel = option => (typeof option === 'string' ? option : (option?.label ?? '')),
    renderInput,
    noOptionsText = '没有选项',
    sx,
    className,
    size,
    ...rest
  },
  ref,
) {
  const autoId = useId().replace(/:/g, '');
  const rootRef = useRef(null);
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);
  const [innerInput, setInnerInput] = useState(() =>
    multiple
      ? ''
      : (inputValue ?? (value !== undefined && value !== null ? getOptionLabel(value) : (defaultValue ?? ''))),
  );
  const committedValue = value !== undefined ? value : defaultValue;
  const inputText = multiple ? innerInput : (inputValue ?? innerInput);
  const query = multiple ? innerInput : String(inputText ?? '');
  const [paperRef, position] = useAnchoredPosition({
    open,
    anchorEl: rootRef,
    anchorOrigin: { vertical: 'bottom', horizontal: 'left' },
    transformOrigin: { vertical: 'top', horizontal: 'left' },
    offset: 4,
    matchWidth: true,
  });
  useEscape(() => setOpen(false), open);
  useClickOutside(open, [rootRef, paperRef], () => setOpen(false));

  const filtered = useMemo(() => {
    if (!query) return options;
    const needle = query.toLowerCase();
    return options.filter(option => getOptionLabel(option).toLowerCase().includes(needle));
  }, [options, query, getOptionLabel]);

  const values = Array.isArray(committedValue) ? committedValue : [];
  const isSelected = option => values.some(item => item === option || getOptionLabel(item) === getOptionLabel(option));

  const emitInput = (event, next, reason) => {
    if (multiple) setInnerInput(next);
    else if (inputValue === undefined) setInnerInput(next);
    onInputChange?.(event, next, reason);
  };

  const selectOption = option => {
    const label = getOptionLabel(option);
    if (multiple) {
      const next = isSelected(option) ? values : [...values, option];
      onChange?.({ target: { value: next } }, next);
      emitInput({}, '', 'reset');
      setActiveIndex(-1);
    } else {
      emitInput({}, label, 'reset');
      onChange?.({ target: { value: option } }, option);
      setOpen(false);
    }
  };

  const removeValue = option => {
    const next = values.filter(item => item !== option && getOptionLabel(item) !== getOptionLabel(option));
    onChange?.({ target: { value: next } }, next);
  };

  const handleInputChange = event => {
    const next = event.target.value;
    emitInput(event, next, 'input');
    setOpen(true);
    setActiveIndex(-1);
  };

  const handleKeyDown = event => {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      if (!open) setOpen(true);
      else if (filtered.length > 0) setActiveIndex(index => (index + 1) % filtered.length);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      if (open && filtered.length > 0) setActiveIndex(index => (index - 1 + filtered.length) % filtered.length);
    } else if (event.key === 'Enter') {
      if (open && activeIndex >= 0 && filtered[activeIndex] !== undefined) {
        event.preventDefault();
        selectOption(filtered[activeIndex]);
      } else if (freeSolo && !multiple && query) {
        emitInput(event, query, 'reset');
        onChange?.({ target: { value: query } }, query);
        setOpen(false);
      }
    } else if (event.key === 'Escape' && open) {
      setOpen(false);
    } else if (event.key === 'Backspace' && multiple && innerInput === '' && values.length > 0) {
      removeValue(values[values.length - 1]);
    }
  };

  const chips = multiple
    ? values.map(option => (
        <Chip
          key={getOptionLabel(option)}
          size="small"
          label={getOptionLabel(option)}
          onDelete={() => removeValue(option)}
        />
      ))
    : null;
  const params = {
    id: `cd-ac-${autoId}`,
    value: inputText,
    onChange: handleInputChange,
    onKeyDown: handleKeyDown,
    onFocus: () => setOpen(true),
    onBlur: () => {},
    disabled,
    size,
    fullWidth: true,
    autoComplete: 'off',
    slotProps: {
      htmlInput: { autoComplete: 'off', role: 'combobox', 'aria-expanded': open, 'aria-autocomplete': 'list' },
      input: {
        ...(chips && chips.length > 0
          ? { startAdornment: <div className="cd-ac-chips">{chips}</div>, sx: { flexWrap: 'wrap' } }
          : null),
      },
    },
  };
  const inputElement = renderInput ? renderInput(params) : <TextField {...params} />;

  return (
    <div ref={ref} className={cx('cd-autocomplete', className, sxClass(sx))} {...rest}>
      <div ref={rootRef}>{inputElement}</div>
      {open
        ? createPortal(
            <div
              ref={paperRef}
              role="listbox"
              className="cd-menu-paper cd-autocomplete-list"
              style={
                position ? { top: position.top, left: position.left, width: position.width } : { visibility: 'hidden' }
              }
            >
              {filtered.length === 0 ? (
                <div className="cd-autocomplete-empty">{noOptionsText}</div>
              ) : (
                filtered.map((option, index) => (
                  <button
                    key={`${getOptionLabel(option)}-${index}`}
                    type="button"
                    role="option"
                    aria-selected={multiple ? isSelected(option) : option === committedValue}
                    className={cx(
                      'cd-option',
                      index === activeIndex && 'cd-option-active',
                      (multiple ? isSelected(option) : option === committedValue) && 'cd-option-selected',
                    )}
                    onMouseDown={event => event.preventDefault()}
                    onMouseEnter={() => setActiveIndex(index)}
                    onClick={() => selectOption(option)}
                  >
                    {getOptionLabel(option)}
                  </button>
                ))
              )}
            </div>,
            document.body,
          )
        : null}
    </div>
  );
});

// ---------------------------------------------------------------------------
// Checkbox / Radio / Switch / FormControlLabel
// ---------------------------------------------------------------------------

function useControllable(checked, defaultChecked) {
  const controlled = checked !== undefined;
  const [inner, setInner] = useState(!!defaultChecked);
  return [controlled ? !!checked : inner, next => (controlled ? null : setInner(next))];
}

export const Checkbox = forwardRef(function Checkbox(
  {
    checked,
    defaultChecked,
    indeterminate = false,
    onChange,
    disabled = false,
    size = 'medium',
    color: _color,
    edge,
    disableRipple: _disableRipple,
    inputProps,
    sx,
    className,
    name,
    value,
    tabIndex,
    ...rest
  },
  ref,
) {
  const [isChecked, setInner] = useControllable(checked, defaultChecked);
  const innerRef = useRef(null);
  useEffect(() => {
    if (innerRef.current) innerRef.current.indeterminate = !!indeterminate;
  }, [indeterminate]);
  return (
    <span
      ref={ref}
      className={cx(
        'cd-check',
        isChecked && 'cd-check-checked',
        indeterminate && 'cd-check-indeterminate',
        size === 'small' && 'cd-check-size-small',
        disabled && 'cd-check-disabled',
        edge === 'start' && 'cd-check-edge-start',
        edge === 'end' && 'cd-check-edge-end',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      <input
        ref={innerRef}
        type="checkbox"
        name={name}
        value={value}
        checked={checked !== undefined ? !!checked : undefined}
        defaultChecked={checked === undefined ? defaultChecked : undefined}
        disabled={disabled}
        readOnly={checked !== undefined && !onChange}
        tabIndex={tabIndex}
        onChange={event => {
          setInner(event.target.checked);
          onChange?.(event);
        }}
        {...inputProps}
      />
      <span className="cd-check-box">{indeterminate && !isChecked ? <Remove /> : <Check />}</span>
    </span>
  );
});

export const Radio = forwardRef(function Radio(
  { checked, defaultChecked, onChange, disabled = false, name, value, tabIndex, inputProps, sx, className, ...rest },
  ref,
) {
  const [isChecked, setInner] = useControllable(checked, defaultChecked);
  return (
    <span
      ref={ref}
      className={cx(
        'cd-radio',
        isChecked && 'cd-radio-checked',
        disabled && 'cd-radio-disabled',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      <input
        type="radio"
        name={name}
        value={value}
        checked={checked !== undefined ? !!checked : undefined}
        defaultChecked={checked === undefined ? defaultChecked : undefined}
        disabled={disabled}
        readOnly={checked !== undefined && !onChange}
        tabIndex={tabIndex}
        onChange={event => {
          setInner(event.target.checked);
          onChange?.(event);
        }}
        {...inputProps}
      />
      <span className="cd-radio-box" />
    </span>
  );
});

export const Switch = forwardRef(function Switch(
  {
    checked,
    defaultChecked,
    onChange,
    disabled = false,
    size = 'medium',
    color: _color,
    edge,
    inputProps,
    sx,
    className,
    name,
    value,
    tabIndex,
    ...rest
  },
  ref,
) {
  const [isChecked, setInner] = useControllable(checked, defaultChecked);
  const dragState = useRef(null);
  const suppressClick = useRef(false);
  const [dragOffset, setDragOffset] = useState(null);
  const travel = size === 'small' ? 14 : 16;

  const beginDrag = event => {
    suppressClick.current = false;
    if (disabled) return;
    if (event.pointerType === 'mouse' && event.button !== 0) return;
    const start = {
      id: event.pointerId,
      x: event.clientX,
      checked: isChecked,
      moved: false,
    };
    dragState.current = start;
    const move = moveEvent => {
      const state = dragState.current;
      if (!state || moveEvent.pointerId !== state.id) return;
      const dx = moveEvent.clientX - state.x;
      if (Math.abs(dx) > 5) state.moved = true;
      if (!state.moved) return;
      const base = state.checked ? travel : 0;
      setDragOffset(Math.max(0, Math.min(travel, base + dx)));
    };
    const finish = endEvent => {
      const state = dragState.current;
      if (!state || endEvent.pointerId !== state.id) return;
      dragState.current = null;
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', finish);
      window.removeEventListener('pointercancel', finish);
      setDragOffset(null);
      if (!state.moved) return;
      const dx = endEvent.clientX - state.x;
      const nextChecked = state.checked ? dx > -travel / 2 : dx > travel / 2;
      suppressClick.current = true;
      setTimeout(() => {
        suppressClick.current = false;
      }, 80);
      if (nextChecked !== state.checked) {
        setInner(nextChecked);
        onChange?.({ target: { checked: nextChecked, name, value } });
      }
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', finish);
    window.addEventListener('pointercancel', finish);
  };

  return (
    <span
      ref={ref}
      onPointerDown={beginDrag}
      className={cx(
        'cd-switch',
        isChecked && 'cd-switch-checked',
        size === 'small' && 'cd-switch-size-small',
        disabled && 'cd-switch-disabled',
        edge === 'start' && 'cd-switch-edge-start',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      <input
        type="checkbox"
        role="switch"
        name={name}
        value={value}
        checked={checked !== undefined ? !!checked : undefined}
        defaultChecked={checked === undefined ? defaultChecked : undefined}
        disabled={disabled}
        readOnly={checked !== undefined && !onChange}
        tabIndex={tabIndex}
        onClickCapture={event => {
          if (suppressClick.current) {
            suppressClick.current = false;
            event.preventDefault();
            event.stopPropagation();
          }
        }}
        onChange={event => {
          setInner(event.target.checked);
          onChange?.(event);
        }}
        {...inputProps}
      />
      <span className="cd-switch-track">
        <span
          className="cd-switch-thumb"
          style={dragOffset !== null ? { transform: `translateX(${dragOffset}px)`, transition: 'none' } : undefined}
        />
      </span>
    </span>
  );
});

export const FormControlLabel = forwardRef(function FormControlLabel(
  { control, label, labelPlacement = 'end', disabled = false, sx, className, ...rest },
  ref,
) {
  return (
    <label
      ref={ref}
      className={cx(
        'cd-fcl',
        disabled && 'cd-fcl-disabled',
        labelPlacement === 'start' && 'cd-fcl-start',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      {control}
      {label !== undefined && label !== null ? <span className="cd-fcl-label">{label}</span> : null}
    </label>
  );
});

// ---------------------------------------------------------------------------
// Slider
// ---------------------------------------------------------------------------

export const Slider = forwardRef(function Slider(
  {
    min = 0,
    max = 100,
    step = 1,
    value,
    defaultValue,
    onChange,
    disabled = false,
    marks = false,
    valueLabelDisplay: _valueLabelDisplay,
    orientation: _orientation,
    color: _color,
    'aria-label': ariaLabel,
    'aria-labelledby': ariaLabelledBy,
    sx,
    className,
    ...rest
  },
  ref,
) {
  const controlled = value !== undefined;
  const [inner, setInner] = useState(defaultValue ?? min);
  const current = controlled ? value : inner;
  const range = max - min || 1;
  const markList = Array.isArray(marks)
    ? marks
    : marks === true
      ? Array.from({ length: Math.floor((max - min) / step) + 1 }, (_, i) => ({ value: min + i * step }))
      : [];
  return (
    <div ref={ref} className={cx('cd-slider', className, sxClass(sx))} {...rest}>
      <input
        className="cd-slider-input"
        type="range"
        min={min}
        max={max}
        step={step}
        value={current}
        disabled={disabled}
        aria-label={ariaLabel}
        aria-labelledby={ariaLabelledBy}
        onChange={event => {
          const next = Number(event.target.value);
          if (!controlled) setInner(next);
          onChange?.(event, next);
        }}
      />
      {markList.length > 0 ? (
        <div className="cd-slider-marks" aria-hidden="true">
          {markList.map((mark, index) => (
            <span
              key={`${mark.value}-${index}`}
              className="cd-slider-mark"
              style={{ left: `${((mark.value - min) / range) * 100}%` }}
            >
              {mark.label ?? ''}
            </span>
          ))}
        </div>
      ) : null}
    </div>
  );
});
