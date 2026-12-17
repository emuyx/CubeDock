import React, { Children, forwardRef, isValidElement } from 'react';
import { cx, extractSystemProps, sxClass } from './sx.js';

export const Divider = forwardRef(function Divider(
  { orientation: _orientation, flexItem, sx, className, ...rest },
  ref,
) {
  return <hr ref={ref} className={cx('cd-divider', flexItem && 'cd-divider-flex', className, sxClass(sx))} {...rest} />;
});

function mergeSystemProps(sx, rest) {
  const { system, rest: domProps } = extractSystemProps(rest);
  const hasSystem = Object.keys(system).length > 0;
  let mergedSx = sx;
  if (hasSystem) {
    if (typeof sx === 'function') mergedSx = theme => ({ ...system, ...sx(theme) });
    else mergedSx = { ...system, ...(sx || {}) };
  }
  return { mergedSx, domProps };
}

export const Box = forwardRef(function Box(
  { component: Component = 'div', sx, className, style, children, ...rest },
  ref,
) {
  const { mergedSx, domProps } = mergeSystemProps(sx, rest);
  return (
    <Component ref={ref} className={cx(className, sxClass(mergedSx))} style={style} {...domProps}>
      {children}
    </Component>
  );
});

export const Stack = forwardRef(function Stack(
  {
    component: Component = 'div',
    direction = 'column',
    spacing,
    divider,
    useFlexGap: _useFlexGap,
    alignItems,
    justifyContent,
    flexWrap,
    gap,
    rowGap,
    columnGap,
    sx,
    className,
    children,
    ...rest
  },
  ref,
) {
  const base = {
    display: 'flex',
    flexDirection: direction,
  };
  if (spacing !== undefined && spacing !== null) base.gap = spacing;
  if (gap !== undefined) base.gap = gap;
  if (rowGap !== undefined) base.rowGap = rowGap;
  if (columnGap !== undefined) base.columnGap = columnGap;
  if (alignItems !== undefined) base.alignItems = alignItems;
  if (justifyContent !== undefined) base.justifyContent = justifyContent;
  if (flexWrap !== undefined) base.flexWrap = flexWrap;

  let content = children;
  if (divider) {
    const items = Children.toArray(children);
    const stacked = [];
    items.forEach((child, index) => {
      if (index > 0) {
        const element = isValidElement(divider) ? React.cloneElement(divider) : divider;
        stacked.push(React.cloneElement(element, { key: `cd-divider-${index}` }));
      }
      stacked.push(child);
    });
    content = stacked;
  }

  const mergedSx = { ...base, ...(sx || {}) };
  return (
    <Box ref={ref} component={Component} className={className} sx={mergedSx} {...rest}>
      {content}
    </Box>
  );
});

const CONTAINER_MAX = { xs: 444, sm: 600, md: 900, lg: 1200, xl: 1536 };

export const Container = forwardRef(function Container(
  { component: Component = 'div', maxWidth = 'lg', disableGutters = false, sx, className, children, ...rest },
  ref,
) {
  const max = CONTAINER_MAX[maxWidth];
  const mergedSx = {
    ...(max ? { maxWidth: max } : null),
    ...(!disableGutters ? { px: { xs: 2, sm: 3 } } : null),
    ...(sx || {}),
  };
  return (
    <Component ref={ref} className={cx('cd-container', className, sxClass(mergedSx))} {...rest}>
      {children}
    </Component>
  );
});

export const Card = forwardRef(function Card({ variant = 'elevation', sx, className, children, ...rest }, ref) {
  const outlined = variant === 'outlined';
  return (
    <Box ref={ref} className={cx('cd-card', outlined && 'cd-card-outlined', className)} sx={sx} {...rest}>
      {children}
    </Box>
  );
});

export const CardContent = forwardRef(function CardContent({ sx, className, children, ...rest }, ref) {
  return (
    <Box ref={ref} className={cx('cd-card-content', className)} sx={sx} {...rest}>
      {children}
    </Box>
  );
});

export const Toolbar = forwardRef(function Toolbar({ sx, className, children, disableGutters, ...rest }, ref) {
  const mergedSx = { ...(disableGutters ? { px: 0 } : null), ...(sx || {}) };
  return (
    <div ref={ref} className={cx('cd-toolbar', className, sxClass(mergedSx))} {...rest}>
      {children}
    </div>
  );
});

export const AppBar = forwardRef(function AppBar(
  { position = 'fixed', color: _color, elevation: _elevation, sx, className, children, ...rest },
  ref,
) {
  const positionClass =
    position === 'static'
      ? 'cd-appbar-static'
      : position === 'absolute'
        ? 'cd-appbar-absolute'
        : position === 'fixed'
          ? 'cd-appbar-fixed'
          : '';
  return (
    <header ref={ref} className={cx('cd-appbar', positionClass, className, sxClass(sx))} {...rest}>
      {children}
    </header>
  );
});
