import { Link } from 'react-router-dom';
import type { NetWorthReport } from '../../api';
import { formatDate, formatMoney, formatNumber, monthLabel, toDateInput } from '../../format';

export function compactNumber(value: number): string {
  if (Math.abs(value) >= 10000) {
    return new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 }).format(value);
  }
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 0 }).format(value);
}

export function monthRange(month: string): { from: string; to: string } {
  const [yearText, monthText] = month.split('-');
  const year = Number(yearText);
  const monthIndex = Number(monthText) - 1;
  if (!Number.isFinite(year) || !Number.isFinite(monthIndex)) {
    return { from: `${month}-01`, to: `${month}-01` };
  }
  const first = new Date(year, monthIndex, 1);
  const last = new Date(year, monthIndex + 1, 0);
  return { from: toDateInput(first), to: toDateInput(last) };
}

export function quickRange(kind: 'all' | 'month' | '30d' | 'year' | '12m'): { from: string; to: string } {
  const now = new Date();
  const to = toDateInput(now);
  if (kind === 'all') return { from: '', to: '' };
  if (kind === 'month') {
    return { from: toDateInput(new Date(now.getFullYear(), now.getMonth(), 1)), to };
  }
  if (kind === '30d') {
    const start = new Date(now);
    start.setDate(start.getDate() - 29);
    return { from: toDateInput(start), to };
  }
  if (kind === 'year') {
    return { from: toDateInput(new Date(now.getFullYear(), 0, 1)), to };
  }
  const start = new Date(now.getFullYear(), now.getMonth() - 11, 1);
  return { from: toDateInput(start), to };
}

