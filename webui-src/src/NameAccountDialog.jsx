import React from 'react';
import { Button, Dialog, DialogActions, DialogContent, DialogTitle } from '@mui/material';
import NameAccountForm from './NameAccountForm.jsx';

export default function NameAccountDialog({
  open,
  index,
  account = null,
  initialName = '',
  rename = false,
  onClose,
  onNamed,
}) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>{rename ? '修改游戏名' : '设置游戏名'}</DialogTitle>
      <DialogContent>
        {index !== null && index !== undefined && (
          <NameAccountForm
            key={`${index}-${initialName}`}
            index={index}
            account={account}
            initialName={initialName}
            mode={rename ? 'rename' : 'name'}
            compact
            onDone={result => {
              onNamed?.(result);
            }}
          />
        )}
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>关闭</Button>
      </DialogActions>
    </Dialog>
  );
}
