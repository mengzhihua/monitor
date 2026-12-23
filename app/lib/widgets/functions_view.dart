import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';

import '../api/client.dart';
import '../api/models.dart';

/// Live Functions tables (`/api/v1/functions` + `/function`), matching the
/// embedded Vue panel: pick a function, filter rows, tap numeric columns to sort.
class FunctionsView extends StatefulWidget {
  const FunctionsView({
    super.key,
    required this.client,
    this.node,
    this.active = true,
    this.memoryBytes,
  });

  final ApiClient client;
  final String? node;
  final bool active;
  final int? memoryBytes;

  @override
  State<FunctionsView> createState() => _FunctionsViewState();
}

class _FunctionsViewState extends State<FunctionsView> {
  List<FunctionInfo> _fns = const [];
  String _selected = '';
  String _sort = 'cpu';
  String _filter = '';
  FunctionResult? _result;
  String? _error;
  bool _loading = true;
  bool _paused = false;
  bool get _processes => _selected == 'processes';
  static const _processOrder = {
    'cpu': 'CPU ↓',
    'rss': '内存 ↓',
    'threads': '线程数 ↓',
    'pid': 'PID ↑',
  };
  Timer? _timer;
  Timer? _filterTimer;
  Future<void>? _pending;
  int _generation = 0;
  DateTime? _catalogLoadedAt;

  @override
  void initState() {
    super.initState();
    if (widget.active) _load();
  }

  void _stop() {
    ++_generation;
    _timer?.cancel();
    _filterTimer?.cancel();
    _pending = null;
  }

  @override
  void didUpdateWidget(covariant FunctionsView oldWidget) {
    super.didUpdateWidget(oldWidget);
    final sourceChanged =
        oldWidget.client != widget.client || oldWidget.node != widget.node;
    if (!sourceChanged && oldWidget.active == widget.active) return;
    _stop();
    _catalogLoadedAt = null;
    if (sourceChanged) {
      _fns = const [];
      _selected = '';
      _sort = 'cpu';
      _filter = '';
      _paused = false;
      _result = null;
      _error = null;
      _loading = true;
    }
    if (widget.active) _load();
  }

  @override
  void dispose() {
    _stop();
    super.dispose();
  }

  bool get _serverSorted => const {
    'processes',
    'services',
    'network-connections',
    'windows-services',
  }.contains(_selected);
  bool get _serverFiltered =>
      _selected == 'logs' || _selected == 'windows-services';

  Future<void> _load() {
    if (!mounted || !widget.active || _paused) return Future.value();
    if (_pending != null) return _pending!;
    _timer?.cancel();
    _filterTimer?.cancel();
    final generation = ++_generation;
    return _pending = _fetch(generation).whenComplete(() {
      if (!mounted || generation != _generation || !widget.active) return;
      _pending = null;
      _timer = Timer(const Duration(seconds: 2), _load);
    });
  }

  Future<void> _fetch(int generation) async {
    try {
      if (_fns.isEmpty ||
          _catalogLoadedAt == null ||
          DateTime.now().difference(_catalogLoadedAt!) >=
              const Duration(seconds: 30)) {
        final list = await widget.client.functions(node: widget.node);
        if (!mounted || generation != _generation) return;
        setState(() {
          _fns = list;
          _catalogLoadedAt = DateTime.now();
          if (!list.any((function) => function.name == _selected)) {
            _selected = list.isEmpty ? '' : list.first.name;
            _sort = 'cpu';
            _filter = '';
            _result = null;
          }
        });
      }
      if (_selected.isEmpty) {
        setState(() {
          _loading = false;
          _error = null;
        });
        return;
      }
      final selected = _selected;
      final args = <String, String>{
        if (_serverSorted && _sort.isNotEmpty) 'sort': _sort,
        if (_serverFiltered && _filter.trim().isNotEmpty)
          'query': _filter.trim(),
      };
      final result = await widget.client.function(
        selected,
        node: widget.node,
        args: args,
      );
      if (!mounted || generation != _generation) return;
      setState(() {
        _result = result;
        _error = null;
        _loading = false;
      });
    } catch (e) {
      if (!mounted || generation != _generation) return;
      setState(() {
        _error = e.toString();
        _loading = false;
      });
    }
  }

