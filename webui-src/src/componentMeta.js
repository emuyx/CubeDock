export const componentTypeLabel = component => {
  if (component.first_type === 3) return '材质';
  if (component.first_type === 2) return '组件';
  return '其他';
};

export const isComponentFree = component =>
  component.free ?? ((component.diamond || 0) === 0 && (component.points || 0) === 0);

export const componentPriceLabel = component => {
  if (isComponentFree(component)) return '免费';
  const parts = [];
  if ((component.diamond || 0) > 0) parts.push(`${component.diamond} 钻石`);
  if ((component.points || 0) > 0) parts.push(`${component.points} 积分`);
  return parts.join(' · ');
};

// Component codes are not fixed-length and keep their leading zeros; prefer
// the vanity code when the developer assigned one.
export const componentCode = component => component.vanity_number || component.normal_number || '';

export const componentInitial = component => (component.name || '?').trim().slice(0, 1) || '?';

export const componentSizeLabel = size => {
  const value = Number(size);
  return Number.isFinite(value) && value > 0 ? `${Math.max(1, Math.round(value / 1024))} KB` : '';
};

export const componentImage = component =>
  component.icon_url || (component.images && component.images.length ? component.images[0] : '');
