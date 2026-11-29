/**
 * NeonOps - Frontend Application
 * Vanilla JS, embedded via Go embed.FS
 */

// ============================================================================
// XSS Prevention - Safe HTML escaping
// ============================================================================

const escapeHtml = (unsafe) => {
  if (unsafe === null || unsafe === undefined) return '';
  return String(unsafe)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#039;');
};

const escapeHtmlAttr = (unsafe) => {
  if (unsafe === null || unsafe === undefined) return '';
  return String(unsafe)
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#039;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
};

// Safe element creation - never use innerHTML with external data
const createElement = (tag, attrs = {}, children = []) => {
  const el = document.createElement(tag);
  for (const [key, val] of Object.entries(attrs)) {
    if (val === null || val === undefined) continue;
    if (key === 'className') {
      el.className = val;
    } else if (key.startsWith('on')) {
      el.addEventListener(key.slice(2), val);
    } else {
      el.setAttribute(key, val);
    }
  }
  for (const child of children) {
    if (typeof child === 'string') {
      el.appendChild(document.createTextNode(child));
    } else {
      el.appendChild(child);
    }
  }
  return el;
};

// ============================================================================
// State
// ============================================================================

const state = {
  currentPage: 'overview',
  connectionStatus: 'unconfigured', // 'connected' | 'unconnected' | 'error'
  schemas: [],
  tables: [],
  currentSchema: '',
  currentTable: '',
  tableMeta: null,
  rowsData: null,
  totalRows: 0,
  currentPage: 1,
  pageSize: 100,
  columns: [],
  searchTerm: '',
  filterColumn: '',
  filterValue: '',
  isLoading: false,
  error: null,
};

// ============================================================================
// API Client
// ============================================================================

const API_BASE = '/api';
const MAX_RETRIES = 3;

async function apiCall(endpoint, options = {}) {
  const url = `${API_BASE}${endpoint}`;
  const method = options.method || 'GET';

  const headers = new Headers({
    'Content-Type': 'application/json',
    'X-Request-ID': crypto.randomUUID ? crypto.randomUUID() : Date.now().toString(),
    ...options.headers,
  });

  if (options.body) {
    headers.set('Content-Type', 'application/json');
  }

  let lastError = null;
  for (let attempt = 0; attempt < MAX_RETRIES; attempt++) {
    try {
      const res = await fetch(url, {
        method,
        headers,
        body: options.body ? JSON.stringify(options.body) : undefined,
        signal: options.signal,
      });

      const data = await res.json();

      if (!res.ok) {
        throw new Error(data.error || `HTTP ${res.status}`);
      }

      return data;
    } catch (err) {
      lastError = err;
      if (attempt < MAX_RETRIES - 1) {
        await new Promise(r => setTimeout(r, 100 * Math.pow(2, attempt)));
      }
    }
  }

  throw lastError;
}

// ============================================================================
// Toast Notifications
// ============================================================================

function showToast(message, type = 'info', duration = 4000) {
  const container = document.getElementById('toastContainer');
  if (!container) return;

  const toast = createElement('div', {
    className: `toast ${type}`,
  }, [
    createElement('span', {}, [escapeHtml(message)]),
    createElement('button', {
      className: 'toast-close',
      onClick: () => toast.remove(),
    }, ['×']),
  ]);

  container.appendChild(toast);

  setTimeout(() => {
    if (toast.parentNode) {
      toast.style.opacity = '0';
      toast.style.transition = 'opacity 200ms';
      setTimeout(() => toast.remove(), 200);
    }
  }, duration);
}

function showSuccess(msg) { showToast(msg, 'success'); }
function showError(msg) { showToast(msg, 'error'); }
function showWarning(msg) { showToast(msg, 'warning'); }

// ============================================================================
// Navigation
// ============================================================================

function navigateTo(page) {
  state.currentPage = page;

  // Update nav
  document.querySelectorAll('.nav-item').forEach(item => {
    item.classList.toggle('active', item.dataset.page === page);
  });

  // Update header
  const titles = {
    overview: 'Overview',
    tables: 'Table Browser',
    query: 'Query Console',
  };
  document.getElementById('pageTitle').textContent = titles[page] || 'Overview';
  document.getElementById('breadcrumbPage').textContent = titles[page] || 'Overview';

  // Render page
  renderPage(page);

  // Close mobile sidebar if needed
  const sidebar = document.querySelector('.sidebar');
  if (window.innerWidth <= 768) {
    sidebar.style.display = 'none';
    setTimeout(() => { sidebar.style.display = ''; }, 10);
  }
}

// ============================================================================
// Connection Status
// ============================================================================

async function checkConnection() {
  try {
    const data = await apiCall('/healthz');
    state.connectionStatus = data.status;
    updateConnectionUI();
  } catch (err) {
    state.connectionStatus = 'error';
    updateConnectionUI();
  }
}

