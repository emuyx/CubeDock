import React from 'react';
import { Alert, Box, Chip, FormControlLabel, MenuItem, Switch, TextField } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import NumericField from './NumericField.jsx';
import { FieldHint } from './HelpTip.jsx';

const GRID = { display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' } };

function defaultFor(field) {
  if (field.default !== undefined) return field.default;
  switch (field.type) {
    case 'switch':
      return false;
    case 'tags':
      return [];
    case 'number':
      return field.min ?? 0;
    default:
      return '';
  }
}

function FieldError({ children }) {
  if (!children) return null;
  return (
    <Typography variant="caption" color="error" display="block" sx={{ mt: 0.6 }}>
      {children}
    </Typography>
  );
}

// SchemaField renders one field of the server-provided profile schema. The
// schema type decides the widget; renderField(field, state) may return a
// custom element for fields that need a special editor (returns undefined to
// fall back to the generic one). state carries value/onChange/disabled/error
// so custom editors can show the same inline validation message.
export function SchemaField({ field, value, onChange, disabled = false, error = '', renderField }) {
  if (renderField) {
    const custom = renderField(field, { value, onChange, disabled, error });
    if (custom !== undefined) return custom;
  }
  const current = value === undefined || value === null ? defaultFor(field) : value;
  const failed = !!error;
  const help = error || (field.help ? <FieldHint help={field.help} /> : undefined);
  switch (field.type) {
    case 'switch':
      return (
        <Box>
          <FormControlLabel
            control={
              <Switch checked={!!current} onChange={event => onChange(event.target.checked)} disabled={disabled} />
            }
            label={field.label}
          />
          {field.help && (
            <Typography variant="caption" color="text.secondary" display="block" sx={{ ml: 6 }}>
              {field.help}
            </Typography>
          )}
          <Box sx={{ ml: 6 }}>
            <FieldError>{error}</FieldError>
          </Box>
        </Box>
      );
    case 'select':
      return (
        <TextField
          select
          label={field.label}
          value={String(current ?? '')}
          onChange={event => onChange(field.numeric ? Number(event.target.value) : event.target.value)}
          disabled={disabled}
          fullWidth
          error={failed}
          helperText={help}
        >
          {(field.options || []).map(option => (
            <MenuItem key={option.value} value={option.value}>
              {option.label}
            </MenuItem>
          ))}
        </TextField>
      );
    case 'textarea':
      return (
        <TextField
          label={field.label}
          value={current ?? ''}
          onChange={event => onChange(event.target.value)}
          disabled={disabled}
          fullWidth
          multiline
          minRows={3}
          error={failed}
          slotProps={{ htmlInput: { maxLength: field.max_length || undefined } }}
          helperText={help}
        />
      );
    case 'number':
      return (
        <NumericField
          label={field.label}
          value={current ?? ''}
          onValueChange={onChange}
          disabled={disabled}
          fullWidth
          error={failed}
          slotProps={{ htmlInput: { min: field.min, max: field.max } }}
          helperText={help}
        />
      );
    case 'tags': {
      const tags = Array.isArray(current) ? current : [];
      const max = field.max ?? (field.options?.length || 0);
      return (
        <Box>
          <Stack direction="row" justifyContent="space-between" alignItems="baseline">
            <Typography variant="subtitle2">
              {field.label}
              {max ? `（最多 ${max} 个）` : ''}
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {tags.length}/{max}
            </Typography>
          </Stack>
          <Stack direction="row" spacing={0.8} flexWrap="wrap" useFlexGap sx={{ mt: 0.8 }}>
            {(field.options || []).map(option => {
              const tag = Number(option.value);
              const selected = tags.includes(tag);
              return (
                <Chip
                  key={option.value}
                  label={option.label}
                  clickable
                  color={selected ? 'primary' : 'default'}
                  variant={selected ? 'filled' : 'outlined'}
                  disabled={disabled || (!selected && tags.length >= max)}
                  onClick={() => onChange(selected ? tags.filter(item => item !== tag) : [...tags, tag])}
                />
              );
            })}
          </Stack>
          {field.help && (
            <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.8 }}>
              {field.help}
            </Typography>
          )}
          {tags.length > max && (
            <Alert severity="warning" sx={{ mt: 1 }}>
              该方案保存了 {tags.length} 个标签，超过上限，请取消多余的标签。
            </Alert>
          )}
          <FieldError>{error}</FieldError>
        </Box>
      );
    }
    case 'password':
    case 'text':
    default:
      return (
        <TextField
          label={field.label}
          type={field.type === 'password' ? 'password' : 'text'}
          value={current ?? ''}
          onChange={event => onChange(event.target.value)}
          disabled={disabled}
          fullWidth
          required={!!field.required}
          error={failed}
          slotProps={{ htmlInput: { maxLength: field.max_length || undefined } }}
          helperText={help}
        />
      );
  }
}

// SchemaForm renders every field of one schema group: common fields first, then
// an 高级（一般不用改） section for fields marked advanced. errors maps a
// field key to its inline validation message; filterField(field) may hide
// fields that do not apply to the current draft (e.g. proxy-only options);
// wideFields lists keys that should span both grid columns.
export default function SchemaForm({
  schema,
  group,
  value,
  onChange,
  disabled = false,
  renderField,
  errors,
  filterField,
  wideFields = [],
  children,
}) {
  const fields = (schema?.fields || []).filter(field => field.group === group && (!filterField || filterField(field)));
  const common = fields.filter(field => !field.advanced);
  const advanced = fields.filter(field => field.advanced);
  const renderOne = field => {
    const wide =
      field.type === 'textarea' ||
      field.type === 'item_ids' ||
      field.type === 'targets' ||
      wideFields.includes(field.key);
    return (
      <Box key={field.key} sx={wide ? { gridColumn: '1 / -1' } : undefined}>
        <SchemaField
          field={field}
          value={value?.[field.key]}
          onChange={next => onChange(field.key, next)}
          disabled={disabled}
          error={errors?.[field.key] || ''}
          renderField={renderField}
        />
      </Box>
    );
  };
  return (
    <Stack spacing={2.2}>
      {common.length > 0 && <Box sx={GRID}>{common.map(renderOne)}</Box>}
      {advanced.length > 0 && (
        <Box>
          <Typography variant="subtitle2" color="text.secondary">
            高级（一般不用改）
          </Typography>
          <Box sx={{ ...GRID, mt: 1.2 }}>{advanced.map(renderOne)}</Box>
        </Box>
      )}
      {children}
    </Stack>
  );
}
