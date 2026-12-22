import React, { forwardRef, useEffect } from 'react';
import { cx, sxClass } from './sx.js';
import { CheckCircleOutlined, Close, ErrorOutlineOutlined, InfoOutlined, WarningAmber } from './icons.jsx';

const ALERT_ICONS = {
  error: ErrorOutlineOutlined,
  warning: WarningAmber,
  success: CheckCircleOutlined,
  info: InfoOutlined,
};

export const Alert = forwardRef(function Alert(
  { severity = 'info', variant = 'standard', icon, onClose, action, sx, className, children, ...rest },
  ref,
) {
  const Icon = ALERT_ICONS[severity] || InfoOutlined;
  return (
    <div
      ref={ref}
      role="alert"
      className={cx(
        'cd-alert',
        `cd-alert-severity-${severity}`,
        variant !== 'standard' && `cd-alert-variant-${variant}`,
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      <span className="cd-alert-icon">{icon ?? <Icon />}</span>
      <div className="cd-alert-content">{children}</div>
      {action ? <div className="cd-alert-action">{action}</div> : null}
      {onClose ? (
        <button type="button" className="cd-alert-close" aria-label="关闭" onClick={onClose}>
          <Close />
        </button>
      ) : null}
    </div>
  );
});

export const CircularProgress = forwardRef(function CircularProgress(
  { size = 40, thickness: _thickness, color: _color, variant: _variant, sx, className, ...rest },
  ref,
) {
  const dimension = typeof size === 'number' ? size : undefined;
  return (
    <svg
      ref={ref}
      className={cx('cd-spinner', className, sxClass(sx))}
      style={dimension ? { width: dimension, height: dimension } : undefined}
      viewBox="22 22 44 44"
      role="progressbar"
      aria-label="加载中"
      {...rest}
    >
      <circle className="cd-spinner-circle" cx="44" cy="44" r="20.2" />
    </svg>
  );
});

export const LinearProgress = forwardRef(function LinearProgress({ value, variant, sx, className, ...rest }, ref) {
  const determinate = variant === 'determinate' || (variant === undefined && typeof value === 'number');
  const clamped = determinate && typeof value === 'number' ? Math.max(0, Math.min(100, value)) : 0;
  return (
    <div ref={ref} className={cx('cd-linear', className, sxClass(sx))} role="progressbar" {...rest}>
      <div
        className={cx('cd-linear-bar', !determinate && 'cd-linear-bar-indeterminate')}
        style={determinate ? { width: `${clamped}%` } : undefined}
      />
    </div>
  );
});

export const Chip = forwardRef(function Chip(
  {
    label,
    icon,
    onDelete,
    size = 'medium',
    color,
    variant = 'filled',
    clickable: _clickable,
    sx,
    className,
    onClick,
    onKeyDown,
    ...rest
  },
  ref,
) {
  const colorClass = color && color !== 'default' ? `cd-chip-color-${color}` : '';
  const isClickable = typeof onClick === 'function';
  return (
    <span
      ref={ref}
      role={isClickable ? 'button' : undefined}
      tabIndex={isClickable ? 0 : undefined}
      onClick={onClick}
      onKeyDown={
        isClickable
          ? event => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                onClick(event);
              }
              onKeyDown?.(event);
            }
          : onKeyDown
      }
      className={cx(
        'cd-chip',
        size === 'small' && 'cd-chip-size-small',
        variant === 'outlined' && 'cd-chip-variant-outlined',
        colorClass,
        isClickable && 'cd-chip-clickable',
        className,
        sxClass(sx),
      )}
      {...rest}
    >
      {icon ?? null}
      <span className="cd-chip-label">{label}</span>
      {onDelete ? (
        <button
          type="button"
          className="cd-chip-delete"
          aria-label={typeof label === 'string' ? `删除 ${label}` : '删除'}
          onClick={event => {
            event.stopPropagation();
            onDelete(event);
          }}
        >
          <Close />
        </button>
      ) : null}
    </span>
  );
});

export const Avatar = forwardRef(function Avatar({ src, alt = '', children, sx, className, ...rest }, ref) {
  return (
    <span ref={ref} className={cx('cd-avatar', className, sxClass(sx))} {...rest}>
      {src ? <img src={src} alt={alt} /> : children}
    </span>
  );
});

export const Snackbar = forwardRef(function Snackbar(
  { open, autoHideDuration = null, onClose, anchorOrigin: _anchorOrigin, sx, className, children, ...rest },
  ref,
) {
  useEffect(() => {
    if (!open || !autoHideDuration) return undefined;
    const timer = setTimeout(() => onClose?.(null, 'timeout'), autoHideDuration);
    return () => clearTimeout(timer);
  }, [open, autoHideDuration, onClose]);

  if (!open) return null;
  return (
    <div ref={ref} className={cx('cd-snackbar', className, sxClass(sx))} {...rest}>
      {children}
    </div>
  );
});