function updateConnectionUI() {
  const beacon = document.getElementById('statusBeacon');
  const value = document.getElementById('statusValue');

  beacon.className = 'status-beacon';

  if (state.connectionStatus === 'connected') {
    beacon.classList.add('connected');
    value.textContent = 'Postgres / Connected';
    value.style.color = 'var(--lime)';
  } else if (state.connectionStatus === 'unconfigured') {
    beacon.classList.add('unconnected');
    value.textContent = 'Not configured';
    value.style.color = 'var(--text-dim)';
  } else {
    beacon.classList.add('error');
    value.textContent = 'Unreachable';
    value.style.color = 'var(--red)';
  }
}

// ============================================================================
// Refresh
// ============================================================================

async function refreshCurrentPage() {
  const btn = document.getElementById('refreshBtn');
  btn.disabled = true;
  btn.style.opacity = '0.5';

  try {
    if (state.currentPage === 'overview') {
      await loadOverview();
    } else if (state.currentPage === 'tables') {
      await loadTables();
    }
  } catch (err) {
    showError(err.message || 'Refresh failed');
  }

  btn.disabled = false;
  btn.style.opacity = '1';
}

document.getElementById('refreshBtn').addEventListener('click', refreshCurrentPage);
document.getElementById('openQueryConsole').addEventListener('click', () => navigateTo('query'));

// Navigation items
document.querySelectorAll('.nav-item').forEach(item => {
  item.addEventListener('click', (e) => {
    e.preventDefault();
    navigateTo(item.dataset.page);
  });
});

// ============================================================================
// Page Rendering
// ============================================================================

function renderPage(page) {
  const content = document.getElementById('content');
  content.innerHTML = '';

  switch (page) {
    case 'overview':
      renderOverviewPage(content);
      break;
    case 'tables':
      renderTablesPage(content);
      break;
    case 'query':
      renderQueryConsole(content);
      break;
    default:
      renderOverviewPage(content);
  }
}

// ============================================================================
// Overview Page
// ============================================================================

async function loadOverview() {
  const content = document.getElementById('content');
  content.innerHTML = '';

  // Loading state
  if (!state.connectionStatus || state.connectionStatus === 'unconfigured') {
    renderOfflineState(content);
    return;
  }

  try {
    const data = await apiCall('/api/overview');

    renderHero(content);
    renderMetrics(content, data);
    renderTableCatalog(content, data);
    renderInfoNote(content);
  } catch (err) {
    renderErrorState(content, err.message || 'Failed to load overview');
  }
}

function renderOfflineState(container) {
  const offline = createElement('div', { className: 'offline-state' }, [
    createElement('svg', {
      className: 'offline-icon',
      viewBox: '0 0 24 24',
      fill: 'none',
      stroke: 'currentColor',
      strokeWidth: '1.5',
    }, [
      createElement('circle', { cx: '12', cy: '12', r: '10' }),
      createElement('line', { x1: '12', y1: '8', x2: '12', y2: '12' }),
      createElement('line', { x1: '12', y1: '16', x2: '12.01', y2: '16' }),
    ]),
    createElement('h2', { className: 'offline-title' }, ['Database Tidak Terhubung']),
    createElement('p', { className: 'offline-desc' }, [
      'NeonOps memerlukan koneksi PostgreSQL melalui ',
      createElement('code', {}, ['DATABASE_URL']),
      ' untuk berfungsi.',
    ]),
    createElement('div', { className: 'offline-config' }, [
      createElement('div', { className: 'offline-config-title' }, ['Konfigurasi']),
      createElement('p', { className: 'offline-config-desc' }, [
        'Tambahkan ',
        createElement('code', {}, ['DATABASE_URL=postgresql://user:pass@host/dbname?sslmode=require']),
        ' ke environment variable atau file .env.',
      ]),
    ]),
  ]);

  container.appendChild(offline);
}

function renderHero(container) {
  const hero = createElement('div', { className: 'hero' }, [
    createElement('h1', { className: 'hero-message' }, ['Know your data. Move with confidence.']),
    createElement('p', { className: 'hero-sub' }, ['Command center untuk data PostgreSQL di Neon.']),
  ]);
  container.appendChild(hero);
}

function renderMetrics(container, data) {
  const metrics = createElement('div', { className: 'metrics' }, [
    metricCard('Connection', 'Connected', 'lime', 'PostgreSQL via pgx'),
    metricCard('Schemas', String(data.schema_count || 0), 'cyan', 'Non-system schemas'),
    metricCard('Tables', String(data.table_count || 0), 'lime', 'Base tables'),
    metricCard('Estimated Rows', formatNumber(data.row_estimate || 0), 'amber', 'pg_stat_user_tables'),
  ]);
  container.appendChild(metrics);
}

function metricCard(label, value, colorClass, sub) {
  return createElement('div', { className: 'metric-card' }, [
    createElement('div', { className: 'metric-label' }, [label]),
    createElement('div', { className: `metric-value ${colorClass}` }, [value]),
    createElement('div', { className: 'metric-sub' }, [sub]),
  ]);
}

function formatNumber(n) {
  return n.toLocaleString('id-ID');
}

