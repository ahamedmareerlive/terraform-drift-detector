// State variables
let reportsHistory = [];
let activeReportIndex = -1;
let currentFilter = 'all';
let searchQuery = '';

// DOM Elements
const btnRunScan = document.getElementById('btn-run-scan');
const scanSpinner = document.getElementById('scan-spinner');
const scanIcon = document.getElementById('scan-icon');
const btnText = document.getElementById('btn-text');

const metricTotal = document.getElementById('metric-total');
const metricSyncPct = document.getElementById('metric-sync-pct');
const metricDrifted = document.getElementById('metric-drifted');
const metricDeleted = document.getElementById('metric-deleted');
const metricUnmanaged = document.getElementById('metric-unmanaged');

const cardDrifted = document.getElementById('card-drifted');
const cardDeleted = document.getElementById('card-deleted');
const cardUnmanaged = document.getElementById('card-unmanaged');

const cfgState = document.getElementById('cfg-state');
const cfgProvider = document.getElementById('cfg-provider');
const cfgMockContainer = document.getElementById('cfg-mock-container');
const cfgMock = document.getElementById('cfg-mock');

const timelineContainer = document.getElementById('timeline-container');
const historySection = document.querySelector('.history-timeline-section');

const tableSearch = document.getElementById('table-search');
const filterButtons = document.querySelectorAll('.filter-btn');
const tableBody = document.getElementById('resource-table-body');
const tableTotalCount = document.getElementById('table-total-count');

const inspectorOverlay = document.getElementById('inspector-overlay');
const inspectorDrawer = document.getElementById('inspector-drawer');
const btnCloseDrawer = document.getElementById('btn-close-drawer');
const drawerResType = document.getElementById('drawer-res-type');
const drawerResName = document.getElementById('drawer-res-name');
const drawerResId = document.getElementById('drawer-res-id');
const drawerResStatus = document.getElementById('drawer-res-status');
const diffListContainer = document.getElementById('diff-list-container');
const drawerDiffSection = document.getElementById('drawer-diff-section');

const toast = document.getElementById('notification-toast');
const toastMessage = document.getElementById('toast-message');

// Initialize Dashboard
document.addEventListener('DOMContentLoaded', () => {
    fetchConfig();
    fetchScans(true);
    setupEventListeners();
});

// Setup Events
function setupEventListeners() {
    btnRunScan.addEventListener('click', runScan);
    tableSearch.addEventListener('input', (e) => {
        searchQuery = e.target.value.toLowerCase();
        renderResourcesTable();
    });

    filterButtons.forEach(btn => {
        btn.addEventListener('click', () => {
            filterButtons.forEach(b => b.classList.remove('active'));
            btn.classList.add('active');
            currentFilter = btn.dataset.filter;
            renderResourcesTable();
        });
    });

    // Close Drawer
    btnCloseDrawer.addEventListener('click', closeInspector);
    inspectorOverlay.addEventListener('click', closeInspector);
    
    // ESC key closes drawer
    window.addEventListener('keydown', (e) => {
        if (e.key === 'Escape') closeInspector();
    });
}

// Fetch Active Configuration
async function fetchConfig() {
    try {
        const response = await fetch('/api/config');
        const config = await response.json();
        
        cfgState.textContent = config.state_uri;
        cfgState.title = config.state_uri;
        cfgProvider.textContent = config.provider;

        if (config.provider === 'mock') {
            cfgMockContainer.style.display = 'flex';
            cfgMock.textContent = config.mock_cloud;
            cfgMock.title = config.mock_cloud;
        } else {
            cfgMockContainer.style.display = 'none';
        }
    } catch (err) {
        console.error('Failed to fetch configuration', err);
    }
}

// Fetch Scan Reports
async function fetchScans(selectLatest = false) {
    try {
        const response = await fetch('/api/scans');
        const scans = await response.json();
        
        reportsHistory = scans;
        
        if (reportsHistory.length > 0) {
            historySection.style.display = 'block';
            renderTimeline();
            
            if (selectLatest || activeReportIndex === -1) {
                activeReportIndex = reportsHistory.length - 1;
            }
            
            renderActiveReport();
        } else {
            historySection.style.display = 'none';
        }
    } catch (err) {
        console.error('Failed to fetch scans', err);
    }
}

