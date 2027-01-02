import React from 'react';
import { Box, Button, Card, CardContent } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';

// Global error boundary: a render error in one page must not blank the whole
// console. The fallback keeps the error message visible and offers a reload.
export default class ErrorBoundary extends React.Component {
  state = { error: null };

  static getDerivedStateFromError(error) {
    return { error };
  }

  componentDidCatch(error, info) {
    console.error('CubeDock UI error', error, info?.componentStack);
  }

  render() {
    if (!this.state.error) return this.props.children;
    const message = this.state.error?.message || String(this.state.error);
    return (
      <Box sx={{ minHeight: '100vh', display: 'grid', placeItems: 'center', p: 3 }}>
        <Card sx={{ maxWidth: 560 }}>
          <CardContent>
            <Stack spacing={2} alignItems="flex-start">
              <Typography variant="h6">页面出现错误</Typography>
              <Typography variant="body2" color="text.secondary" sx={{ wordBreak: 'break-word' }}>
                {message}
              </Typography>
              <Button variant="contained" onClick={() => window.location.reload()}>
                重新加载
              </Button>
            </Stack>
          </CardContent>
        </Card>
      </Box>
    );
  }
}
