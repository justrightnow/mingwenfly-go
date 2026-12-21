import { useCallback, useEffect, useMemo, useState } from 'react';
import { api, type CategoryReport, type MonthlyReport, type Summary } from '../api';
import { errorMessage, formatMoney, formatNumber, monthLabel } from '../format';
import { EmptyState, LoadingRows, Notice, PageHeader, Select } from '../components/ui';

function compactNumber(value: number): string {
  if (Math.abs(value) >= 10000) {
    return new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 }).format(value);
  }
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 0 }).format(value);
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

function CategoryBars({
  title,
  entries,
  tone,
  currency,
}: {
  title: string;
  entries: Array<{ name: string; value: number }>;
  tone: 'income' | 'expense';
  currency: string;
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
            <li key={entry.name} className="cat-row row-in" style={{ animationDelay: `${idx * 35}ms` }}>
              <div className="cat-row__top">
                <span className="cat-row__name">{entry.name}</span>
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
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export function ReportsPage() {
  const [summary, setSummary] = useState<Summary | null>(null);
  const [monthly, setMonthly] = useState<MonthlyReport>({});
  const [catReport, setCatReport] = useState<CategoryReport | null>(null);
  const [categoryNames, setCategoryNames] = useState<Map<string, string>>(new Map());
  const [currencies, setCurrencies] = useState<string[]>([]);
  const [currency, setCurrency] = useState('');
  const [loading, setLoading] = useState(true);
  const [summaryLoading, setSummaryLoading] = useState(false);
  const [error, setError] = useState('');
  const [convertNotice, setConvertNotice] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [sum, mon, cats, categoryList, accounts] = await Promise.all([
        api.summary(),
        api.monthlyReport(),
        api.categoryReport(),
        api.categories(),
        api.accounts(),
      ]);
      setSummary(sum);
      setMonthly(mon ?? {});
      setCatReport(cats);
      setCategoryNames(new Map(categoryList.map((c) => [c.id, c.name])));
      setCurrencies(Array.from(new Set(['CNY', 'USD', 'EUR', ...accounts.map((a) => a.currency)])).sort());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (loading || !currency) return;
    let cancelled = false;
    setSummaryLoading(true);
    setConvertNotice('');
    api
      .summary(currency)
      .then((converted) => {
        if (!cancelled) setSummary(converted);
      })
      .catch((err) => {
        if (!cancelled) {
          setConvertNotice(`${errorMessage(err)}，已显示原始币种数据`);
          void api.summary().then((raw) => !cancelled && setSummary(raw));
        }
      })
      .finally(() => {
        if (!cancelled) setSummaryLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [currency, loading]);

  function changeCurrency(next: string) {
    setCurrency(next);
    if (!next) {
      setConvertNotice('');
      void api.summary().then(setSummary);
    }
  }

  const displayCurrency = summary?.display_currency || 'CNY';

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
      .map(([id, value]) => ({ name: categoryNames.get(id) ?? '未命名分类', value: Number(value) }))
      .filter((e) => e.value > 0)
      .sort((a, b) => b.value - a.value);
  }, [catReport, categoryNames]);

  const incomeEntries = useMemo(() => {
    if (!catReport) return [];
    return Object.entries(catReport.income_by_category)
      .map(([id, value]) => ({ name: categoryNames.get(id) ?? '未命名分类', value: Number(value) }))
      .filter((e) => e.value > 0)
      .sort((a, b) => b.value - a.value);
  }, [catReport, categoryNames]);

  return (
    <div className="page">
      <PageHeader
        index="03"
        eyebrow="REPORTS / 报表"
        title="报表"
        description="把流水汇总成可读的收支图景：月度趋势、分类构成与净资产概览。"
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
              <p className="summary-card__foot">全部收入类交易合计</p>
            </article>
            <article className="summary-card">
              <p className="eyebrow">EXPENSE / 支出</p>
              <p className="summary-card__value summary-card__value--out">
                {formatMoney(summary.expense, displayCurrency)}
              </p>
              <p className="summary-card__foot">全部支出类交易合计</p>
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
              <p className="summary-card__foot">
                收入 − 支出 · 分录 {summary.journal_lines} 行
              </p>
            </article>
          </section>

          <section className="report-section reveal" style={{ animationDelay: '120ms' }}>
            <div className="section-head">
              <div>
                <p className="eyebrow">MONTHLY FLOW</p>
                <h2 className="section-title">月度收支</h2>
              </div>
              <span className="section-note mono">{monthlyRows.length} 个月份</span>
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
                      {[...monthlyRows].reverse().map((row) => (
                        <tr key={row.month}>
                          <td className="mono">{row.month}</td>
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
              </div>
            )}
          </section>

          <section className="report-section reveal" style={{ animationDelay: '180ms' }}>
            <div className="section-head">
              <div>
                <p className="eyebrow">BY CATEGORY</p>
                <h2 className="section-title">分类构成</h2>
              </div>
              <span className="section-note mono">TOP CATEGORIES</span>
            </div>
            <div className="sheet cat-sheet">
              <div className="cat-grid">
                <CategoryBars
                  title="支出分类"
                  entries={expenseEntries}
                  tone="expense"
                  currency={displayCurrency}
                />
                <CategoryBars
                  title="收入分类"
                  entries={incomeEntries}
                  tone="income"
                  currency={displayCurrency}
                />
              </div>
            </div>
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
