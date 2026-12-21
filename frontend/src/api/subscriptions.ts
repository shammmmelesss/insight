import api from '@/api/client';
import type {
  DashboardSubscription,
  SubscriptionListResponse,
  SubscriptionMetricSummary,
  SubscriptionReceiver,
  SubscriptionRequest,
  SubscriptionTriggerResponse,
} from '@shared/api.interface';

const basePath = (dashboardId: string) => `/api/dashboards/${dashboardId}/subscriptions`;

/** 后端可能把数组字段以 JSON 字符串返回，这里统一解析成数组。 */
function parseArray<T>(raw: T[] | string | null | undefined): T[] {
  if (Array.isArray(raw)) return raw;
  if (typeof raw === 'string') {
    try {
      const parsed = JSON.parse(raw);
      return Array.isArray(parsed) ? parsed : [];
    } catch {
      return [];
    }
  }
  return [];
}

function normalizeSubscription(raw: Record<string, unknown>): DashboardSubscription {
  const sub = raw as unknown as DashboardSubscription;
  return {
    ...sub,
    enabled: raw.enabled === true || raw.enabled === 'true' || raw.enabled === 1,
    receivers: parseArray<SubscriptionReceiver>(raw.receivers as SubscriptionReceiver[] | string),
    metricSummary: parseArray<SubscriptionMetricSummary>(raw.metricSummary as SubscriptionMetricSummary[] | string),
  };
}

/** 获取看板的订阅列表。 */
export async function fetchSubscriptions(dashboardId: string): Promise<SubscriptionListResponse> {
  const res = await api.get(basePath(dashboardId));
  const items: Record<string, unknown>[] = res.data?.items ?? [];
  return {
    items: items.map(normalizeSubscription),
    total: typeof res.data?.total === 'number' ? res.data.total : items.length,
  };
}

/** 新建订阅。 */
export async function createSubscription(
  dashboardId: string,
  payload: SubscriptionRequest,
): Promise<DashboardSubscription> {
  const res = await api.post(basePath(dashboardId), payload);
  return normalizeSubscription(res.data);
}

/** 更新订阅（契约只约定 200，不依赖响应体）。 */
export async function updateSubscription(
  dashboardId: string,
  subscriptionId: string,
  payload: SubscriptionRequest,
): Promise<void> {
  await api.put(`${basePath(dashboardId)}/${subscriptionId}`, payload);
}

/** 删除订阅。 */
export async function deleteSubscription(dashboardId: string, subscriptionId: string): Promise<void> {
  await api.delete(`${basePath(dashboardId)}/${subscriptionId}`);
}

/** 立即发送一次订阅。 */
export async function triggerSubscription(
  dashboardId: string,
  subscriptionId: string,
): Promise<SubscriptionTriggerResponse> {
  const res = await api.post(`${basePath(dashboardId)}/${subscriptionId}/trigger`);
  return {
    success: res.data?.success === true,
    title: res.data?.title ?? '',
    lines: Array.isArray(res.data?.lines) ? res.data.lines : [],
    notifyErrors: Array.isArray(res.data?.notifyErrors) ? res.data.notifyErrors : [],
  };
}

/** 从后端错误响应中提取可展示的错误文案。 */
export function subscriptionErrorMessage(error: unknown, fallback: string): string {
  const resp = (error as { response?: { data?: { error?: string; message?: string } } })?.response;
  return resp?.data?.error || resp?.data?.message || fallback;
}