function renderTableCatalog(container, data) {
  if (!state.schemas.length) {
    state.schemas = [];
    loadSchemas().then(s => {
      state.schemas = s;
      renderTableCatalog(container, data);
    }).catch(() => {});
    return;
  }

  const activeSchema = state.schemas[0];
  state.currentSchema = activeSchema;

  let tablesPromise;
  try {
    tablesPromise = apiCall(`/api/tables?schema=${encodeURIComponent(activeSchema)}`);
  } catch (e) {
    tablesPromise = Promise.resolve({ tables: [] });
  }

  tablesPromise.then(tablesData => {
    state.tables = tablesData.tables || [];
    const grid = createElement('div', { className: 'section' }, [
      createElement('div', { className: 'section-header' }, [
        createElement('h3', { className: 'section-title' }, ['Tabel — ' + escapeHtml(activeSchema)]),
      ]),
      createElement('div', { className: 'section-body' }, [
        state.tables.length === 0
          ? createElement('div', { className: 'empty-state' }, [
              createElement('div', { className: 'empty-state-icon' },
                createElement('svg', { viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '1.5' },
                  createElement('rect', { x: '3', y: '3', width: '18', height: '18', rx: '2' })),
              ),
              createElement('h3', { className: 'empty-state-title' }, ['Tidak ada tabel']),
              createElement('p', { className: 'empty-state-desc' }, [
                'Schema ini tidak memiliki tabel.'
              ]),
            ])
          : createElement('div', { className: 'table-grid' }, state.tables.map(t => {
              const estimate = t.estimate_rows || 0;
              const size = t.size_bytes || 0;
              const tableCard = createElement('div', { className: 'table-card' });
              const nameDiv = createElement('div', { className: 'table-card-name' }, [escapeHtml(t.name)]);
              const metaDiv = createElement('div', { className: 'table-card-meta' });
              
              const rowsSpan = createElement('span', {});
              rowsSpan.appendChild(createElement('svg', { width: '12', height: '12', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '2' }, [createElement('rect', { x: '3', y: '3', width: '18', height: '18', rx: '2' })]));
              rowsSpan.appendChild(document.createTextNode(formatNumber(estimate) + ' rows'));
              metaDiv.appendChild(rowsSpan);
              
              const sizeSpan = createElement('span', {});
              sizeSpan.appendChild(createElement('svg', { width: '12', height: '12', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '2' }, [createElement('circle', { cx: '12', cy: '12', r: '10' })]));
              sizeSpan.appendChild(document.createTextNode(formatBytes(size)));
              metaDiv.appendChild(sizeSpan);
              
              tableCard.appendChild(nameDiv);
              tableCard.appendChild(metaDiv);
              
              const actionsDiv = createElement('div', { className: 'table-card-actions' });
              actionsDiv.appendChild(createElement('button', { className: 'btn', onClick: () => browseTable(t.name, activeSchema) }, ['Browse']));
              actionsDiv.appendChild(createElement('button', { className: 'btn', onClick: () => quickQuery(t.name, activeSchema) }, ['Query']));
              actionsDiv.appendChild(createElement('button', { className: 'btn', onClick: () => exportTable(t.name, activeSchema) }, ['Export CSV']));
              tableCard.appendChild(actionsDiv);
              
              return tableCard;
            })),
      ]),
    ]);
    container.appendChild(grid);
  }).catch(err => {
    renderErrorState(container, err.message || 'Failed to load tables');
  });
}

function renderInfoNote(container) {
  const note = createElement('div', {
    style: 'margin-top:16px; padding:12px; background:var(--bg-surface); border:1px solid var(--border); border-radius:var(--radius-sm); font-size:12px; color:var(--text-dim);',
  }, [
    createElement('span', {}, [
      createElement('svg', { width: '14', height: '14', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '2' },
        createElement('circle', { cx: '12', cy: '12', r: '10' }),
        createElement('line', { x1: '12', y1: '8', x2: '12', y2: '12' }),
        createElement('line', { x1: '12', y1: '16', x2: '12.01', y2: '16' }),
      ),
      ' Connection string hanya tersimpan di server. Tidak dikirim ke browser.',
    ]),
  ]);
  container.appendChild(note);
}

function renderErrorState(container, message) {
  container.innerHTML = `
    <div class="empty-state">
      <div class="empty-state-icon">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
          <circle cx="12" cy="12" r="10"/>
          <line x1="12" y1="8" x2="12" y2="12"/>
          <line x1="12" y1="16" x2="12.01" y2="16"/>
        </svg>
      </div>
      <h3 class="empty-state-title">Gagal memuat</h3>
      <p class="empty-state-desc">${escapeHtml(message)}</p>
    </div>
  `;
}

function formatBytes(bytes) {
  if (bytes === 0) return '0 B';
  const k = 1024;
  const sizes = ['B', 'KB', 'MB', 'GB'];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return parseFloat((bytes / Math.pow(k, i)).toFixed(1)) + ' ' + sizes[i];
}

// ============================================================================
// Tables Page
// ============================================================================

