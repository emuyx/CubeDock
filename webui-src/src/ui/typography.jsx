import React, { forwardRef } from 'react';
import { cx, extractSystemProps, sxClass, tokenColor } from './sx.js';

const DEFAULT_TAG = {
  h1: 'h1',
  h2: 'h2',
  h3: 'h3',
  h4: 'h4',
  h5: 'h5',
  h6: 'h6',
  subtitle1: 'h6',
  subtitle2: 'h6',
  body1: 'p',
  body2: 'p',
  caption: 'span',
  overline: 'span',
  button: 'span',
};

export const Typography = forwardRef(function Typography(
  { variant = 'body1', component, color, align, noWrap, gutterBottom, sx, className, style, children, ...rest },
  ref,
) {
  const Component = component || DEFAULT_TAG[variant] || 'span';
  const base = {};
  if (color) base.color = tokenColor(color);
  if (align) base.textAlign = align;
  if (noWrap) {
    base.whiteSpace = 'nowrap';
    base.overflow = 'hidden';
    base.textOverflow = 'ellipsis';
  }
  if (gutterBottom) base.marginBottom = '0.35em';
  const { system, rest: domProps } = extractSystemProps(rest);
  const merged = { ...base, ...system, ...(sx && typeof sx === 'object' && !Array.isArray(sx) ? sx : null) };
  const sxName = typeof sx === 'function' || Array.isArray(sx) ? sxClass(sx) : '';
  const classNames = cx(`cd-type cd-type-${variant}`, className, sxClass(merged), sxName);
  return (
    <Component ref={ref} className={classNames} style={style} {...domProps}>
      {children}
    </Component>
  );
});
