import React from 'react';
import { Box, Card, Chip } from '@mui/material';
import Stack from './Stack.jsx';
import Typography from './Typography.jsx';
import {
  componentImage,
  componentInitial,
  componentPriceLabel,
  componentTypeLabel,
  isComponentFree,
} from './componentMeta.js';

// ComponentCard is the shared card used by search, owned and developer pages.
// Two cards per row is intentional; clicking the card opens the detail dialog.
export default function ComponentCard({ component, profileNames = [], onOpen, onOpenDeveloper }) {
  const image = componentImage(component);
  return (
    <Card
      variant="outlined"
      role="button"
      tabIndex={0}
      onClick={() => onOpen?.(component)}
      onKeyDown={event => {
        if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          onOpen?.(component);
        }
      }}
      sx={{
        borderRadius: '8px',
        overflow: 'hidden',
        display: 'flex',
        flexDirection: 'column',
        alignSelf: 'start',
        cursor: 'pointer',
        transition: 'border-color 120ms ease, box-shadow 120ms ease',
        '&:hover': { borderColor: 'primary.main', boxShadow: 2 },
        '&:focus-visible': { outline: '2px solid', outlineColor: 'primary.main', outlineOffset: 1 },
      }}
    >
      <Box
        sx={{
          width: '100%',
          height: { xs: 88, sm: 104 },
          bgcolor: 'action.hover',
          backgroundImage: image ? `url("${image}")` : undefined,
          backgroundSize: 'cover',
          backgroundPosition: 'center',
          display: 'grid',
          placeItems: 'center',
          color: 'text.disabled',
          fontSize: 28,
          fontWeight: 800,
        }}
      >
        {!image && componentInitial(component)}
      </Box>
      <Box sx={{ p: 1, display: 'flex', flexDirection: 'column', gap: 0.4 }}>
        <Typography
          variant="body2"
          fontWeight={700}
          sx={{
            display: '-webkit-box',
            WebkitLineClamp: 2,
            WebkitBoxOrient: 'vertical',
            overflow: 'hidden',
            minHeight: '2.6em',
            lineHeight: 1.3,
          }}
        >
          {component.name || component.item_id}
        </Typography>
        <Stack direction="row" spacing={0.8} alignItems="center" flexWrap="wrap" useFlexGap>
          <Chip size="small" label={componentTypeLabel(component)} sx={{ height: 20, fontSize: 11 }} />
          <Typography
            variant="caption"
            fontWeight={700}
            color={isComponentFree(component) ? 'success.main' : 'text.secondary'}
          >
            {componentPriceLabel(component)}
          </Typography>
        </Stack>
        {component.developer && (
          <Box
            component="button"
            type="button"
            onClick={event => {
              event.stopPropagation();
              onOpenDeveloper?.(component.developer);
            }}
            sx={{
              alignSelf: 'flex-start',
              border: 0,
              background: 'none',
              p: 0,
              color: 'primary.main',
              cursor: 'pointer',
              fontSize: 12,
              textAlign: 'left',
              maxWidth: '100%',
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
              '&:hover': { textDecoration: 'underline' },
            }}
          >
            {component.developer}
          </Box>
        )}
        {profileNames.length > 0 && (
          <Typography variant="caption" color="success.main" noWrap sx={{ mt: 'auto' }}>
            已加入：{profileNames.join('、')}
          </Typography>
        )}
      </Box>
    </Card>
  );
}
