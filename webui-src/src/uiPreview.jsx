import React from 'react';
import { createRoot } from 'react-dom/client';
import {
  Accordion,
  AccordionDetails,
  AccordionSummary,
  Alert,
  Autocomplete,
  Avatar,
  Box,
  Button,
  Card,
  CardContent,
  Checkbox,
  Chip,
  CircularProgress,
  Container,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  ExpandMore,
  FormControlLabel,
  Home,
  IconButton,
  InputAdornment,
  LinearProgress,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Menu,
  MenuItem,
  Popover,
  Radio,
  Slider,
  Snackbar,
  Stack,
  Step,
  StepLabel,
  Stepper,
  Switch,
  Tab,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Tabs,
  ThemeProvider,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Tooltip,
  Typography,
} from './ui/index.js';

function Icon() {
  return <Home fontSize="small" />;
}

function Preview() {
  const [mode, setMode] = React.useState('dark');
  const [background, setBackground] = React.useState(true);
  const [glass, setGlass] = React.useState('frosted');
  const [animations, setAnimations] = React.useState(true);
  const [tab, setTab] = React.useState(0);
  const [toggle, setToggle] = React.useState('a');
  const [checked, setChecked] = React.useState(true);
  const [switched, setSwitched] = React.useState(true);
  const [radio, setRadio] = React.useState('x');
  const [text, setText] = React.useState('示例文本');
  const [picked, setPicked] = React.useState('one');
  const [slider, setSlider] = React.useState(6);
  const [dialogOpen, setDialogOpen] = React.useState(false);
  const [menuAnchor, setMenuAnchor] = React.useState(null);
  const [popAnchor, setPopAnchor] = React.useState(null);
  const [snack, setSnack] = React.useState(false);

  return (
    <ThemeProvider mode={mode} background={background} appMode={false} glass={glass} animations={animations}>
      <Container maxWidth="lg" sx={{ py: 4 }}>
        <Stack spacing={3}>
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5} alignItems={{ xs: 'stretch', sm: 'center' }}>
            <Typography variant="h5" sx={{ flexGrow: 1 }}>
              CubeDock UI 预览
            </Typography>
            <ToggleButtonGroup exclusive size="small" value={mode} onChange={(_, next) => next && setMode(next)}>
              <ToggleButton value="dark">深色</ToggleButton>
              <ToggleButton value="light">浅色</ToggleButton>
            </ToggleButtonGroup>
            <ToggleButtonGroup exclusive size="small" value={glass} onChange={(_, next) => next && setGlass(next)}>
              <ToggleButton value="frosted">毛玻璃</ToggleButton>
              <ToggleButton value="liquid">液体玻璃</ToggleButton>
              <ToggleButton value="off">关闭</ToggleButton>
            </ToggleButtonGroup>
            <FormControlLabel
              control={<Switch checked={animations} onChange={event => setAnimations(event.target.checked)} />}
              label="动画"
            />
            <FormControlLabel
              control={<Switch checked={background} onChange={event => setBackground(event.target.checked)} />}
              label="星空背景"
            />
          </Stack>

          <Card className="cd-glass">
            <CardContent>
              <Stack spacing={2}>
                <Typography variant="h6">排版与按钮</Typography>
                <Typography variant="body2" color="text.secondary">
                  body2：HyperOS / MIUIX 主题配色，移动端自动降级玻璃效果。
                </Typography>
                <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                  <Button variant="contained">主要按钮</Button>
                  <Button variant="outlined">描边按钮</Button>
                  <Button>文字按钮</Button>
                  <Button variant="contained" color="error" size="small" startIcon={<Home />}>
                    删除
                  </Button>
                  <IconButton aria-label="主页">
                    <Home />
                  </IconButton>
                  <Chip label="状态正常" color="success" />
                  <Chip label="仅展示" variant="outlined" color="warning" onDelete={() => {}} />
                </Stack>
                <Stack direction="row" spacing={1} alignItems="center">
                  <CircularProgress size={28} />
                  <Box sx={{ flexGrow: 1, maxWidth: 240 }}>
                    <LinearProgress value={62} />
                  </Box>
                  <LinearProgress sx={{ width: 120 }} />
                </Stack>
              </Stack>
            </CardContent>
          </Card>

          <Card>
            <CardContent>
              <Stack spacing={2}>
                <Alert severity="info">提示信息</Alert>
                <Alert severity="success" variant="filled">
                  操作成功
                </Alert>
                <Alert severity="warning" variant="outlined">
                  注意：该操作不可撤销
                </Alert>
                <Box
                  sx={{
                    display: 'grid',
                    gap: 2,
                    gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' },
                  }}
                >
                  <TextField
                    label="房间名称"
                    value={text}
                    onChange={event => setText(event.target.value)}
                    helperText="从下拉栏选择，或直接输入"
                    slotProps={{
                      input: {
                        startAdornment: (
                          <InputAdornment position="start">
                            <Home fontSize="small" />
                          </InputAdornment>
                        ),
                      },
                    }}
                  />
                  <TextField label="禁用字段" value="不可编辑" disabled fullWidth />
                  <TextField
                    label="房间类型"
                    select
                    value={picked}
                    onChange={event => setPicked(event.target.value)}
                    fullWidth
                  >
                    <MenuItem value="one">选项一</MenuItem>
                    <MenuItem value="two">选项二</MenuItem>
                  </TextField>
                  <Autocomplete
                    freeSolo
                    options={['来和我一起玩吧！', '来和我PK吧', '来和我一起创造吧！']}
                    renderInput={params => <TextField {...params} label="可搜索下拉" helperText="支持自由输入" />}
                  />
                  <TextField label="多行文本" multiline rows={3} defaultValue="第一行\n第二行" fullWidth />
                </Box>
                <Stack direction="row" spacing={2} flexWrap="wrap" alignItems="center">
                  <FormControlLabel
                    control={<Checkbox checked={checked} onChange={event => setChecked(event.target.checked)} />}
                    label="复选框"
                  />
                  <FormControlLabel
                    control={<Checkbox indeterminate checked={false} onChange={() => {}} />}
                    label="半选"
                  />
                  <FormControlLabel
                    control={
                      <Switch checked={switched} onChange={event => setSwitched(event.target.checked)} size="small" />
                    }
                    label="开关"
                  />
                  <FormControlLabel
                    control={
                      <Radio checked={radio === 'x'} onChange={() => setRadio('x')} name="demo-radio" value="x" />
                    }
                    label="单选 A"
                  />
                  <FormControlLabel
                    control={
                      <Radio checked={radio === 'y'} onChange={() => setRadio('y')} name="demo-radio" value="y" />
                    }
                    label="单选 B"
                  />
                  <Avatar size={36}>C</Avatar>
                  <Chip label="头像旁标签" size="small" />
                </Stack>
                <Box sx={{ maxWidth: 320 }}>
                  <Typography variant="caption" color="text.secondary">
                    人数上限：{slider}
                  </Typography>
                  <Slider
                    min={2}
                    max={10}
                    value={slider}
                    onChange={(_, value) => setSlider(value)}
                    marks={[
                      { value: 2, label: '2' },
                      { value: 10, label: '10' },
                    ]}
                  />
                </Box>
              </Stack>
            </CardContent>
          </Card>

          <Card>
            <CardContent>
              <Tabs value={tab} onChange={(_, value) => setTab(value)} variant="scrollable">
                <Tab label="连接" />
                <Tab label="房间" />
                <Tab label="资源包" />
              </Tabs>
              <Box sx={{ pt: 2 }}>
                {tab === 0 && <Typography variant="body2">连接面板内容</Typography>}
                {tab === 1 && <Typography variant="body2">房间面板内容</Typography>}
                {tab === 2 && <Typography variant="body2">资源包面板内容</Typography>}
              </Box>
              <Stack direction="row" spacing={2} sx={{ mt: 2 }} alignItems="center" flexWrap="wrap" useFlexGap>
                <ToggleButtonGroup
                  exclusive
                  size="small"
                  value={toggle}
                  onChange={(_, next) => next && setToggle(next)}
                >
                  <ToggleButton value="a">所有人</ToggleButton>
                  <ToggleButton value="b">好友可见</ToggleButton>
                  <ToggleButton value="c">仅受邀</ToggleButton>
                </ToggleButtonGroup>
                <Button size="small" variant="outlined" onClick={event => setMenuAnchor(event.currentTarget)}>
                  打开菜单
                </Button>
                <Button size="small" variant="outlined" onClick={event => setPopAnchor(event.currentTarget)}>
                  打开浮层
                </Button>
                <Tooltip title="悬停提示">
                  <Button size="small">悬停我</Button>
                </Tooltip>
                <Button size="small" variant="outlined" onClick={() => setSnack(true)}>
                  显示提示条
                </Button>
                <Button size="small" variant="contained" onClick={() => setDialogOpen(true)}>
                  打开弹窗
                </Button>
              </Stack>
              <Menu
                anchorEl={menuAnchor}
                open={!!menuAnchor}
                onClose={() => setMenuAnchor(null)}
                anchorOrigin={{ vertical: 'bottom', horizontal: 'left' }}
                transformOrigin={{ vertical: 'top', horizontal: 'left' }}
              >
                <MenuItem onClick={() => setMenuAnchor(null)}>刷新状态</MenuItem>
                <MenuItem onClick={() => setMenuAnchor(null)}>切换主题</MenuItem>
                <MenuItem disabled>不可用项</MenuItem>
              </Menu>
              <Popover
                open={!!popAnchor}
                anchorEl={popAnchor}
                onClose={() => setPopAnchor(null)}
                anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
                transformOrigin={{ vertical: 'top', horizontal: 'center' }}
              >
                <Box sx={{ p: 2, maxWidth: 280 }}>
                  <Typography variant="caption">浮层/玻璃效果示例，点击空白处关闭。</Typography>
                </Box>
              </Popover>
              <Snackbar open={snack} autoHideDuration={2500} onClose={() => setSnack(false)}>
                <Alert severity="success" variant="filled" onClose={() => setSnack(false)} sx={{ width: '100%' }}>
                  示例操作成功
                </Alert>
              </Snackbar>
            </CardContent>
          </Card>

          <Stack direction={{ xs: 'column', md: 'row' }} spacing={2} alignItems="flex-start">
            <Card sx={{ flex: 1, width: '100%' }}>
              <CardContent>
                <List>
                  <ListItemButton selected>
                    <ListItemIcon>
                      <Icon />
                    </ListItemIcon>
                    <ListItemText primary="主页" secondary="房间与账号概览" />
                  </ListItemButton>
                  <ListItemButton>
                    <ListItemIcon>
                      <Icon />
                    </ListItemIcon>
                    <ListItemText primary="配置方案" secondary="连接、房间与资源包" />
                  </ListItemButton>
                </List>
                <Divider />
                <Accordion>
                  <AccordionSummary expandIcon={<ExpandMore />}>什么是 CubeDock？</AccordionSummary>
                  <AccordionDetails>把网易本地联机房间连接到你的服务器。</AccordionDetails>
                </Accordion>
                <Accordion>
                  <AccordionSummary expandIcon={<ExpandMore />}>如何更新？</AccordionSummary>
                  <AccordionDetails>下载新版本覆盖程序即可。</AccordionDetails>
                </Accordion>
              </CardContent>
            </Card>
            <Card sx={{ flex: 1, width: '100%' }}>
              <CardContent>
                <Stepper activeStep={1}>
                  <Step>
                    <StepLabel>连接</StepLabel>
                  </Step>
                  <Step>
                    <StepLabel>账号</StepLabel>
                  </Step>
                  <Step>
                    <StepLabel>开始</StepLabel>
                  </Step>
                </Stepper>
                <TableContainer sx={{ mt: 2 }}>
                  <Table size="small">
                    <TableHead>
                      <TableRow>
                        <TableCell>账号</TableCell>
                        <TableCell align="right">状态</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      <TableRow hover>
                        <TableCell>方块小助手</TableCell>
                        <TableCell align="right">在线</TableCell>
                      </TableRow>
                      <TableRow>
                        <TableCell>示例账号</TableCell>
                        <TableCell align="right">离线</TableCell>
                      </TableRow>
                    </TableBody>
                  </Table>
                </TableContainer>
              </CardContent>
            </Card>
          </Stack>
        </Stack>

        <Dialog
          open={dialogOpen}
          onClose={() => setDialogOpen(false)}
          fullWidth
          maxWidth="sm"
          aria-labelledby="preview-dialog-title"
        >
          <DialogTitle id="preview-dialog-title">示例弹窗</DialogTitle>
          <DialogContent dividers>
            <Stack spacing={1.5}>
              <Typography variant="body2">弹窗使用焦点圈定、Esc 关闭与滚阻锁定。</Typography>
              <TextField label="名称" defaultValue="示例" fullWidth />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setDialogOpen(false)}>取消</Button>
            <Button variant="contained" onClick={() => setDialogOpen(false)}>
              确定
            </Button>
          </DialogActions>
        </Dialog>
      </Container>
    </ThemeProvider>
  );
}

createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <Preview />
  </React.StrictMode>,
);