// Trigger Live Scan
async function runScan() {
    setScanningState(true);
    try {
        const response = await fetch('/api/scans/run', { method: 'POST' });
        if (!response.ok) {
            throw new Error('Scan execution failed');
        }
        
        const report = await response.json();
        showToast('Drift scan completed successfully!');
        
        // Reload scans and select the newest one
        await fetchScans(true);
    } catch (err) {
        console.error(err);
        showToast('Error: Failed to run drift scan');
    } finally {
        setScanningState(false);
    }
}

// Toggle Scanning Button UI state
function setScanningState(isScanning) {
    if (isScanning) {
        btnRunScan.disabled = true;
        scanSpinner.style.display = 'inline-block';
        scanIcon.style.display = 'none';
        btnText.textContent = 'Scanning...';
    } else {
        btnRunScan.disabled = false;
        scanSpinner.style.display = 'none';
        scanIcon.style.display = 'inline-block';
        btnText.textContent = 'Run Scan';
    }
}

// Render Timeline dots
function renderTimeline() {
    timelineContainer.innerHTML = '';
    
    reportsHistory.forEach((report, index) => {
        const dot = document.createElement('div');
        dot.className = `timeline-dot`;
        
        // Color dot by report status
        if (report.deleted_count > 0) {
            dot.classList.add('deleted');
        } else if (report.drifted_count > 0) {
            dot.classList.add('drifted');
        } else {
            dot.classList.add('in-sync');
        }
        
        if (index === activeReportIndex) {
            dot.classList.add('active');
        }
        
        const date = new Date(report.timestamp);
        dot.title = `Scan: ${date.toLocaleTimeString()} (${report.in_sync_percentage.toFixed(0)}% In-Sync)`;
        
        dot.addEventListener('click', () => {
            activeReportIndex = index;
            document.querySelectorAll('.timeline-dot').forEach(d => d.classList.remove('active'));
            dot.classList.add('active');
            renderActiveReport();
        });
        
        timelineContainer.appendChild(dot);
    });
    
    // Scroll timeline to rightmost (latest)
    timelineContainer.scrollLeft = timelineContainer.scrollWidth;
}

// Render Active Report data
function renderActiveReport() {
    const report = reportsHistory[activeReportIndex];
    if (!report) return;

    // Render Metrics
    metricTotal.textContent = report.total_resources;
    metricSyncPct.textContent = `${report.in_sync_percentage.toFixed(1)}%`;
    metricDrifted.textContent = report.drifted_count;
    metricDeleted.textContent = report.deleted_count;
    metricUnmanaged.textContent = report.unmanaged_count;

    // Pulse cards with warnings if numbers are non-zero
    if (report.drifted_count > 0) {
        cardDrifted.classList.add('warning-pulse');
    } else {
        cardDrifted.classList.remove('warning-pulse');
    }

    if (report.deleted_count > 0) {
        cardDeleted.classList.add('danger-pulse');
    } else {
        cardDeleted.classList.remove('danger-pulse');
    }

    if (report.unmanaged_count > 0) {
        cardUnmanaged.classList.add('info-pulse');
    } else {
        cardUnmanaged.classList.remove('info-pulse');
    }

    renderResourcesTable();
}

// Render Resources Table
function renderResourcesTable() {
    const report = reportsHistory[activeReportIndex];
    if (!report) return;

    tableBody.innerHTML = '';
    
    // Filter and search logic
    const filteredResources = report.resources.filter(res => {
        const matchesFilter = currentFilter === 'all' || res.status === currentFilter;
        const matchesSearch = res.name.toLowerCase().includes(searchQuery) ||
                              res.id.toLowerCase().includes(searchQuery) ||
                              res.type.toLowerCase().includes(searchQuery);
        return matchesFilter && matchesSearch;
    });

    tableTotalCount.textContent = `${filteredResources.length} of ${report.resources.length} Tracked`;

    if (filteredResources.length === 0) {
        tableBody.innerHTML = `
            <tr>
                <td colspan="6" class="table-empty">No resources matched the selected filter/search.</td>
            </tr>
        `;
        return;
    }

    filteredResources.forEach(res => {
        const row = document.createElement('tr');
        
        const statusClass = res.status.toLowerCase().replace('_', '-');
        const statusLabel = res.status === 'IN_SYNC' ? 'In Sync' : res.status;
        
        const timestampStr = new Date(report.timestamp).toLocaleTimeString();

        row.innerHTML = `
            <td>
                <span class="res-title">${res.name}</span>
                <span class="res-type">${res.type}</span>
            </td>
            <td class="res-id" title="${res.id}">${truncateString(res.id, 24)}</td>
            <td><span class="res-provider">${res.provider}</span></td>
            <td><span class="status-badge ${statusClass}">${statusLabel}</span></td>
            <td>${timestampStr}</td>
            <td>
                <button class="btn-inspect" data-id="${res.id}">Inspect</button>
            </td>
        `;

        // Attach action listener
        row.querySelector('.btn-inspect').addEventListener('click', () => {
            openInspector(res);
        });

        tableBody.appendChild(row);
    });
}