async function loadSchemas() {
  try {
    const data = await apiCall('/api/schemas');
    state.schemas = data.schemas || [];
    return state.schemas;
  } catch (err) {
    state.schemas = [];
    return [];
  }
}

async function loadTables(schema) {
  if (!schema) {
    const s = await loadSchemas();
    if (s.length === 0) return;
    schema = s[0];
  }
  state.currentSchema = schema;

  try {
    const data = await apiCall(`/api/tables?schema=${encodeURIComponent(schema)}`);
    state.tables = data.tables || [];
    return data.tables;
  } catch (err) {
    state.tables = [];
    throw err;
  }
}

async function browseTable(tableName, schema) {
  state.currentTable = tableName;
  state.tables = []; // Reset table list
  navigateTo('tables');
  renderTableBrowser(container, schema, tableName);
}

async function loadTableMeta(schema, table) {
  try {
    const data = await apiCall(`/api/table?schema=${encodeURIComponent(schema)}&table=${encodeURIComponent(table)}`);
    state.tableMeta = data;
    state.columns = data.columns || [];
    state.hasPK = data.has_primary_key || false;
    state.pkColumns = data.primary_key || [];
    return data;
  } catch (err) {
    state.tableMeta = null;
    state.columns = [];
    state.hasPK = false;
    state.pkColumns = [];
    throw err;
  }
}

async function loadRows(schema, table, page, search, filterCol, filterVal) {
  state.currentPage = page || 1;
  state.searchTerm = search || '';
  state.filterColumn = filterCol || '';
  state.filterValue = filterVal || '';

  try {
    const params = new URLSearchParams({
      schema: schema,
      table: table,
      page: String(state.currentPage),
      page_size: String(state.pageSize),
    });
    if (state.searchTerm) params.set('search', state.searchTerm);
    if (state.filterColumn && state.filterValue) {
      params.set('filter_column', state.filterColumn);
      params.set('filter_value', state.filterValue);
    }

    const data = await apiCall(`/api/rows?${params.toString()}`);
    state.rowsData = data.rows || [];
    state.totalRows = data.total || 0;
    state.columns = data.columns || [];
    return data;
  } catch (err) {
    state.rowsData = [];
    state.totalRows = 0;
    throw err;
  }
}

function renderTablesPage(container) {
  const schema = state.currentSchema || state.schemas[0];
  renderTableCatalog(container, { schema_count: 0, table_count: 0, row_estimate: 0, version: '' });
}

// ============================================================================
// Table Browser (detail view on tables page)
// ============================================================================

