import { DashboardLayoutItem } from '@shared/api.interface';

// 看板网格配置：编辑态与查看态必须共用同一套列数、行高和坐标换算，
// 否则同一份 layout 在两种状态下的位置会不一致。
export const GRID_COLS = 12;
export const GRID_ROW_HEIGHT = 30;
export const GRID_MARGIN: [number, number] = [10, 10];
export const GRID_DEFAULT_W = 6;
export const GRID_DEFAULT_H = 10;

export interface RGLLayoutItem {
  i: string;
  x: number;
  y: number;
  w: number;
  h: number;
  minW?: number;
  minH?: number;
  static?: boolean;
}

// Total pixel height of a grid item: rowHeight * h + margin * (h - 1)
export const gridItemPixelHeight = (h: number) =>
  GRID_ROW_HEIGHT * h + GRID_MARGIN[1] * (h - 1);

// Chart area height = grid item total - card header (40px) - body padding (20px)
export const gridChartAreaHeight = (h: number) =>
  Math.max(120, gridItemPixelHeight(h) - 60);

// 置顶文本组件不参与网格布局
export const isTopTextItem = (item: DashboardLayoutItem) =>
  item.type === 'text' && item.position === 'top';

// 检测旧布局格式（width <= 8 且 height <= 8 视为 RGL 之前的两列格式）
export const toRGLLayout = (items: DashboardLayoutItem[]): RGLLayoutItem[] =>
  items.filter(item => !isTopTextItem(item)).map((item, index) => {
    // 文本组件始终是新格式，跳过旧布局兼容推断
    const isOld = item.type !== 'text' && item.width <= 8 && item.height <= 8;
    return {
      i: item.chartId,
      x: isOld ? 0 : item.x,
      y: isOld ? index * GRID_DEFAULT_H : item.y,
      w: isOld ? (item.width >= 8 ? GRID_COLS : GRID_DEFAULT_W) : item.width,
      h: isOld ? GRID_DEFAULT_H : item.height,
      minW: 3,
      minH: 4,
    };
  });
