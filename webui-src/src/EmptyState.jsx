import React from 'react';
import { Box } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';

// EmptyState is the shared empty/placeholder block (muted icon, title,
// description and an optional action) used across pages so empty screens read
// the same everywhere.
export default function EmptyState({ icon, title, description, action, dense = false, sx }) {
  return (
    <Stack spacing={0.8} alignItems="center" sx={{ py: dense ? 3.5 : 6, textAlign: 'center', ...sx }}>
      {icon ? (
        <Box
          sx={{
            color: 'text.disabled',
            display: 'grid',
            placeItems: 'center',
            '& svg': { fontSize: 34 },
          }}
        >
          {icon}
        </Box>
      ) : null}
      {title ? <Typography fontWeight={750}>{title}</Typography> : null}
      {description ? (
        <Typography variant="body2" color="text.secondary" sx={{ maxWidth: 520 }}>
          {description}
        </Typography>
      ) : null}
      {action ? <Box sx={{ pt: 0.6 }}>{action}</Box> : null}
    </Stack>
  );
}
