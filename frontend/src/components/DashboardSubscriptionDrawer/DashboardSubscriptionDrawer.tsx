import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert, App, Button, Drawer, Empty, Form, Input, Modal, Select, Space, Spin, Switch, Tag,
  TimePicker,
} from 'antd';
import {
  ArrowLeftOutlined, DeleteOutlined, EditOutlined, PlusOutlined, SendOutlined,
} from '@ant-design/icons';
import dayjs, { Dayjs } from 'dayjs';
import type {
  ChartOption, Dashboard, DashboardLayoutItem, DashboardSubscription,
  SubscriptionFrequency, SubscriptionRequest, SubscriptionTriggerResponse,
} from '@shared/api.interface';
import {
  createSubscription, deleteSubscription, fetchSubscriptions, subscriptionErrorMessage,
  triggerSubscription, updateSubscription,
} from '@/api/subscriptions';
import { canModifyRecord, displayCreator } from '@/utils/currentUser';

const MAX_RECEIVERS = 50;
const MAX_METRICS = 20;

const FREQUENCY_OPTIONS: { label: string; value: SubscriptionFrequency }[] = [
  { label: '每天', value: 'daily' },
  { label: '每周', value: 'weekly' },
  { label: '每月', value: 'monthly' },
];

const WEEKDAY_OPTIONS = [
  { label: '周一', value: 1 }, { label: '周二', value: 2 }, { label: '周三', value: 3 },
  { label: '周四', value: 4 }, { label: '周五', value: 5 }, { label: '周六', value: 6 },
  { label: '周日', value: 0 },
];

const WEEKDAY_LABELS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];

const DAY_OPTIONS = Array.from({ length: 31 }, (_, i) => ({ label: `${i + 1} 日`, value: i + 1 }));

interface ReceiverRow {
  openId?: string;
  name?: string;
}

interface SubscriptionFormValues {
  name: string;
  enabled: boolean;
  frequency: SubscriptionFrequency;
  scheduleTime: Dayjs;
  weekday?: number;
  day?: number;
  receivers: ReceiverRow[];
  metricChartIds?: string[];
}

interface DashboardSubscriptionDrawerProps {
  open: boolean;
  dashboard: Dashboard | null;
  charts: ChartOption[];
  onClose: () => void;
}

function parseLayout(raw: Dashboard['layout'] | string | unknown): DashboardLayoutItem[] {
  if (Array.isArray(raw)) return raw as DashboardLayoutItem[];
  if (typeof raw === 'string') {
    try { return JSON.parse(raw); } catch { return []; }
  }
  return [];
}

const pad = (n: number) => String(n).padStart(2, '0');

