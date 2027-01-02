import { getConfigSchema } from './api.js';

let schemaPromise = null;

// loadProfileSchema fetches GET /api/config/schema once and caches the
// promise. The server owns the labels, bounds, defaults and templates; a
// failed fetch is retried on the next call and the editor still works without
// the schema (the server validates every save).
export function loadProfileSchema() {
  if (!schemaPromise) {
    schemaPromise = getConfigSchema().catch(error => {
      schemaPromise = null;
      throw error;
    });
  }
  return schemaPromise;
}

export function resetProfileSchemaCache() {
  schemaPromise = null;
}

export function schemaField(schema, key) {
  return schema?.fields?.find(field => field.key === key) || null;
}

// validateProfileFields checks one profile draft against the schema bounds and
// returns [{key, message}] so the editor can show each message next to its
// input. It only covers what the schema declares (required, numbers, lengths,
// tag counts); format checks such as host:port stay on the server.
export function validateProfileFields(profile, schema) {
  const errors = [];
  if (!profile || !Array.isArray(schema?.fields)) return errors;
  for (const field of schema.fields) {
    if (field.type === 'switch' || field.type === 'item_ids') continue;
    const label = field.label || field.key;
    const value = profile[field.key];
    const missing = value === undefined || value === null || String(value).trim() === '';
    if (field.required && missing) {
      errors.push({ key: field.key, message: `${label}不能为空` });
      continue;
    }
    if (missing) continue;
    if (field.type === 'tags') {
      const tags = Array.isArray(value) ? value : [];
      if (field.max !== undefined && tags.length > field.max) {
        errors.push({ key: field.key, message: `${label}最多选择 ${field.max} 个` });
      }
      continue;
    }
    if (field.type === 'targets') {
      const targets = Array.isArray(value) ? value : [];
      if (field.max !== undefined && targets.length > field.max) {
        errors.push({ key: field.key, message: `${label}最多 ${field.max} 个` });
      }
      continue;
    }
    if (field.type === 'number') {
      const number = typeof value === 'number' ? value : Number(value);
      if (!Number.isFinite(number) || !Number.isInteger(number)) {
        errors.push({ key: field.key, message: `${label}应为整数` });
        continue;
      }
      if (field.min !== undefined && number < field.min) {
        errors.push({ key: field.key, message: `${label}不能小于 ${field.min}` });
      }
      if (field.max !== undefined && number > field.max) {
        errors.push({ key: field.key, message: `${label}不能大于 ${field.max}` });
      }
      continue;
    }
    if (field.max_length) {
      const length = Array.from(String(value)).length;
      if (length > field.max_length) {
        errors.push({ key: field.key, message: `${label}最多 ${field.max_length} 个字符` });
      }
    }
  }
  return errors;
}

// validateProfile returns just the messages of validateProfileFields.
export function validateProfile(profile, schema) {
  return validateProfileFields(profile, schema).map(error => error.message);
}