async function renderTableBrowser(container, schema, table) {
  const loading = createElement('div', { className: 'empty-state' }, [
    createElement('p', { className: 'empty-state-desc' }, ['Memuat tabel...']),
  ]);
  container.appendChild(loading);

  try {
    const [meta, rowsData] = await Promise.all([
      loadTableMeta(schema, table),
      loadRows(schema, table, state.currentPage, state.searchTerm, state.filterColumn, state.filterValue),
    ]);

    container.innerHTML = '';

    // Header
    const header = createElement('div', { className: 'browser-header' }, [
      createElement('div', { className: 'browser-title' }, [
        createElement('h2', {}, [escapeHtml(table)]),
        createElement('span', { className: 'browser-title-path' },
          escapeHtml(schema) + '.' + escapeHtml(table)),
      ]),
      createElement('div', { className: 'header-actions' }, [
        createElement('button', {
          className: 'btn',
          onClick: () => refreshTableBrowser(schema, table),
        }, [
          createElement('svg', { width: '14', height: '14', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '2' },
            createElement('polyline', { points: '23,4 23,15 17,15' }),
            createElement('path', { d: 'M20.49 15a9 9 0 1 1-2.12-9.94' }),
          ),
          'Refresh',
        ]),
        createElement('button', {
          className: 'btn',
          onClick: () => openRowEditor(schema, table, null),
        }, [
          createElement('svg', { width: '14', height: '14', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '2' },
            createElement('line', { x1: '12', y1: '5', x2: '12', y2: '19' }),
            createElement('line', { x1: '5', y1: '12', x2: '19', y2: '12' }),
          ),
          'New Row',
        ]),
        createElement('button', {
          className: 'btn',
          onClick: () => exportTable(table, schema),
        }, [
          createElement('svg', { width: '14', height: '14', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '2' },
            createElement('path', { d: 'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4' }),
            createElement('polyline', { points: '7,10 12,15 17,10' }),
            createElement('line', { x1: '12', y1: '15', x2: '12', y2: '3' }),
          ),
          'Export CSV',
        ]),
      ]),
    ]);
    container.appendChild(header);

    // Toolbar
    const toolbar = createElement('div', { className: 'browser-toolbar' }, [
      createElement('select', {
        className: 'schema-select',
        value: schema,
        onChange: (e) => {
          const newSchema = e.target.value;
          if (newSchema) {
            state.currentSchema = newSchema;
            loadSchemas().then(s => {
              state.schemas = s;
              if (state.schemas.includes(newSchema)) {
                renderTableBrowser(container, newSchema, table);
              }
            });
          }
        },
      }, state.schemas.map(s =>
        createElement('option', { value: s, textContent: s })
      )),
      createElement('input', {
        className: 'search-input',
        type: 'text',
        placeholder: 'Search across all columns...',
        value: state.searchTerm,
        onInput: (e) => {
          state.searchTerm = e.target.value;
          loadRows(schema, table, 1, state.searchTerm, state.filterColumn, state.filterValue)
            .then(() => renderTableBrowser(container, schema, table))
            .catch(err => showError(err.message));
        },
      }),
    ]);
    container.appendChild(toolbar);

    // Table info
    const hasPK = meta && meta.has_primary_key;
    const pkInfo = hasPK
      ? 'Primary Key: ' + meta.primary_key.join(', ')
      : 'Tanpa Primary Key';

    const info = createElement('div', { className: 'table-info' }, [
      createElement('span', { className: 'table-info-item' }, [
        'Schema: ',
        createElement('strong', {}, [escapeHtml(schema)]),
      ]),
      createElement('span', { className: 'table-info-item' }, [
        'Kolom: ',
        createElement('strong', {}, [String(meta.columns?.length || 0)]),
      ]),
      createElement('span', { className: 'table-info-item' }, [
        'PK: ',
        createElement('strong', { style: hasPK ? 'color:var(--lime)' : 'color:var(--red)' }, [pkInfo]),
      ]),
      createElement('span', { className: 'table-info-item' }, [
        'Estimasi rows: ',
        createElement('strong', {}, [formatNumber(meta.row_count || 0)]),
      ]),
    ]);
    container.appendChild(info);

    // Column chips
    if (meta && meta.columns) {
      const chips = createElement('div', { className: 'column-chips' }, meta.columns.map(col => {
        const isPK = meta.primary_key && meta.primary_key.includes(col.name);
        return createElement('span', {
          className: `column-chip${isPK ? ' pk' : ''}`,
        }, [
          createElement('span', {}, [escapeHtml(col.name)]),
          createElement('span', { className: 'type' }, [escapeHtml(col.data_type)]),
          isPK ? createElement('span', { className: 'field-badge pk' }, ['PK']) : null,
        ].filter(Boolean));
      }));
      container.appendChild(chips);
    }

    // Filter row
    const filterRow = createElement('div', { className: 'filter-row' }, [
      createElement('span', { className: 'filter-label' }, ['Filter by']),
      createElement('select', {
        className: 'filter-input',
        value: state.filterColumn,
        onChange: (e) => {
          state.filterColumn = e.target.value;
          state.filterValue = '';
          loadRows(schema, table, 1, state.searchTerm, state.filterColumn, '')
            .then(() => renderTableBrowser(container, schema, table))
            .catch(err => showError(err.message));
        },
      }, [
        createElement('option', { value: '', textContent: 'Pilih kolom' }),
        ...state.columns.map(c =>
          createElement('option', { value: c, textContent: c })
        ),
      ]),
      state.filterColumn && createElement('input', {
        className: 'filter-input',
        type: 'text',
        placeholder: 'Filter value',
        value: state.filterValue,
        onInput: (e) => {
          state.filterValue = e.target.value;
          loadRows(schema, table, state.currentPage, state.searchTerm, state.filterColumn, state.filterValue)
            .then(() => renderTableBrowser(container, schema, table))
            .catch(err => showError(err.message));
        },
      }),
    ]);
    container.appendChild(filterRow);

    // Data table
    const tableWrapper = createElement('div', { className: 'data-table-wrapper' }, [
      createElement('table', { className: 'data-table' }, [
        createElement('thead', {},
          createElement('tr', {},
            state.columns.map(col =>
              createElement('th', {},
                createElement('monospace', {}, [escapeHtml(col)]))
            )
          )
        ),
        createElement('tbody', {},
          state.rowsData.length === 0
            ? createElement('tr', {},
                createElement('td', {
                  colSpan: String(state.columns.length),
                  style: 'text-align:center; padding:30px; color:var(--text-dim);',
                }, ['Tabel kosong'])
              )
            : state.rowsData.map(row =>
                createElement('tr', {},
                  state.columns.map(col => {
                    const val = row[col];
                    const isNull = val === null || val === undefined;
                    return createElement('td', {
                      className: isNull ? '' : 'mono',
                    }, [
                      isNull
                        ? createElement('span', { className: 'null-value' }, ['NULL'])
                        : escapeHtml(String(val)),
                    ]);
                  })
                )
              )
        ),
      ]),
      createElement('div', { className: 'pagination' }, [
        createElement('div', { className: 'pagination-info' }, [
          'Total: ',
          createElement('strong', {}, [formatNumber(state.totalRows)]),
          ' rows | Halaman ',
          createElement('strong', {}, [String(state.currentPage)]),
        ]),
        createElement('div', { className: 'pagination-controls' }, [
          createElement('button', {
            className: 'page-btn',
            disabled: state.currentPage <= 1,
            onClick: () => {
              if (state.currentPage > 1) {
                loadRows(schema, table, state.currentPage - 1, state.searchTerm, state.filterColumn, state.filterValue)
                  .then(() => renderTableBrowser(container, schema, table))
                  .catch(err => showError(err.message));
              }
            },
          }, ['← Prev']),
          createElement('span', { style: 'padding:0 8px; color:var(--text-dim); font-size:12px;' },
            state.currentPage),
          createElement('button', {
            className: 'page-btn',
            disabled: state.currentPage * state.pageSize >= state.totalRows,
            onClick: () => {
              if (state.currentPage * state.pageSize < state.totalRows) {
                loadRows(schema, table, state.currentPage + 1, state.searchTerm, state.filterColumn, state.filterValue)
                  .then(() => renderTableBrowser(container, schema, table))
                  .catch(err => showError(err.message));
              }
            },
          }, ['Next →']),
        ]),
      ]),
    ]);
    container.appendChild(tableWrapper);

  } catch (err) {
    container.innerHTML = '';
    renderErrorState(container, err.message || 'Gagal memuat tabel');
  }
}

