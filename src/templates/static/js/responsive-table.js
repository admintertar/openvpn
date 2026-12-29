const tableLayout =
  "<'responsive-table-toolbar'<'responsive-table-search'f><'responsive-table-tools toolbar'><'responsive-table-actions'B>>" +
  "<'responsive-table-grid'<'col-12'tr>>" +
  "<'responsive-table-footer'<'responsive-table-length'l><'responsive-table-info'i><'responsive-table-paging'p>>";

/**
 * 负责统一 DataTables 搜索、工具栏、分页和移动端卡片字段标签。
 * 具体列、数据源和业务操作继续由各列表配置提供。
 */
export class ResponsiveTable {
  /**
   * 初始化单实例列表，并在每次绘制后同步卡片所需的列标签。
   * @param {string} selector DataTables 表格的选择器。
   * @param {object} options 当前列表的业务配置。
   * @returns {DataTables.Api} 已初始化的 DataTables 实例。
   */
  static mount(selector, options) {
    const drawCallback = options.drawCallback;

    return $(selector).DataTable({
      colReorder: true,
      language: {
        url: '/static/zh.json',
        loadingRecords: '数据加载中...',
      },
      // 未配置按钮的列表不显示 Buttons 插件默认的 Copy/CSV/Print。
      buttons: [],
      ...options,
      dom: tableLayout,
      responsive: false,
      columnDefs: [{ className: 'dt-center', targets: '_all' }, ...(options.columnDefs ?? [])],
      drawCallback(settings) {
        ResponsiveTable.labelCells(this.api());
        drawCallback?.call(this, settings);
      },
    });
  }

  /**
   * 用实际列标题标记单元格，并指出移动卡片的主标题列。
   * @param {DataTables.Api} table 当前列表实例。
   */
  static labelCells(table) {
    let primaryColumn = null;

    table.columns().every(function (index) {
      if (primaryColumn === null && this.visible()) {
        primaryColumn = index;
      }
    });

    table.columns().every(function (index) {
      const label = this.header().textContent.trim();
      this.nodes().each((cell) => {
        cell.dataset.label = label;
        if (label === '操作') {
          cell.dataset.cardActions = 'true';
        } else {
          delete cell.dataset.cardActions;
        }

        if (index === primaryColumn) {
          cell.dataset.cardPrimary = 'true';
        } else {
          delete cell.dataset.cardPrimary;
        }
      });
    });
  }
}