const formatDateTime = (val?: string) => {
  if (!val) return '';
  const d = new Date(val);
  if (Number.isNaN(d.getTime())) return val;
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

/** 把 "09:00" 解析成 TimePicker 需要的 Dayjs（不依赖 customParseFormat 插件）。 */
const parseScheduleTime = (value?: string): Dayjs => {
  const matched = /^(\d{1,2}):(\d{2})/.exec(value || '');
  const base = dayjs().second(0).millisecond(0);
  if (!matched) return base.hour(9).minute(0);
  const hour = Math.min(23, Number(matched[1]));
  const minute = Math.min(59, Number(matched[2]));
  return base.hour(hour).minute(minute);
};

const scheduleText = (sub: Pick<DashboardSubscription, 'frequency' | 'scheduleTime' | 'weekday' | 'day'>) => {
  const time = sub.scheduleTime || '';
  if (sub.frequency === 'weekly') {
    const label = sub.weekday === undefined ? '' : WEEKDAY_LABELS[sub.weekday] || '';
    return `每${label || '周'} ${time}`.trim();
  }
  if (sub.frequency === 'monthly') {
    return `每月 ${sub.day ?? '-'} 日 ${time}`.trim();
  }
  return `每天 ${time}`.trim();
};

const isFailureStatus = (status?: string) =>
  ['failed', 'failure', 'error'].includes((status || '').toLowerCase());

const isSuccessStatus = (status?: string) =>
  ['success', 'ok', 'sent', 'succeed'].includes((status || '').toLowerCase());

const DashboardSubscriptionDrawer: React.FC<DashboardSubscriptionDrawerProps> = ({
  open,
  dashboard,
  charts,
  onClose,
}) => {
  const { message, modal } = App.useApp();
  const [form] = Form.useForm<SubscriptionFormValues>();
  const frequency = Form.useWatch('frequency', form);

  const [view, setView] = useState<'list' | 'form'>('list');
  const [subscriptions, setSubscriptions] = useState<DashboardSubscription[]>([]);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [editing, setEditing] = useState<DashboardSubscription | null>(null);
  const [removedMetrics, setRemovedMetrics] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [togglingId, setTogglingId] = useState<string | null>(null);
  const [triggeringId, setTriggeringId] = useState<string | null>(null);
  const [triggerResult, setTriggerResult] = useState<{ name: string; data: SubscriptionTriggerResponse } | null>(null);

  const dashboardId = dashboard?.id;

  const chartsById = useMemo(() => {
    const map: Record<string, ChartOption> = {};
    charts.forEach(c => { map[c.id] = c; });
    return map;
  }, [charts]);

  // 可选的指标摘要：只允许看板布局内的图表（文本组件除外），并按出现顺序去重
  const chartOptions = useMemo(() => {
    const seen = new Set<string>();
    const options: { value: string; label: string }[] = [];
    parseLayout(dashboard?.layout).forEach((item, index) => {
      if (item.type === 'text' || !item.chartId || seen.has(item.chartId)) return;
      seen.add(item.chartId);
      options.push({ value: item.chartId, label: chartsById[item.chartId]?.name || `图表${index + 1}` });
    });
    return options;
  }, [dashboard?.layout, chartsById]);

  const load = useCallback(async (silent = false) => {
    if (!dashboardId) return;
    if (!silent) {
      setLoading(true);
      setLoadError('');
    }
    try {
      const res = await fetchSubscriptions(dashboardId);
      setSubscriptions(res.items);
      setLoadError('');
    } catch (e) {
      if (!silent) setLoadError(subscriptionErrorMessage(e, '获取订阅列表失败'));
    } finally {
      if (!silent) setLoading(false);
    }
  }, [dashboardId]);

  // 打开抽屉或切换看板时重新拉取，并回到列表视图
  useEffect(() => {
    if (!open || !dashboardId) return;
    setView('list');
    setEditing(null);
    setFormError('');
    setTriggerResult(null);
    void load();
  }, [open, dashboardId, load]);

  const toRequestPayload = (
    sub: DashboardSubscription,
    overrides: Partial<SubscriptionRequest> = {},
  ): SubscriptionRequest => ({
    name: sub.name,
    enabled: sub.enabled,
    frequency: sub.frequency,
    scheduleTime: sub.scheduleTime,
    ...(sub.frequency === 'weekly' ? { weekday: sub.weekday ?? 1 } : {}),
    ...(sub.frequency === 'monthly' ? { day: sub.day ?? 1 } : {}),
    receivers: sub.receivers,
    metricSummary: sub.metricSummary,
    ...overrides,
  });

  const openCreate = () => {
    setEditing(null);
    setRemovedMetrics([]);
    setFormError('');
    form.resetFields();
    form.setFieldsValue({
      name: '',
      enabled: true,
      frequency: 'daily',
      scheduleTime: parseScheduleTime('09:00'),
      weekday: 1,
      day: 1,
      receivers: [{ openId: '', name: '' }],
      metricChartIds: [],
    });
    setView('form');
  };

  const openEdit = (sub: DashboardSubscription) => {
    setEditing(sub);
    setFormError('');
    const optionIds = new Set(chartOptions.map(o => o.value));
    const validMetrics = sub.metricSummary.filter(m => optionIds.has(m.chartId));
    setRemovedMetrics(sub.metricSummary.filter(m => !optionIds.has(m.chartId)).map(m => m.label || m.chartId));
    form.resetFields();
    form.setFieldsValue({
      name: sub.name,
      enabled: sub.enabled,
      frequency: sub.frequency,
      scheduleTime: parseScheduleTime(sub.scheduleTime),
      weekday: sub.weekday ?? 1,
      day: sub.day ?? 1,
      receivers: sub.receivers.length > 0
        ? sub.receivers.map(r => ({ openId: r.openId, name: r.name }))
        : [{ openId: '', name: '' }],
      metricChartIds: validMetrics.map(m => m.chartId),
    });
    setView('form');
  };

  const backToList = () => {
    setView('list');
    setEditing(null);
    setFormError('');
    setRemovedMetrics([]);
  };

  const handleToggle = async (sub: DashboardSubscription, enabled: boolean) => {
    if (!dashboardId) return;
    setTogglingId(sub.id);
    setSubscriptions(prev => prev.map(s => (s.id === sub.id ? { ...s, enabled } : s)));
    try {
      await updateSubscription(dashboardId, sub.id, toRequestPayload(sub, { enabled }));
      message.success(enabled ? '订阅已启用' : '订阅已停用');
      void load(true);
    } catch (e) {
      setSubscriptions(prev => prev.map(s => (s.id === sub.id ? { ...s, enabled: !enabled } : s)));
      message.error(subscriptionErrorMessage(e, enabled ? '启用订阅失败' : '停用订阅失败'));
    } finally {
      setTogglingId(null);
    }
  };

  const handleDelete = (sub: DashboardSubscription) => {
    if (!dashboardId) return;
    modal.confirm({
      title: '删除订阅',
      content: `删除后不可恢复，确认删除订阅「${sub.name}」吗？`,
      okText: '确认删除',
      cancelText: '取消',
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await deleteSubscription(dashboardId, sub.id);
          message.success('订阅已删除');
          await load();
        } catch (e) {
          message.error(subscriptionErrorMessage(e, '删除订阅失败'));
        }
      },
    });
  };

  const handleTrigger = async (sub: DashboardSubscription) => {
    if (!dashboardId) return;
    setTriggeringId(sub.id);
    try {
      const data = await triggerSubscription(dashboardId, sub.id);
      setTriggerResult({ name: sub.name, data });
      void load(true);
    } catch (e) {
      message.error(subscriptionErrorMessage(e, '立即发送失败'));
      void load(true);
    } finally {
      setTriggeringId(null);
    }
  };

  const handleSubmit = async () => {
    if (!dashboardId) return;
    setFormError('');
    let values: SubscriptionFormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    const receivers = (values.receivers || []).map(r => ({
      openId: (r.openId || '').trim(),
      name: (r.name || '').trim(),
    }));
    if (receivers.length === 0) {
      form.setFields([{ name: 'receivers', errors: ['请至少添加 1 个接收人'] }]);
      return;
    }
    if (receivers.length > MAX_RECEIVERS) {
      form.setFields([{ name: 'receivers', errors: [`接收人最多 ${MAX_RECEIVERS} 个`] }]);
      return;
    }
    const chartIds = values.metricChartIds || [];
    if (chartIds.length > MAX_METRICS) {
      form.setFields([{ name: 'metricChartIds', errors: [`指标摘要最多 ${MAX_METRICS} 个`] }]);
      return;
    }
    const labelById = new Map(chartOptions.map(o => [o.value, o.label]));
    const existingLabelById = new Map((editing?.metricSummary || []).map(m => [m.chartId, m.label]));
    const payload: SubscriptionRequest = {
      name: values.name.trim(),
      enabled: values.enabled,
      frequency: values.frequency,
      scheduleTime: values.scheduleTime.format('HH:mm'),
      ...(values.frequency === 'weekly' ? { weekday: values.weekday } : {}),
      ...(values.frequency === 'monthly' ? { day: values.day } : {}),
      receivers,
      metricSummary: chartIds.map(id => ({
        chartId: id,
        label: existingLabelById.get(id) || labelById.get(id) || id,
      })),
    };
    setSaving(true);
    try {
      if (editing) {
        await updateSubscription(dashboardId, editing.id, payload);
        message.success('订阅已更新');
      } else {
        await createSubscription(dashboardId, payload);
        message.success('订阅已创建');
      }
      backToList();
      await load();
    } catch (e) {
      setFormError(subscriptionErrorMessage(e, editing ? '保存订阅失败' : '创建订阅失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleClose = () => {
    setView('list');
    setEditing(null);
    setTriggerResult(null);
    setFormError('');
    onClose();
  };

  const renderLastSend = (sub: DashboardSubscription) => {
    if (!sub.lastSentAt) {
      return <span style={{ color: 'var(--text-tertiary)' }}>尚未发送</span>;
    }
    const failed = isFailureStatus(sub.lastStatus);
    const success = isSuccessStatus(sub.lastStatus);
    return (
      <Space size={6} wrap>
        <span style={{ color: 'var(--text-tertiary)' }}>最近发送 {formatDateTime(sub.lastSentAt)}</span>
        {failed ? <Tag color="error">发送失败</Tag> : success ? <Tag color="success">发送成功</Tag> : (
          sub.lastStatus ? <Tag>{sub.lastStatus}</Tag> : null
        )}
      </Space>
    );
  };

  const renderSubscriptionItem = (sub: DashboardSubscription) => {
    const editable = canModifyRecord(sub.createdBy);
    const editTip = editable ? undefined : '只有创建人才能编辑该订阅';
    const metricLabels = sub.metricSummary.map(m => m.label || m.chartId);
    return (
      <div key={sub.id} style={{ padding: '14px 0', borderBottom: '1px solid var(--border-secondary)' }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
          <Space size={8} style={{ minWidth: 0, flex: 1 }}>
            <span style={{
              fontWeight: 500, fontSize: 14, color: 'var(--text)',
              overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap',
            }}>
              {sub.name}
            </span>
            <Tag color={sub.enabled ? 'processing' : 'default'}>{sub.enabled ? '已启用' : '已停用'}</Tag>
          </Space>
          <Space size={2} style={{ flexShrink: 0 }}>
            <Switch
              size="small"
              checked={sub.enabled}
              loading={togglingId === sub.id}
              disabled={!editable || togglingId === sub.id}
              title={editTip}
              onChange={checked => handleToggle(sub, checked)}
            />
            <Button
              size="small"
              type="text"
              icon={<EditOutlined />}
              disabled={!editable}
              title={editTip}
              onClick={() => openEdit(sub)}
            >
              编辑
            </Button>
            <Button
              size="small"
              type="text"
              icon={<SendOutlined />}
              disabled={!editable}
              title={editTip}
              loading={triggeringId === sub.id}
              onClick={() => handleTrigger(sub)}
            >
              立即发送
            </Button>
            <Button
              size="small"
              type="text"
              danger
              icon={<DeleteOutlined />}
              disabled={!editable}
              title={editTip}
              onClick={() => handleDelete(sub)}
            >
              删除
            </Button>
          </Space>
        </div>
        <div style={{
          marginTop: 6, fontSize: 12, color: 'var(--text-secondary)',
          display: 'flex', flexWrap: 'wrap', gap: '4px 16px',
        }}>
          <span>{scheduleText(sub)}</span>
          <span>接收人 {sub.receivers.length} 人</span>
          <span>指标摘要 {sub.metricSummary.length} 个</span>
          {(sub.createdByName || sub.createdBy) && (
            <span>创建人 {displayCreator(sub.createdByName, sub.createdBy)}</span>
          )}
        </div>
        {metricLabels.length > 0 && (
          <div style={{ marginTop: 4, fontSize: 12, color: 'var(--text-tertiary)' }}>
            摘要：{metricLabels.join('、')}
          </div>
        )}
        <div style={{ marginTop: 6, fontSize: 12 }}>{renderLastSend(sub)}</div>
        {sub.lastError && (
          <Alert
            style={{ marginTop: 6 }}
            type="error"
            showIcon
            message={<span style={{ fontSize: 12, wordBreak: 'break-all' }}>最近失败原因：{sub.lastError}</span>}
          />
        )}
      </div>
    );
  };

  const renderList = () => {
    if (loading) {
      return <div style={{ padding: '48px 0', textAlign: 'center' }}><Spin /></div>;
    }
    if (loadError) {
      return (
        <Alert
          type="error"
          showIcon
          message="加载订阅失败"
          description={loadError}
          action={<Button size="small" onClick={() => load()}>重试</Button>}
        />
      );
    }
    if (subscriptions.length === 0) {
      return (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={<span style={{ color: 'var(--text-secondary)' }}>还没有订阅，创建后可定时把看板指标推送到飞书</span>}
          style={{ padding: '40px 0' }}
        >
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新建订阅</Button>
        </Empty>
      );
    }
    return (
      <div>
        <div style={{ fontSize: 12, color: 'var(--text-tertiary)', marginBottom: 4 }}>
          共 {subscriptions.length} 个订阅
        </div>
        {subscriptions.map(renderSubscriptionItem)}
      </div>
    );
  };

  const title = view === 'form' ? (
    <Space size={4}>
      <Button type="text" size="small" icon={<ArrowLeftOutlined />} onClick={backToList} title="返回订阅列表" />
      <span>{editing ? '编辑订阅' : '新建订阅'}</span>
    </Space>
  ) : (
    <div>
      <div style={{ fontWeight: 600 }}>看板订阅</div>
      <div style={{ fontSize: 12, color: 'var(--text-tertiary)', fontWeight: 400 }}>
        {dashboard?.name || ''}
      </div>
    </div>
  );

  return (
    <>
      <Drawer
        title={title}
        open={open}
        onClose={handleClose}
        width={620}
        destroyOnHidden
        extra={view === 'list' ? (
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>新建订阅</Button>
        ) : null}
        footer={view === 'form' ? (
          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
            <Button onClick={backToList} disabled={saving}>取消</Button>
            <Button type="primary" loading={saving} onClick={handleSubmit}>保存</Button>
          </div>
        ) : null}
      >
        {view === 'list' ? renderList() : (
          <Form
            form={form}
            layout="vertical"
            requiredMark
            initialValues={{ enabled: true, frequency: 'daily' }}
          >
            {formError && (
              <Alert
                type="error"
                showIcon
                closable
                style={{ marginBottom: 16 }}
                message="保存失败"
                description={formError}
                onClose={() => setFormError('')}
              />
            )}
            {removedMetrics.length > 0 && (
              <Alert
                type="warning"
                showIcon
                closable
                style={{ marginBottom: 16 }}
                message="部分指标已不在当前看板中，保存后将不再推送"
                description={removedMetrics.join('、')}
                onClose={() => setRemovedMetrics([])}
              />
            )}

            <Form.Item
              name="name"
              label="订阅名称"
              required
              rules={[
                {
                  validator: (_, value?: string) => {
                    const v = (value || '').trim();
                    if (!v) return Promise.reject(new Error('请输入订阅名称'));
                    if (v.length > 50) return Promise.reject(new Error('订阅名称最多 50 个字符'));
                    return Promise.resolve();
                  },
                },
              ]}
            >
              <Input placeholder="例如：每日经营概览" maxLength={50} showCount />
            </Form.Item>

            <Form.Item name="enabled" label="启用状态" valuePropName="checked">
              <Switch checkedChildren="启用" unCheckedChildren="停用" />
            </Form.Item>

            <div style={{ display: 'flex', gap: 8 }}>
              <Form.Item
                name="frequency"
                label="推送频率"
                style={{ width: 120 }}
                rules={[{ required: true, message: '请选择推送频率' }]}
              >
                <Select
                  options={FREQUENCY_OPTIONS}
                  onChange={() => form.setFieldsValue({ weekday: 1, day: 1 })}
                />
              </Form.Item>
              {frequency === 'weekly' && (
                <Form.Item
                  name="weekday"
                  label="星期"
                  style={{ width: 110 }}
                  rules={[{ required: true, message: '请选择星期' }]}
                >
                  <Select options={WEEKDAY_OPTIONS} placeholder="选择星期" />
                </Form.Item>
              )}
              {frequency === 'monthly' && (
                <Form.Item
                  name="day"
                  label="日期"
                  style={{ width: 110 }}
                  rules={[{ required: true, message: '请选择日期' }]}
                >
                  <Select options={DAY_OPTIONS} placeholder="选择日期" />
                </Form.Item>
              )}
              <Form.Item
                name="scheduleTime"
                label="推送时间"
                style={{ flex: 1 }}
                rules={[{ required: true, message: '请选择推送时间' }]}
              >
                <TimePicker format="HH:mm" minuteStep={5} style={{ width: '100%' }} placeholder="选择时间" />
              </Form.Item>
            </div>

            <Form.Item
              label="接收人"
              required
              extra={`输入飞书 openId 与显示名，1-${MAX_RECEIVERS} 人`}
              style={{ marginBottom: 8 }}
            >
              <Form.List name="receivers">
                {(fields, { add, remove }) => (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                    {fields.map(({ key, name, ...restField }, index) => (
                      <div key={key} style={{ display: 'flex', gap: 8, alignItems: 'flex-start' }}>
                        <Form.Item
                          {...restField}
                          name={[name, 'openId']}
                          style={{ flex: 1, marginBottom: 0 }}
                          rules={[
                            {
                              validator: (_, value?: string) => {
                                const v = (value || '').trim();
                                if (!v) return Promise.reject(new Error('请输入飞书 openId'));
                                if (/\s/.test(v)) return Promise.reject(new Error('openId 不能包含空格'));
                                const rows: ReceiverRow[] = form.getFieldValue('receivers') || [];
                                const duplicated = rows.filter(r => (r?.openId || '').trim() === v).length > 1;
                                if (duplicated) return Promise.reject(new Error('openId 重复'));
                                return Promise.resolve();
                              },
                            },
                          ]}
                        >
                          <Input placeholder={`第 ${index + 1} 位：飞书 openId（ou_xxx）`} allowClear />
                        </Form.Item>
                        <Form.Item
                          {...restField}
                          name={[name, 'name']}
                          style={{ flex: 1, marginBottom: 0 }}
                          rules={[
                            {
                              validator: (_, value?: string) => (
                                (value || '').trim()
                                  ? Promise.resolve()
                                  : Promise.reject(new Error('请输入显示名'))
                              ),
                            },
                          ]}
                        >
                          <Input placeholder="显示名" allowClear />
                        </Form.Item>
                        <Button
                          type="text"
                          danger
                          icon={<DeleteOutlined />}
                          disabled={fields.length <= 1}
                          title={fields.length <= 1 ? '至少保留 1 个接收人' : '删除该接收人'}
                          onClick={() => remove(name)}
                        />
                      </div>
                    ))}
                    <Button
                      type="dashed"
                      block
                      icon={<PlusOutlined />}
                      disabled={fields.length >= MAX_RECEIVERS}
                      onClick={() => add({ openId: '', name: '' })}
                    >
                      添加接收人（{fields.length}/{MAX_RECEIVERS}）
                    </Button>
                  </div>
                )}
              </Form.List>
            </Form.Item>

            <Form.Item
              name="metricChartIds"
              label="指标摘要"
              extra={chartOptions.length > 0
                ? `从当前看板的图表中选择，最多 ${MAX_METRICS} 个；不选则只推送订阅名称与看板链接`
                : '当前看板还没有图表，无法选择指标摘要'}
            >
              <Select
                mode="multiple"
                allowClear
                showSearch
                optionFilterProp="label"
                maxTagCount="responsive"
                maxCount={MAX_METRICS}
                disabled={chartOptions.length === 0}
                placeholder={chartOptions.length > 0 ? '选择需要推送摘要的图表（可多选）' : '暂无可选图表'}
                options={chartOptions}
              />
            </Form.Item>
          </Form>
        )}
      </Drawer>

      <Modal
        title="发送结果"
        open={!!triggerResult}
        onCancel={() => setTriggerResult(null)}
        footer={<Button type="primary" onClick={() => setTriggerResult(null)}>知道了</Button>}
        width={520}
      >
        {triggerResult && (
          <Space direction="vertical" size={12} style={{ width: '100%' }}>
            <Alert
              type={triggerResult.data.success ? 'success' : 'error'}
              showIcon
              message={triggerResult.data.success ? '发送成功' : '发送失败'}
              description={triggerResult.data.title || `订阅「${triggerResult.name}」`}
            />
            {triggerResult.data.lines.length > 0 && (
              <div style={{
                background: 'var(--bg-layout)', border: '1px solid var(--border)', borderRadius: 6,
                padding: '8px 12px', fontSize: 13, maxHeight: 260, overflow: 'auto', whiteSpace: 'pre-wrap',
                wordBreak: 'break-word', color: 'var(--text-secondary)',
              }}>
                {triggerResult.data.lines.join('\n')}
              </div>
            )}
            {triggerResult.data.notifyErrors.length > 0 && (
              <Alert
                type="warning"
                showIcon
                message={`${triggerResult.data.notifyErrors.length} 个接收人发送失败`}
                description={
                  <ul style={{ margin: 0, paddingLeft: 18, fontSize: 12 }}>
                    {triggerResult.data.notifyErrors.map((err, index) => (
                      <li key={index} style={{ wordBreak: 'break-all' }}>{err}</li>
                    ))}
                  </ul>
                }
              />
            )}
          </Space>
        )}
      </Modal>
    </>
  );
};

export default DashboardSubscriptionDrawer;