function refreshTableBrowser(schema, table) {
  renderTableBrowser(document.getElementById('content'), schema, table);
}

// ============================================================================
// Row Editor Modal
// ============================================================================

let editorMode = 'insert'; // 'insert' | 'update'
let editorSchema = '';
let editorTable = '';
let editorRowData = null;

async function openRowEditor(schema, table, rowData) {
  editorMode = rowData ? 'update' : 'insert';
  editorSchema = schema;
  editorTable = table;
  editorRowData = rowData;

  const modal = document.getElementById('rowEditorModal');
  const title = document.getElementById('rowEditorTitle');
  const body = document.getElementById('rowEditorBody');

  title.textContent = editorMode === 'update' ? 'Edit Baris' : 'Tambah Baris';

  // Load column metadata
  let meta;
  try {
    meta = await apiCall(`/api/table?schema=${encodeURIComponent(schema)}&table=${encodeURIComponent(table)}`);
  } catch (err) {
    showError('Gagal memuat metadata kolom');
    return;
  }

  const columns = meta.columns || [];
  const pk = meta.primary_key || [];
  const hasPK = meta.has_primary_key;

  let html = '';

  if (editorMode === 'update' && !hasPK) {
    html += `<div class="empty-state" style="padding:20px;">
      <p style="color:var(--red);">Tabel tidak memiliki primary key. Update tidak dapat dilakukan.</p>
    </div>`;
  } else if (editorMode === 'insert' && !hasPK) {
    html += `<div class="empty-state" style="padding:20px;">
      <p style="color:var(--red);">Tabel tanpa primary key tidak didukung untuk insert pada MVP ini.</p>
    </div>`;
  } else {
    for (const col of columns) {
      const isPK = pk.includes(col.name);
      const isNullable = col.is_nullable;
      const defaultValue = col.default || '';
      let value = '';

      if (editorMode === 'update' && editorRowData) {
        value = editorRowData[col.name];
        if (value === null || value === undefined) {
          value = '';
        }
      }

      const disabled = (editorMode === 'update' && isPK);
      const required = !isNullable && !defaultValue;

      html += `
        <div class="field-card${isPK ? ' is-pk' : ''}">
          <div class="field-card-header">
            <div class="field-name">${escapeHtml(col.name)}${isPK ? ' <span class="field-badge pk">PK</span>' : ''}</div>
            <div class="field-type">${escapeHtml(col.data_type)}</div>
          </div>
          <div class="field-meta">
            ${isPK ? '<span class="field-badge pk">Primary Key</span>' : ''}
            ${isNullable ? '<span class="field-badge nullable">Nullable</span>' : '<span class="field-badge required">Required</span>'}
            ${defaultValue ? `<span style="color:var(--text-muted);">Default: ${escapeHtml(defaultValue)}</span>` : ''}
          </div>
          <div class="form-group">
            <label class="form-label">
              ${escapeHtml(col.name)}
              ${isPK ? ' <span class="form-label-hint">(tidak dapat diubah)</span>' : ''}
              ${required && !isPK ? ' <span class="form-label-hint">wajib diisi</span>' : ''}
            </label>
            <input
              type="text"
              class="form-input mono"
              id="field_${escapeHtmlAttr(col.name)}"
              value="${escapeHtmlAttr(value)}"
              ${disabled ? 'disabled' : ''}
              placeholder="${isNullable ? 'NULL (kosongkan untuk null)' : ''}"
              autocomplete="off"
            />
            ${isNullable ? '<div class="form-hint">Biarkan kosong untuk nilainya NULL</div>' : ''}
            ${defaultValue && !disabled ? '<div class="form-hint">Default database: ' + escapeHtml(defaultValue) + '</div>' : ''}
          </div>
        </div>
      `;
    }
  }

  body.innerHTML = html;

  const saveBtn = document.getElementById('rowEditorSave');
  saveBtn.textContent = editorMode === 'update' ? 'Update' : 'Simpan';
  saveBtn.onclick = () => saveRowEditor();

  modal.style.display = 'flex';
}