  void _queryChanged({bool debounce = false}) {
    _stop();
    setState(() {
      _result = null;
      _loading = true;
      _error = null;
    });
    if (!widget.active) return;
    if (debounce) {
      _filterTimer = Timer(const Duration(milliseconds: 300), _load);
    } else {
      _load();
    }
  }

  void _togglePause() {
    _stop();
    setState(() => _paused = !_paused);
    if (!_paused) _load();
  }

  void _sortBy(String column) {
    if (_sort == column) return;
    setState(() => _sort = column);
    if (_paused || !_serverSorted) return;
    if (_processes) {
      // Keep the last snapshot visible while fetching the server's top rows.
      _stop();
      _load();
    } else {
      _queryChanged();
    }
  }

  List<Map<String, dynamic>> _rows() {
    final table = _result?.table;
    if (table == null) return const [];
    var list = table.rows;
    final q = _filter.trim().toLowerCase();
    if (q.isNotEmpty) {
      list = list
          .where(
            (r) => r.values.any((v) => v.toString().toLowerCase().contains(q)),
          )
          .toList();
    }
    if (_sort.isNotEmpty && list.isNotEmpty && list.first[_sort] is num) {
      final ascending = _processes && _sort == 'pid';
      list = [...list]
        ..sort((a, b) {
          final order = _num(a[_sort]).compareTo(_num(b[_sort]));
          if (_processes && order == 0) {
            return _num(a['pid']).compareTo(_num(b['pid']));
          }
          return ascending ? order : -order;
        });
    }
    return list;
  }

  double _num(Object? v) => v is num ? v.toDouble() : 0;

  bool _sortable(String col) {
    final rows = _result?.table?.rows;
    if (rows == null || rows.isEmpty) return false;
    return rows.first[col] is num;
  }

  String _fmt(String col, Object? v) {
    if (v == null) return '';
    if (v is! num) return v.toString();
    if (col == 'rss' || col == 'memory') {
      final n = v.toDouble();
      final size = n >= 1 << 30
          ? '${(n / (1 << 30)).toStringAsFixed(2)} GiB'
          : '${(n / (1 << 20)).toStringAsFixed(1)} MiB';
      final capacity = widget.memoryBytes ?? 0;
      if (!_processes || col != 'rss' || capacity <= 0 || n < 0) {
        return n < 1 << 20 ? n.toStringAsFixed(0) : size;
      }
      final percent = n / capacity * 100;
      final share = percent > 0 && percent < 0.1
          ? '<0.1'
          : percent.toStringAsFixed(1);
      return '$size · $share%';
    }
    if (col == 'cpu') return '${v.toStringAsFixed(1)}%';
    if (col == 'rtt' || col == 'latency') {
      return '${v.toStringAsFixed(1)} ms';
    }
    if (v is int || v == v.roundToDouble()) return v.toStringAsFixed(0);
    return v.toStringAsFixed(2);
  }