// Open Inspector Drawer
function openInspector(resource) {
    drawerResType.textContent = resource.type;
    drawerResName.textContent = resource.name;
    drawerResId.textContent = resource.id;
    
    // Status Badge
    const statusClass = resource.status.toLowerCase().replace('_', '-');
    const statusLabel = resource.status === 'IN_SYNC' ? 'In Sync' : resource.status;
    drawerResStatus.innerHTML = `<span class="status-badge ${statusClass}">${statusLabel}</span>`;

    // Clear and build diffs
    diffListContainer.innerHTML = '';
    
    if (resource.status === 'DELETED') {
        drawerDiffSection.style.display = 'block';
        diffListContainer.innerHTML = `
            <div class="diff-card">
                <div class="diff-path">Resource Existence</div>
                <div class="diff-split">
                    <div class="diff-val-box expected">
                        <span class="diff-val-title">Expected in State</span>
                        <div class="diff-val-value">Active / Configured</div>
                    </div>
                    <div class="diff-val-box actual">
                        <span class="diff-val-title">Actual in Cloud</span>
                        <div class="diff-val-value">Not Found (Deleted/Terminated)</div>
                    </div>
                </div>
            </div>
        `;
    } else if (resource.status === 'UNMANAGED') {
        drawerDiffSection.style.display = 'block';
        diffListContainer.innerHTML = `
            <div class="diff-card">
                <div class="diff-path">Resource Management</div>
                <div class="diff-split">
                    <div class="diff-val-box expected">
                        <span class="diff-val-title">Expected in State</span>
                        <div class="diff-val-value">Not Found (Unmanaged)</div>
                    </div>
                    <div class="diff-val-box actual">
                        <span class="diff-val-title">Actual in Cloud</span>
                        <div class="diff-val-value">Active / Configured manually</div>
                    </div>
                </div>
            </div>
        `;
    } else if (resource.status === 'DRIFTED' && resource.differences) {
        drawerDiffSection.style.display = 'block';
        
        resource.differences.forEach(diff => {
            const card = document.createElement('div');
            card.className = 'diff-card';
            
            const expectedStr = formatValue(diff.expected);
            const actualStr = formatValue(diff.actual);
            
            card.innerHTML = `
                <div class="diff-path">${diff.path}</div>
                <div class="diff-split">
                    <div class="diff-val-box expected">
                        <span class="diff-val-title">Expected State</span>
                        <div class="diff-val-value">${expectedStr}</div>
                    </div>
                    <div class="diff-val-box actual">
                        <span class="diff-val-title">Actual Cloud</span>
                        <div class="diff-val-value">${actualStr}</div>
                    </div>
                </div>
            `;
            diffListContainer.appendChild(card);
        });
    } else {
        // In Sync
        drawerDiffSection.style.display = 'none';
    }

    inspectorOverlay.classList.add('open');
    inspectorDrawer.classList.add('open');
}

// Close Inspector Drawer
function closeInspector() {
    inspectorOverlay.classList.remove('open');
    inspectorDrawer.classList.remove('open');
}

// Toast notification helper
function showToast(message) {
    toastMessage.textContent = message;
    toast.classList.add('show');
    
    setTimeout(() => {
        toast.classList.remove('show');
    }, 3000);
}

// Formatting helpers
function truncateString(str, num) {
    if (str.length <= num) return str;
    return str.slice(0, num) + '...';
}

function formatValue(val) {
    if (val === null) return 'null';
    if (typeof val === 'object') {
        return JSON.stringify(val, null, 2);
    }
    return String(val);
}
