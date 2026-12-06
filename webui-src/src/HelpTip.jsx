import React, { useState } from 'react';
import { Box, IconButton, Popover } from '@mui/material';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { Help } from '@mui/icons-material';

// HelpTip renders a tap-friendly question mark. A Popover is used instead of a
// hover Tooltip so the explanation works on touch devices and in the WebView.
export default function HelpTip({ title, placement = 'top' }) {
  const [anchor, setAnchor] = useState(null);
  if (!title) return null;
  return (
    <>
      <IconButton
        size="small"
        aria-label="查看说明"
        onClick={event => setAnchor(event.currentTarget)}
        sx={{ p: 0.5, color: 'text.secondary' }}
      >
        <Help sx={{ fontSize: 16 }} />
      </IconButton>
      <Popover
        open={!!anchor}
        anchorEl={anchor}
        onClose={() => setAnchor(null)}
        anchorOrigin={{ vertical: placement === 'bottom' ? 'bottom' : 'top', horizontal: 'center' }}
        transformOrigin={{ vertical: placement === 'bottom' ? 'top' : 'bottom', horizontal: 'center' }}
        slotProps={{
          paper: {
            sx: {
              maxWidth: 300,
              p: 1.4,
              borderRadius: 3,
              border: 1,
              borderColor: 'divider',
            },
          },
        }}
      >
        <Box sx={{ maxWidth: 280 }}>
          <Typography variant="caption" component="div" sx={{ lineHeight: 1.55 }}>
            {title}
          </Typography>
        </Box>
      </Popover>
    </>
  );
}

// FieldHint combines a normal helper line with the question-mark help popover.
export function FieldHint({ children, help, placement }) {
  return (
    <Stack
      component="span"
      direction="row"
      spacing={0.4}
      alignItems="center"
      flexWrap="wrap"
      useFlexGap
    >
      {children ? <span>{children}</span> : null}
      {help ? <HelpTip title={help} placement={placement} /> : null}
    </Stack>
  );
}