  Widget _processTools(FunctionTable table) {
    final at = table.collectedAt ?? _result?.time ?? 0;
    final local = at > 0 && at <= 253402300799
        ? DateTime.fromMillisecondsSinceEpoch(
            at * 1000,
          ).toLocal().toString().substring(11, 19)
        : '—';
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 12),
      child: Row(
        children: [
          Expanded(
            child: Text(
              "${_paused ? '已暂停' : '采样'} $local",
              style: Theme.of(context).textTheme.bodySmall,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
          ),
          PopupMenuButton<String>(
            tooltip: '进程排序',
            initialValue: _sort,
            onSelected: _sortBy,
            itemBuilder: (_) => [
              for (final option in _processOrder.entries)
                if (table.columns.contains(option.key))
                  PopupMenuItem(value: option.key, child: Text(option.value)),
            ],
            child: Padding(
              padding: const EdgeInsets.all(10),
              child: Text(_processOrder[_sort] ?? _sort),
            ),
          ),
          IconButton(
            tooltip: _paused ? '继续刷新' : '暂停刷新',
            icon: Icon(_paused ? Icons.play_arrow : Icons.pause),
            onPressed: _togglePause,
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (_loading && _fns.isEmpty) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_fns.isEmpty) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                _error ?? 'No functions on this node',
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 12),
              FilledButton.tonal(onPressed: _load, child: const Text('Retry')),
            ],
          ),
        ),
      );
    }
    final table = _result?.table;
    final rows = _rows();
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
          child: Row(
            children: [
              Expanded(
                child: DropdownButton<String>(
                  isExpanded: true,
                  value: _fns.any((f) => f.name == _selected)
                      ? _selected
                      : _fns.first.name,
                  items: [
                    for (final f in _fns)
                      DropdownMenuItem(
                        value: f.name,
                        child: Text(
                          f.help.isEmpty ? f.name : '${f.name} — ${f.help}',
                        ),
                      ),
                  ],
                  onChanged: (v) {
                    if (v == null || v == _selected) return;
                    setState(() {
                      _selected = v;
                      _sort = 'cpu';
                      _filter = '';
                      _paused = false;
                    });
                    _queryChanged();
                  },
                ),
              ),
              const SizedBox(width: 8),
              if (table != null)
                Text(
                  '${rows.length} / ${table.total}',
                  style: Theme.of(context).textTheme.bodySmall,
                ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12),
          child: TextField(
            key: ValueKey(_selected),
            decoration: const InputDecoration(
              hintText: 'Filter…',
              isDense: true,
              prefixIcon: Icon(Icons.search, size: 18),
            ),
            onChanged: (v) {
              setState(() => _filter = v);
              if (_serverFiltered) _queryChanged(debounce: true);
            },
          ),
        ),
        if (_processes && table != null) _processTools(table),
        if (_loading) const LinearProgressIndicator(),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.all(12),
            child: Text(
              _error!,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ),
        Expanded(
          child: table == null
              ? SingleChildScrollView(
                  padding: const EdgeInsets.all(12),
                  child: SelectableText(
                    _result?.raw == null
                        ? ''
                        : const JsonEncoder.withIndent(
                            '  ',
                          ).convert(_result!.raw),
                  ),
                )
              : RefreshIndicator(
                  onRefresh: _load,
                  child: ListView(
                    physics: const AlwaysScrollableScrollPhysics(),
                    children: [
                      SingleChildScrollView(
                        scrollDirection: Axis.horizontal,
                        child: DataTable(
                          headingRowHeight: 36,
                          dataRowMinHeight: 32,
                          dataRowMaxHeight: 48,
                          columns: [
                            for (final c in table.columns)
                              DataColumn(
                                label: Text(
                                  c,
                                  style: TextStyle(
                                    fontWeight: _sort == c
                                        ? FontWeight.bold
                                        : FontWeight.normal,
                                  ),
                                ),
                                onSort: _sortable(c)
                                    ? (_, __) => _sortBy(c)
                                    : null,
                                numeric: _sortable(c),
                              ),
                          ],
                          rows: [
                            for (final r in rows)
                              DataRow(
                                cells: [
                                  for (final c in table.columns)
                                    DataCell(
                                      SizedBox(
                                        width: c == 'cmdline' || c == 'message'
                                            ? 280
                                            : null,
                                        child: Text(
                                          _fmt(c, r[c]),
                                          maxLines: 2,
                                          overflow: TextOverflow.ellipsis,
                                        ),
                                      ),
                                    ),
                                ],
                              ),
                          ],
                        ),
                      ),
                      if (rows.isEmpty)
                        const Padding(
                          padding: EdgeInsets.all(24),
                          child: Center(child: Text('No rows')),
                        ),
                    ],
                  ),
                ),
        ),
      ],
    );
  }
}
