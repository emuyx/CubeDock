import React, { forwardRef } from 'react';
import { cx, sxClass } from './sx.js';

export const Button = forwardRef(function Button(
  {
    variant = 'text',
    color = 'primary',
    size = 'medium',
    fullWidth,
    startIcon,
    endIcon,
    component,
    children,
    sx,
    className,
    disabled = false,
    type,
    href,
    loading = false,
    ...rest
  },
  ref,
) {
  const Component = component || (href ? 'a' : 'button');
  const isButton = Component === 'button';
  const isDisabled = disabled || loading;
  const classes = cx(
    'cd-btn',
    `cd-btn-variant-${variant}`,
    `cd-btn-color-${color || 'primary'}`,
    size !== 'medium' && `cd-btn-size-${size}`,
    fullWidth && 'cd-btn-full-width',
    isDisabled && 'cd-btn-disabled',
    className,
    sxClass(sx),
  );
  const spinner = loading ? (
    <span className="cd-btn-start-icon cd-btn-loading" aria-hidden="true">
      <span className="cd-btn-spinner" />
    </span>
  ) : startIcon ? (
    <span className="cd-btn-start-icon">{startIcon}</span>
  ) : null;
  return (
    <Component
      ref={ref}
      className={classes}
      disabled={isButton ? isDisabled : undefined}
      aria-disabled={!isButton && isDisabled ? true : undefined}
      type={isButton ? type || 'button' : type}
      href={href}
      {...rest}
    >
      {spinner}
      {children}
      {endIcon ? <span className="cd-btn-end-icon">{endIcon}</span> : null}
    </Component>
  );
});

export const IconButton = forwardRef(function IconButton(
  { color = 'default', size = 'medium', edge, component, type = 'button', sx, className, children, disabled, ...rest },
  ref,
) {
  const Component = component || 'button';
  const isButton = Component === 'button';
  const classes = cx(
    'cd-icon-btn',
    size === 'small' && 'cd-icon-btn-size-small',
    color && color !== 'default' && `cd-icon-btn-color-${color}`,
    edge && `cd-icon-btn-edge-${edge}`,
    className,
    sxClass(sx),
  );
  return (
    <Component
      ref={ref}
      className={classes}
      type={isButton ? type : undefined}
      disabled={isButton ? disabled : undefined}
      {...rest}
    >
      {children}
    </Component>
  );
});

export const ButtonBase = forwardRef(function ButtonBase(
  { component, type = 'button', sx, className, children, disabled, ...rest },
  ref,
) {
  const Component = component || 'button';
  const isButton = Component === 'button';
  return (
    <Component
      ref={ref}
      className={cx('cd-btn-base', className, sxClass(sx))}
      type={isButton ? type : undefined}
      disabled={isButton ? disabled : undefined}
      {...rest}
    >
      {children}
    </Component>
  );
});