function closeRowEditor() {
  document.getElementById('rowEditorModal').style.display = 'none';
  editorMode = 'insert';
  editorRowData = null;
}

async function saveRowEditor() {
  const schema = editorSchema;
  const table = editorTable;

  if (editorMode === 'update' && !state.hasPK) {
    showError('Tabel tidak memiliki primary key');
    return;
  }

  // Collect form values
  const formData = {};
  const inputs = document.querySelectorAll('#rowEditorBody .form-input');
  inputs.forEach(input => {
    const colName = input.id.replace('field_', '');
    const val = input.value;
    if (val === '' && input.hasAttribute('placeholder') && input.placeholder.includes('NULL')) {
      formData[colName] = null;
    } else {
      formData[colName] = val;
    }
  });

  try {
    let endpoint = `/api/rows?schema=${encodeURIComponent(schema)}&table=${encodeURIComponent(table)}`;
    let method = editorMode === 'update' ? 'PUT' : 'POST';

    const result = await apiCall(endpoint, {
      method,
      body: formData,
    });

    showSuccess(
      editorMode === 'update' ? 'Baris berhasil diperbarui' : 'Baris berhasil ditambahkan'
    );

    closeRowEditor();
    refreshCurrentPage();

  } catch (err) {
    showError(err.message || 'Gagal menyimpan baris');
  }
}

// ============================================================================
// Delete Confirmation
// ============================================================================

let deleteTarget = null;

function openDeleteConfirm(schema, table, rowData) {
  deleteTarget = { schema, table, rowData };

  const desc = document.getElementById('deleteConfirmDesc');
  const pkCols = state.pkColumns || [];

  let pkInfo = '';
  for (const pk of pkCols) {
    pkInfo += `${pk}: ${escapeHtml(String(rowData[pk] ?? 'NULL'))}\n`;
  }

  desc.textContent = `Anda akan menghapus baris dengan ${pkInfo}`;

  document.getElementById('deleteConfirmModal').style.display = 'flex';
}

function closeDeleteConfirm() {
  document.getElementById('deleteConfirmModal').style.display = 'none';
  deleteTarget = null;
}

document.getElementById('deleteConfirmBtn').addEventListener('click', async () => {
  if (!deleteTarget) return;

  const { schema, table, rowData } = deleteTarget;

  try {
    const endpoint = `/api/rows?schema=${encodeURIComponent(schema)}&table=${encodeURIComponent(table)}`;
    await apiCall(endpoint, {
      method: 'DELETE',
      body: rowData,
    });

    showSuccess('Baris berhasil dihapus');
    closeDeleteConfirm();
    refreshCurrentPage();

  } catch (err) {
    showError(err.message || 'Gagal menghapus baris');
  }
});

// ============================================================================
// Query Console
// ============================================================================

function renderQueryConsole(container) {
  const consoleDiv = createElement('div', { className: 'query-console' }, [
    // Editor
    createElement('div', { className: 'query-editor-wrapper' }, [
      createElement('div', { className: 'query-editor-header' }, [
        createElement('span', { className: 'query-editor-title' }, ['SQL Editor']),
        createElement('div', { className: 'query-editor-actions' }, [
          createElement('button', {
            className: 'btn',
            onClick: runQuery,
          }, [
            createElement('svg', { width: '14', height: '14', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '2' },
              createElement('polygon', { points: '5,3 19,12 5,21 5,3' }),
            ),
            'Run',
          ]),
          createElement('button', {
            className: 'btn',
            onClick: clearQuery,
          }, [
            createElement('svg', { width: '14', height: '14', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: '2' },
              createElement('line', { x1: '18', y1: '6', x2: '6', y2: '18' }),
              createElement('line', { x1: '6', y1: '6', x2: '18', y2: '18' }),
            ),
            'Clear',
          ]),
        ]),
      ]),
      createElement('textarea', {
        className: 'query-textarea',
        id: 'queryEditor',
        placeholder: '-- Masukkan query SELECT, WITH, atau EXPLAIN',
        spellcheck: false,
      }, [
        createElement('text', {}, [
          '-- Contoh: lihat tabel di schema pubblica\n',
          "SELECT table_schema, table_name, column_count\n",
          "FROM information_schema.tables\n",
          "WHERE table_schema = 'public'\n",
          "ORDER BY table_name;\n",
        ]),
      ]),
      createElement('div', { className: 'query-status' }, [
        createElement('div', { className: 'query-status-indicator ready' }, []),
        createElement('span', { className: 'query-status-text', id: 'queryStatusText' }, ['Ready']),
      ]),
    ]),
    // Hint
    createElement('div', { className: 'query-hint' }, [
      'Query hanya boleh SELECT, WITH, atau EXPLAIN. Dibatasi 10.000 karakter dan 10.000 baris hasil.',
    ]),
    // Results
    createElement('div', { className: 'query-results' }, [
      createElement('div', { className: 'query-results-header' }, [
        createElement('span', { className: 'query-results-title' }, ['Hasil Query']),
        createElement('span', { className: 'query-results-count', id: 'queryResultCount' }, ['0 rows']),
      ]),
      createElement('div', { className: 'query-results-body', id: 'queryResultsBody' }, [
        createElement('div', { className: 'query-results-empty' }, ['Jalankan query untuk melihat hasil.']),
      ]),
    ]),
  ]);

  container.appendChild(consoleDiv);

  // Keyboard shortcut
  const editor = document.getElementById('queryEditor');
  editor.addEventListener('keydown', (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
      e.preventDefault();
      runQuery();
    }
  });
}

