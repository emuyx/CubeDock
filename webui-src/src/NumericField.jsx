import React, { useState } from 'react';
import { TextField } from '@mui/material';

// NumericField keeps the raw text while editing so clearing the last digit does
// not immediately snap back to a parsed value, and only writes finite numbers
// into the shared config draft.
export default function NumericField({ value, onValueChange, ...props }) {
  const [draft, setDraft] = useState(null);
  const display = draft ?? String(value ?? '');
  return (
    <TextField
      {...props}
      type="number"
      value={display}
      onChange={event => {
        const raw = event.target.value;
        setDraft(raw);
        if (raw === '') return;
        const parsed = Number(raw);
        if (Number.isFinite(parsed)) onValueChange(parsed);
      }}
      onBlur={() => setDraft(null)}
    />
  );
}
