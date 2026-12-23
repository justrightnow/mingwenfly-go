import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  api,
  type AccountReport,
  type AccountType,
  type BudgetReport,
  type Category,
  type CategoryReport,
  type MonthlyReport,
  type NetWorthReport,
  type Summary,
  type TagReport,
} from '../api';
import {
  accountTypeLabels,
  errorMessage,
  formatDate,
  formatMoney,
  formatNumber,
  monthLabel,
  toDateInput,
} from '../format';
import { Button, EmptyState, Input, LoadingRows, Notice, PageHeader, Select } from '../components/ui';

function compactNumber(value: number): string {
  if (Math.abs(value) >= 10000) {
    return new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 }).format(value);
  }
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 0 }).format(value);
}

function monthRange(month: string): { from: string; to: string } {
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

function quickRange(kind: 'all' | 'month' | '30d' | 'year' | '12m'): { from: string; to: string } {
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

function MonthlyChart({ data }: { data: Array<{ month: string; income: number; expense: number }> }) {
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

function NetWorthChart({ report }: { report: NetWorthReport }) {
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

function CategoryBars({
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

export function ReportsPage() {
  const navigate = useNavigate();
  const [summary, setSummary] = useState<Summary | null>(null);
  const [monthly, setMonthly] = useState<MonthlyReport>({});
  const [catReport, setCatReport] = useState<CategoryReport | null>(null);
  const [accountReport, setAccountReport] = useState<AccountReport | null>(null);
  const [tagReport, setTagReport] = useState<TagReport | null>(null);
  const [budgetReport, setBudgetReport] = useState<BudgetReport | null>(null);
  const [netWorth, setNetWorth] = useState<NetWorthReport | null>(null);
  const [categories, setCategories] = useState<Category[]>([]);
  const [currencies, setCurrencies] = useState<string[]>([]);
  const [currency, setCurrency] = useState('');
  const [dateFrom, setDateFrom] = useState('');
  const [dateTo, setDateTo] = useState('');
  const [netWorthInterval, setNetWorthInterval] = useState<'month' | 'day'>('month');
  const [loading, setLoading] = useState(true);
  const [summaryLoading, setSummaryLoading] = useState(false);
  const [error, setError] = useState('');
  const [convertNotice, setConvertNotice] = useState('');

  const range = useMemo(
    () => ({ date_from: dateFrom || undefined, date_to: dateTo || undefined }),
    [dateFrom, dateTo],
  );

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [sum, mon, cats, accReport, tagsReport, budgetsReport, worth, categoryList, accountList] =
        await Promise.all([
          api.summary(undefined, range),
          api.monthlyReport(range),
          api.categoryReport(range),
          api.accountReport(range),
          api.tagReport(range),
          api.budgetReport(range),
          api.netWorthReport({ ...range, interval: netWorthInterval }),
          api.categories(),
          api.accounts(),
        ]);
      setSummary(sum);
      setMonthly(mon ?? {});
      setCatReport(cats);
      setAccountReport(accReport);
      setTagReport(tagsReport);
      setBudgetReport(budgetsReport);
      setNetWorth(worth);
      setCategories(categoryList);
      setCurrencies(
        Array.from(new Set(['CNY', 'USD', 'EUR', ...accountList.map((a) => a.currency)])).sort(),
      );
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [range, netWorthInterval]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (loading || !currency) return;
    let cancelled = false;
    setSummaryLoading(true);
    setConvertNotice('');
    api
      .summary(currency, range)
      .then((converted) => {
        if (!cancelled) setSummary(converted);
      })
      .catch((err) => {
        if (!cancelled) {
          setConvertNotice(`${errorMessage(err)}，已显示原始币种数据`);
          void api.summary(undefined, range).then((raw) => !cancelled && setSummary(raw));
        }
      })
      .finally(() => {
        if (!cancelled) setSummaryLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [currency, loading, range]);

  function changeCurrency(next: string) {
    setCurrency(next);
    if (!next) {
      setConvertNotice('');
      void api.summary(undefined, range).then(setSummary);
    }
  }

  function applyQuickRange(kind: 'all' | 'month' | '30d' | 'year' | '12m') {
    const next = quickRange(kind);
    setDateFrom(next.from);
    setDateTo(next.to);
  }

  function transactionsLink(
    extra: Record<string, string>,
    override?: { from?: string; to?: string },
  ): string {
    const query = new URLSearchParams();
    const from = override?.from ?? dateFrom;
    const to = override?.to ?? dateTo;
    if (from) query.set('date_from', from);
    if (to) query.set('date_to', to);
    for (const [key, value] of Object.entries(extra)) {
      if (value) query.set(key, value);
    }
    return `/transactions?${query.toString()}`;
  }

  const displayCurrency = summary?.display_currency || 'CNY';
  const categoryNames = useMemo(
    () => new Map(categories.map((c) => [c.id, c.name])),
    [categories],
  );

  const monthlyRows = useMemo(
    () =>
      Object.entries(monthly)
        .map(([month, values]) => ({
          month,
          income: Number(values.income),
          expense: Number(values.expense),
          net: Number(values.net),
        }))
        .sort((a, b) => a.month.localeCompare(b.month)),
    [monthly],
  );

  const expenseEntries = useMemo(() => {
    if (!catReport) return [];
    return Object.entries(catReport.expense_by_category)
      .map(([id, value]) => ({ id, name: categoryNames.get(id) ?? '未命名分类', value: Number(value) }))
      .filter((e) => e.value > 0)
      .sort((a, b) => b.value - a.value);
  }, [catReport, categoryNames]);

  const incomeEntries = useMemo(() => {
    if (!catReport) return [];
    return Object.entries(catReport.income_by_category)
      .map(([id, value]) => ({ id, name: categoryNames.get(id) ?? '未命名分类', value: Number(value) }))
      .filter((e) => e.value > 0)
      .sort((a, b) => b.value - a.value);
  }, [catReport, categoryNames]);

  const tagRows = useMemo(() => {
    if (!tagReport) return [];
    const ids = new Set([
      ...Object.keys(tagReport.income_by_tag ?? {}),
      ...Object.keys(tagReport.expense_by_tag ?? {}),
    ]);
    return Array.from(ids)
      .map((id) => {
        const income = Number(tagReport.income_by_tag[id] ?? 0);
        const expense = Number(tagReport.expense_by_tag[id] ?? 0);
        return {
          id,
          name: tagReport.tag_names?.[id] ?? '未知标签',
          income,
          expense,
          net: income - expense,
        };
      })
      .filter((row) => row.income > 0 || row.expense > 0)
      .sort((a, b) => b.income + b.expense - (a.income + a.expense));
  }, [tagReport]);

  const budgets = budgetReport?.budgets ?? [];
  const accountRows = accountReport?.accounts ?? [];

  return (
    <div className="page">
      <PageHeader
        index="03"
        eyebrow="REPORTS / 报表"
        title="报表"
        description="把流水汇总成可读的收支图景：日期范围、月度趋势、分类构成、账户与标签流向、预算执行与净资产走势。"
        actions={
          <div className="currency-picker">
            <span className="eyebrow">DISPLAY</span>
            <Select
              value={currency}
              onChange={(e) => changeCurrency(e.target.value)}
              aria-label="折算币种"
              disabled={summaryLoading}
            >
              <option value="">原始币种</option>
              {currencies.map((c) => (
                <option key={c} value={c}>
                  折算为 {c}
                </option>
              ))}
            </Select>
          </div>
        }
      />

      <section className="report-range reveal" style={{ animationDelay: '40ms' }}>
        <div className="report-range__quick">
          <button className="chip" onClick={() => applyQuickRange('month')}>
            本月
          </button>
          <button className="chip" onClick={() => applyQuickRange('30d')}>
            近 30 天
          </button>
          <button className="chip" onClick={() => applyQuickRange('12m')}>
            近 12 个月
          </button>
          <button className="chip" onClick={() => applyQuickRange('year')}>
            今年
          </button>
          <button className="chip" onClick={() => applyQuickRange('all')}>
            全部
          </button>
        </div>
        <div className="report-range__dates">
          <span className="eyebrow">RANGE</span>
          <Input
            type="date"
            value={dateFrom}
            onChange={(e) => setDateFrom(e.target.value)}
            aria-label="报表开始日期"
          />
          <span className="filters__dash">—</span>
          <Input
            type="date"
            value={dateTo}
            onChange={(e) => setDateTo(e.target.value)}
            aria-label="报表结束日期"
          />
          {dateFrom || dateTo ? (
            <Button variant="quiet" onClick={() => applyQuickRange('all')}>
              清除
            </Button>
          ) : null}
        </div>
      </section>

      {error ? <Notice tone="error">{error}</Notice> : null}
      {convertNotice ? <Notice tone="info">{convertNotice}</Notice> : null}

      {loading ? (
        <section className="sheet">
          <LoadingRows rows={5} />
        </section>
      ) : summary ? (
        <>
          <section className="report-grid reveal" style={{ animationDelay: '60ms' }}>
            <article className="summary-card summary-card--feature">
              <p className="eyebrow eyebrow--light">NET WORTH / 净资产</p>
              <p className="summary-card__value">{formatMoney(summary.net_worth, displayCurrency)}</p>
              <p className="summary-card__foot">
                覆盖 {summary.account_count} 个账户 · {summary.transaction_count} 笔交易
              </p>
            </article>
            <article className="summary-card">
              <p className="eyebrow">INCOME / 收入</p>
              <p className="summary-card__value summary-card__value--in">
                {formatMoney(summary.income, displayCurrency)}
              </p>
              <p className="summary-card__foot">
                {dateFrom || dateTo ? '所选日期范围内的收入合计' : '全部收入类交易合计'}
              </p>
            </article>
            <article className="summary-card">
              <p className="eyebrow">EXPENSE / 支出</p>
              <p className="summary-card__value summary-card__value--out">
                {formatMoney(summary.expense, displayCurrency)}
              </p>
              <p className="summary-card__foot">
                {dateFrom || dateTo ? '所选日期范围内的支出合计' : '全部支出类交易合计'}
              </p>
            </article>
            <article className="summary-card">
              <p className="eyebrow">NET / 结余</p>
              <p
                className={`summary-card__value ${
                  Number(summary.net) < 0 ? 'summary-card__value--out' : 'summary-card__value--in'
                }`}
              >
                {formatMoney(summary.net, displayCurrency)}
              </p>
              <p className="summary-card__foot">收入 − 支出 · 分录 {summary.journal_lines} 行</p>
            </article>
          </section>

          <section className="report-section reveal" style={{ animationDelay: '120ms' }}>
            <div className="section-head">
              <div>
                <p className="eyebrow">NET WORTH TREND</p>
                <h2 className="section-title">净资产走势</h2>
              </div>
              <div className="section-tools">
                <span className="section-note mono">CURRENT {formatMoney(netWorth?.current_net_worth ?? summary.net_worth, displayCurrency)}</span>
                <Select
                  value={netWorthInterval}
                  onChange={(e) => setNetWorthInterval(e.target.value as 'month' | 'day')}
                  aria-label="净资产走势粒度"
                >
                  <option value="month">按月</option>
                  <option value="day">按日</option>
                </Select>
              </div>
            </div>
            <div className="sheet chart-sheet">
              {netWorth ? <NetWorthChart report={netWorth} /> : <p className="cat-panel__empty">暂无走势数据</p>}
            </div>
          </section>

          <section className="report-section reveal" style={{ animationDelay: '160ms' }}>
            <div className="section-head">
              <div>
                <p className="eyebrow">MONTHLY FLOW</p>
                <h2 className="section-title">月度收支</h2>
              </div>
              <span className="section-note mono">{monthlyRows.length} 个月份 · 点击月份下钻</span>
            </div>
            {monthlyRows.length === 0 ? (
              <div className="sheet">
                <EmptyState
                  title="还没有月度数据"
                  description="记录几笔收入或支出交易后，这里会自动生成月度趋势图。"
                />
              </div>
            ) : (
              <div className="monthly-layout">
                <div className="sheet chart-sheet">
                  <MonthlyChart data={monthlyRows} />
                </div>
                <div className="sheet monthly-table-sheet">
                  <table className="ledger-table ledger-table--compact">
                    <thead>
                      <tr>
                        <th>月份</th>
                        <th className="num">收入</th>
                        <th className="num">支出</th>
                        <th className="num">结余</th>
                      </tr>
                    </thead>
                    <tbody>
                      {[...monthlyRows].reverse().map((row) => {
                        const bounds = monthRange(row.month);
                        return (
                          <tr
                            key={row.month}
                            className="row-link"
                            onClick={() =>
                              navigate(transactionsLink({}, { from: bounds.from, to: bounds.to }))
                            }
                          >
                            <td className="mono">{row.month} ↗</td>
                            <td className="num mono amount--in">{formatNumber(row.income)}</td>
                            <td className="num mono amount--out">{formatNumber(row.expense)}</td>
                            <td className={`num mono ${row.net < 0 ? 'amount--out' : 'amount--in'}`}>
                              {formatNumber(row.net)}
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </div>
            )}
          </section>

          <section className="report-section reveal" style={{ animationDelay: '200ms' }}>
            <div className="section-head">
              <div>
                <p className="eyebrow">BY CATEGORY</p>
                <h2 className="section-title">分类构成</h2>
              </div>
              <span className="section-note mono">TOP CATEGORIES · 点击下钻</span>
            </div>
            <div className="sheet cat-sheet">
              <div className="cat-grid">
                <CategoryBars
                  title="支出分类"
                  entries={expenseEntries}
                  tone="expense"
                  currency={displayCurrency}
                  linkFor={(id) => transactionsLink({ category_id: id, type: 'withdrawal' })}
                />
                <CategoryBars
                  title="收入分类"
                  entries={incomeEntries}
                  tone="income"
                  currency={displayCurrency}
                  linkFor={(id) => transactionsLink({ category_id: id, type: 'deposit' })}
                />
              </div>
            </div>
          </section>

          <section className="report-section reveal" style={{ animationDelay: '240ms' }}>
            <div className="section-head">
              <div>
                <p className="eyebrow">BY ACCOUNT</p>
                <h2 className="section-title">账户流向</h2>
              </div>
              <span className="section-note mono">{accountRows.length} 个账户 · 点击账户下钻</span>
            </div>
            <div className="sheet">
              {accountRows.length === 0 ? (
                <p className="cat-panel__empty">所选范围内暂无账户数据。</p>
              ) : (
                <div className="table-wrap">
                  <table className="ledger-table ledger-table--compact">
                    <thead>
                      <tr>
                        <th>账户</th>
                        <th>类型</th>
                        <th>币种</th>
                        <th className="num">当前余额</th>
                        <th className="num">流入</th>
                        <th className="num">流出</th>
                        <th className="num">净变化</th>
                      </tr>
                    </thead>
                    <tbody>
                      {accountRows.map((row) => (
                        <tr key={row.account_id}>
                          <td>
                            <Link
                              className="row-anchor"
                              to={transactionsLink({ account_id: row.account_id })}
                            >
                              {row.name} ↗
                            </Link>
                          </td>
                          <td>{accountTypeLabels[row.type as AccountType] ?? row.type}</td>
                          <td className="mono">{row.currency}</td>
                          <td className="num mono">{formatMoney(row.balance, row.currency)}</td>
                          <td className="num mono amount--in">{formatNumber(row.inflow)}</td>
                          <td className="num mono amount--out">{formatNumber(row.outflow)}</td>
                          <td className={`num mono ${Number(row.net_change) < 0 ? 'amount--out' : 'amount--in'}`}>
                            {formatNumber(row.net_change)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </section>

          <section className="report-section reveal" style={{ animationDelay: '280ms' }}>
            <div className="section-head">
              <div>
                <p className="eyebrow">BY TAG</p>
                <h2 className="section-title">标签收支</h2>
              </div>
              <span className="section-note mono">{tagRows.length} 个标签 · 点击下钻</span>
            </div>
            <div className="sheet">
              {tagRows.length === 0 ? (
                <p className="cat-panel__empty">所选范围内暂无带标签的交易。</p>
              ) : (
                <div className="table-wrap">
                  <table className="ledger-table ledger-table--compact">
                    <thead>
                      <tr>
                        <th>标签</th>
                        <th className="num">收入</th>
                        <th className="num">支出</th>
                        <th className="num">净额</th>
                      </tr>
                    </thead>
                    <tbody>
                      {tagRows.map((row) => (
                        <tr key={row.id}>
                          <td>
                            <Link className="row-anchor" to={transactionsLink({ tag_id: row.id })}>
                              #{row.name} ↗
                            </Link>
                          </td>
                          <td className="num mono amount--in">{formatNumber(row.income)}</td>
                          <td className="num mono amount--out">{formatNumber(row.expense)}</td>
                          <td className={`num mono ${row.net < 0 ? 'amount--out' : 'amount--in'}`}>
                            {formatNumber(row.net)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </section>

          <section className="report-section reveal" style={{ animationDelay: '320ms' }}>
            <div className="section-head">
              <div>
                <p className="eyebrow">BUDGETS</p>
                <h2 className="section-title">预算执行</h2>
              </div>
              <span className="section-note mono">{budgets.length} 个预算</span>
            </div>
            {budgets.length === 0 ? (
              <div className="sheet">
                <EmptyState title="暂无预算" description="在预算页面创建预算后，这里会展示所选范围内的执行进度。" />
              </div>
            ) : (
              <div className="budget-report-grid">
                {budgets.map((budget) => {
                  const pct = Math.max(0, Math.min(100, budget.percent));
                  return (
                    <article className="budget-report-card" key={budget.id}>
                      <div className="budget-report-card__head">
                        <div>
                          <strong>{budget.name}</strong>
                          <span className="cell-sub">
                            {budget.start_date.slice(0, 10)} — {budget.end_date.slice(0, 10)}
                          </span>
                        </div>
                        <span className={`badge${budget.over_budget ? ' badge--expense' : ' badge--asset'}`}>
                          {budget.over_budget ? '超支' : `${budget.percent.toFixed(0)}%`}
                        </span>
                      </div>
                      <div className="budget-mini__bar">
                        <span
                          className={`budget-mini__fill${budget.over_budget ? ' budget-mini__fill--over' : ''}`}
                          style={{ width: `${Math.max(2, pct)}%` }}
                        />
                      </div>
                      <div className="budget-report-card__nums">
                        <span>已花 {formatMoney(budget.spent, budget.currency)}</span>
                        <span>预算 {formatMoney(budget.amount, budget.currency)}</span>
                        <span>剩余 {formatMoney(budget.remaining, budget.currency)}</span>
                      </div>
                    </article>
                  );
                })}
              </div>
            )}
          </section>
        </>
      ) : (
        <section className="sheet">
          <EmptyState title="暂无报表数据" description="创建账户并记录交易后，报表会自动汇总。" />
        </section>
      )}
    </div>
  );
}