async function runQuery() {
  const editor = document.getElementById('queryEditor');
  const statusText = document.getElementById('queryStatusText');
  const statusIndicator = document.querySelector('.query-status-indicator');
  const resultsBody = document.getElementById('queryResultsBody');
  const resultCount = document.getElementById('queryResultCount');

  const query = editor.value.trim();
  if (!query) {
    showWarning('Query kosong');
    return;
  }

  // Set running state
  statusText.textContent = 'Running...';
  statusIndicator.className = 'query-status-indicator running';

  try {
    const data = await apiCall('/api/query', {
      method: 'POST',
      body: { query },
    });

    statusText.textContent = `Complete — ${data.row_count} rows`;
    statusIndicator.className = 'query-status-indicator complete';
    resultCount.textContent = `${data.row_count} rows`;

    if (data.rows && data.rows.length > 0) {
      resultsBody.innerHTML = '';

      const table = createElement('table', { className: 'query-results-table' }, [
        createElement('thead', {},
          createElement('tr', {},
            data.columns.map(col =>
              createElement('th', {},
                createElement('monospace', {}, [escapeHtml(col)]))
            )
          )
        ),
        createElement('tbody', {},
          data.rows.map(row =>
            createElement('tr', {},
              data.columns.map(col => {
                const val = row[col];
                const isNull = val === null || val === undefined;
                return createElement('td', {
                  className: isNull ? '' : 'mono',
                }, [
                  isNull
                    ? createElement('span', { className: 'null-value' }, ['NULL'])
                    : escapeHtml(String(val)),
                ]);
              })
            )
          )
        ),
      ]);

      resultsBody.appendChild(table);
    } else {
      resultsBody.innerHTML = `
        <div class="query-results-empty">
          0 rows — query berhasil dieksekusi.
        </div>
      `;
    }

    showSuccess(`Query selesai — ${data.row_count} baris`);

  } catch (err) {
    statusText.textContent = `Error: ${err.message}`;
    statusIndicator.className = 'query-status-indicator error';
    resultCount.textContent = 'Error';

    resultsBody.innerHTML = `
      <div class="query-results-empty" style="color:var(--red);">
        <strong>Error:</strong> ${escapeHtml(err.message)}
      </div>
    `;

    showError(err.message || 'Query gagal');
  }
}

function clearQuery() {
  const editor = document.getElementById('queryEditor');
  editor.value = '';
  editor.focus();

  const statusText = document.getElementById('queryStatusText');
  const statusIndicator = document.querySelector('.query-status-indicator');
  const resultsBody = document.getElementById('queryResultsBody');
  const resultCount = document.getElementById('queryResultCount');

  statusText.textContent = 'Ready';
  statusIndicator.className = 'query-status-indicator ready';
  resultCount.textContent = '0 rows';
  resultsBody.innerHTML = `
    <div class="query-results-empty">Jalankan query untuk melihat hasil.</div>
  `;
}

// ============================================================================
// CSV Export
// ============================================================================

async function exportTable(table, schema) {
  try {
    // Redirect to export endpoint which streams CSV
    const params = new URLSearchParams({
      schema: schema,
      table: table,
      format: 'csv',
      page_size: '10000',
    });
    if (state.searchTerm) params.set('search', state.searchTerm);

    window.location.href = `/api/export?${params.toString()}`;
  } catch (err) {
    showError(err.message || 'Gagal mengekspor');
  }
}

// ============================================================================
// Quick Query (from table card)
// ============================================================================

function quickQuery(table, schema) {
  navigateTo('query');
  const editor = document.getElementById('queryEditor');
  if (editor) {
    editor.value = `SELECT * FROM ${escapeHtml(quoteIdentifier(schema))}.${escapeHtml(quoteIdentifier(table))} LIMIT 100;`;
    editor.focus();
  }
}

function quoteIdentifier(s) {
  return '"' + s.replace(/"/g, '""') + '"';
}

// ============================================================================
// Init
// ============================================================================

async function init() {
  // Set initial page
  navigateTo('overview');

  // Check connection
  await checkConnection();

  // Load overview
  try {
    await loadOverview();
  } catch (err) {
    // Already handled in loadOverview
  }

  // Periodic health check
  setInterval(checkConnection, 30000);
}

// Handle click on row (for delete action)
document.addEventListener('click', (e) => {
  // Future: handle row delete buttons if we add them
});

// Start
document.addEventListener('DOMContentLoaded', init);
if (document.readyState === 'complete' || document.readyState === 'interactive') {
  init();
}