export function MonthlyChart({ data }: { data: Array<{ month: string; income: number; expense: number }> }) {
  const width = 760;
  const height = 300;
  const pad = { top: 18, right: 16, bottom: 38, left: 64 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const rawMax = Math.max(...data.flatMap((d) => [d.income, d.expense]), 0);
  const magnitude = 10 ** Math.floor(Math.log10(rawMax > 0 ? rawMax : 1));
  const max = rawMax > 0 ? Math.ceil((rawMax * 1.15) / magnitude) * magnitude : 100;
  const ticks = 4;
  const groupW = plotW / data.length;
  const barW = Math.min(18, Math.max(5, groupW * 0.26));
  const gap = Math.min(6, barW * 0.4);

  const y = (value: number) => pad.top + plotH - (value / max) * plotH;

  return (
    <div className="chart-wrap">
      <svg viewBox={`0 0 ${width} ${height}`} className="chart" role="img" aria-label="月度收支柱状图">
        {Array.from({ length: ticks + 1 }).map((_, i) => {
          const value = (max / ticks) * i;
          const yPos = y(value);
          return (
            <g key={i}>
              <line x1={pad.left} x2={width - pad.right} y1={yPos} y2={yPos} className="chart__grid" />
              <text x={pad.left - 10} y={yPos + 4} textAnchor="end" className="chart__tick">
                {compactNumber(value)}
              </text>
            </g>
          );
        })}
        {data.map((d, i) => {
          const center = pad.left + groupW * i + groupW / 2;
          const incomeH = Math.max(0, (d.income / max) * plotH);
          const expenseH = Math.max(0, (d.expense / max) * plotH);
          return (
            <g key={d.month} className="chart__group">
              <rect
                x={center - gap / 2 - barW}
                y={y(d.income)}
                width={barW}
                height={incomeH}
                rx={1}
                className="chart__bar chart__bar--income"
              >
                <title>{`${monthLabel(d.month)} 收入 ${formatNumber(d.income)}`}</title>
              </rect>
              <rect
                x={center + gap / 2}
                y={y(d.expense)}
                width={barW}
                height={expenseH}
                rx={1}
                className="chart__bar chart__bar--expense"
              >
                <title>{`${monthLabel(d.month)} 支出 ${formatNumber(d.expense)}`}</title>
              </rect>
              <text x={center} y={height - 14} textAnchor="middle" className="chart__label">
                {monthLabel(d.month)}
              </text>
            </g>
          );
        })}
        <line
          x1={pad.left}
          x2={width - pad.right}
          y1={pad.top + plotH}
          y2={pad.top + plotH}
          className="chart__axis"
        />
      </svg>
      <div className="chart-legend">
        <span>
          <i className="legend-dot legend-dot--income" /> 收入
        </span>
        <span>
          <i className="legend-dot legend-dot--expense" /> 支出
        </span>
      </div>
    </div>
  );
}

export function NetWorthChart({ report }: { report: NetWorthReport }) {
  const points = report.points ?? [];
  if (points.length === 0) {
    return <p className="cat-panel__empty">所选范围内暂无净资产走势数据。</p>;
  }
  const width = 760;
  const height = 260;
  const pad = { top: 20, right: 18, bottom: 34, left: 66 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;
  const values = points.map((p) => Number(p.net_worth));
  const rawMin = Math.min(...values);
  const rawMax = Math.max(...values);
  const span = rawMax - rawMin;
  const padding = span > 0 ? span * 0.12 : Math.max(Math.abs(rawMax) * 0.1, 1);
  const min = rawMin - padding;
  const max = rawMax + padding;
  const x = (index: number) => pad.left + (points.length === 1 ? plotW / 2 : (index / (points.length - 1)) * plotW);
  const y = (value: number) => pad.top + plotH - ((value - min) / (max - min)) * plotH;
  const linePath = points.map((p, i) => `${i === 0 ? 'M' : 'L'} ${x(i).toFixed(1)} ${y(Number(p.net_worth)).toFixed(1)}`).join(' ');
  const areaPath = `${linePath} L ${x(points.length - 1).toFixed(1)} ${pad.top + plotH} L ${x(0).toFixed(1)} ${pad.top + plotH} Z`;
  const ticks = 4;
  const labelIndexes = Array.from(new Set([0, Math.floor((points.length - 1) / 2), points.length - 1])).filter(
    (i) => i >= 0 && i < points.length,
  );

  return (
    <div className="chart-wrap">
      <svg viewBox={`0 0 ${width} ${height}`} className="chart" role="img" aria-label="净资产走势图">
        {Array.from({ length: ticks + 1 }).map((_, i) => {
          const value = min + ((max - min) / ticks) * i;
          const yPos = y(value);
          return (
            <g key={i}>
              <line x1={pad.left} x2={width - pad.right} y1={yPos} y2={yPos} className="chart__grid" />
              <text x={pad.left - 10} y={yPos + 4} textAnchor="end" className="chart__tick">
                {compactNumber(value)}
              </text>
            </g>
          );
        })}
        <path d={areaPath} className="networth-area" />
        <path d={linePath} className="networth-line" />
        {points.map((point, index) => (
          <circle
            key={`${point.date}-${index}`}
            cx={x(index)}
            cy={y(Number(point.net_worth))}
            r={points.length > 40 ? 1.6 : 3}
            className="networth-dot"
          >
            <title>{`${formatDate(point.date)} · ${formatNumber(point.net_worth)}`}</title>
          </circle>
        ))}
        {labelIndexes.map((index) => (
          <text
            key={`label-${index}`}
            x={x(index)}
            y={height - 12}
            textAnchor={index === 0 ? 'start' : index === points.length - 1 ? 'end' : 'middle'}
            className="chart__label"
          >
            {formatDate(points[index].date)}
          </text>
        ))}
      </svg>
      <div className="chart-legend">
        <span>
          <i className="legend-dot legend-dot--income" /> 净资产（{report.interval === 'day' ? '按日' : '按月'}）
        </span>
      </div>
    </div>
  );
}

export function CategoryBars({
  title,
  entries,
  tone,
  currency,
  linkFor,
}: {
  title: string;
  entries: Array<{ id: string; name: string; value: number }>;
  tone: 'income' | 'expense';
  currency: string;
  linkFor: (id: string) => string;
}) {
  const total = entries.reduce((sum, e) => sum + e.value, 0);
  const max = Math.max(...entries.map((e) => e.value), 1);

  return (
    <div className="cat-panel">
      <div className="cat-panel__head">
        <h3>{title}</h3>
        <span className="mono">{formatMoney(total, currency)}</span>
      </div>
      {entries.length === 0 ? (
        <p className="cat-panel__empty">暂无数据</p>
      ) : (
        <ul className="cat-list">
          {entries.map((entry, idx) => (
            <li key={entry.id} className="row-in" style={{ animationDelay: `${idx * 35}ms` }}>
              <Link to={linkFor(entry.id)} className="cat-row">
                <div className="cat-row__top">
                  <span className="cat-row__name">{entry.name} ↗</span>
                  <span className="mono cat-row__amount">
                    {formatMoney(entry.value, currency)}
                    <small>{total > 0 ? `${((entry.value / total) * 100).toFixed(0)}%` : '0%'}</small>
                  </span>
                </div>
                <div className="cat-row__track">
                  <span
                    className={`cat-row__fill cat-row__fill--${tone}`}
                    style={{ width: `${Math.max(2, (entry.value / max) * 100)}%` }}
                  />
                </div>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

