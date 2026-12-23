import 'dart:async';

import 'package:clock/clock.dart';
import 'package:flutter/material.dart';

import '../api/models.dart';

/// Uses the chart page's existing socket. Only this card repaints for its samples.
class HardwareCard extends StatefulWidget {
  const HardwareCard({
    super.key,
    required this.hardware,
    required this.status,
    required this.active,
    required this.samples,
    required this.visibility,
    required this.openMetric,
  });

  final HostHardware hardware;
  final String status;
  final bool active;
  final Stream<LiveSample> samples;
  final void Function(bool, Object) visibility;
  final void Function(String) openMetric;

  @override
  State<HardwareCard> createState() => _HardwareCardState();
}

class _HardwareCardState extends State<HardwareCard> {
  static const domains = {
    'system': '整机',
    'package': 'CPU 封装',
    'cpu': 'CPU',
    'dram': '内存',
    'battery_discharge': '电池放电',
    'battery_charge': '电池充电',
  };
  late final StreamSubscription<LiveSample> _subscription;
  final _latest = <String, HardwareReading>{};
  Timer? _expiry;
  bool _expanded = false;
  int get _now => clock.now().millisecondsSinceEpoch ~/ 1000;

  @override
  void initState() {
    super.initState();
    _subscription = widget.samples.listen(_receive);
    _reset();
  }

  @override
  void didUpdateWidget(HardwareCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.status != widget.status ||
        oldWidget.active != widget.active) {
      _latest.clear();
    }
    _reset();
  }

  void _reset() {
    widget.visibility(widget.active && widget.status == 'live', this);
    for (final entry in widget.hardware.readings.entries) {
      if (entry.value.at >= (_latest[entry.key]?.at ?? 0)) {
        _latest[entry.key] = entry.value;
      }
    }
    _scheduleExpiry();
  }

  void _scheduleExpiry() {
    _expiry?.cancel();
    if (!widget.active || widget.status != 'live') return;
    final now = _now;
    final every = widget.hardware.interval;
    final ttl = every > 5 ? 3 * every : 15;
    final valid = _latest.values.where((r) => r.fresh(now, every));
    if (valid.isEmpty) return;
    final first = valid.map((r) => r.at).reduce((a, b) => a < b ? a : b);
    _expiry = Timer(Duration(seconds: first + ttl + 1 - now), () {
      if (!mounted) return;
      setState(_scheduleExpiry);
    });
  }

  void _receive(LiveSample sample) {
    if (!mounted ||
        !widget.active ||
        widget.status != 'live' ||
        !HostHardware.metrics.contains(sample.chart)) {
      return;
    }
    final previous = _latest[sample.chart];
    if (sample.t <= (previous?.at ?? 0) || sample.t > _now + 5) return;
    setState(() {
      _latest[sample.chart] = HardwareReading(
        sample.t,
        sample.values,
        source:
            previous?.source ??
            widget.hardware.readings[sample.chart]?.source ??
            '',
      );
      _scheduleExpiry();
    });
  }

  @override
  void dispose() {
    widget.visibility(false, this);
    _expiry?.cancel();
    _subscription.cancel();
    super.dispose();
  }

  String _capacity(int bytes) {
    if (bytes <= 0) return '未上报';
    final gib = bytes >= 1 << 30;
    final n = bytes / (gib ? 1 << 30 : 1 << 20);
    final size = n.toStringAsFixed(n == n.round() ? 0 : 2);
    return '$size ${gib ? 'GiB' : 'MiB'}';
  }

  String _clock(num n) =>
      n >= 1000 ? '${(n / 1000).toStringAsFixed(2)} GHz' : '${n.round()} MHz';
  String _watts(double w) =>
      w > 0 && w < .01 ? '<0.01 W' : '${w.toStringAsFixed(2)} W';

  @override
  Widget build(BuildContext context) {
    final h = widget.hardware;
    final now = _now;
    final online = widget.status == 'live';
    Map<String, double> values(String id) {
      final r = _latest[id];
      return online && r != null && r.fresh(now, h.interval)
          ? r.values
          : const {};
    }

    final frequency = values(HostHardware.frequency)['average'];
    final temperature = values(HostHardware.temperature)['cpu'];
    final watts = values(HostHardware.power);
    final power = [
      for (final e in domains.entries)
        if (watts[e.key] case final double w when w.isFinite && w >= 0)
          '${e.value} ${_watts(w)}',
    ];
    final memoryTypes = {h.memoryType, ...h.modules.map((m) => m.type)}
      ..remove('');
    final configured = h.modules
        .map((m) => m.configured)
        .where((v) => v > 0)
        .toSet();
    final topology = [
      if (h.cores > 0) '${h.cores} 核',
      if (h.threads > 0) '${h.threads} 线程',
    ].join(' / ');
    final memory = [
      _capacity(h.memoryBytes),
      ...memoryTypes,
      if (configured.isNotEmpty)
        '${h.modules.any((m) => m.configured == 0) ? '部分配置' : '配置'} ${configured.join(' / ')} MT/s',
    ].join(' · ');
    final missing = !online
        ? (widget.status == 'offline' ? '已离线' : '数据过期')
        : _latest.isEmpty
        ? '未上报'
        : '暂无有效样本';
    final style = Theme.of(context).textTheme;
    return Card(
      margin: const EdgeInsets.fromLTRB(10, 8, 10, 0),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 4, 10, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  Icons.memory,
                  color: Theme.of(context).colorScheme.primary,
                ),
                const SizedBox(width: 8),
                Expanded(child: Text('主机硬件', style: style.titleMedium)),
                IconButton(
                  tooltip: _expanded ? '收起详情' : '硬件详情',
                  onPressed: () => setState(() => _expanded = !_expanded),
                  icon: Icon(_expanded ? Icons.expand_less : Icons.expand_more),
                ),
              ],
            ),
            Text(
              h.model.isEmpty ? '处理器型号未上报' : h.model,
              style: style.titleSmall,
            ),
            if (topology.isNotEmpty) Text(topology),
            const SizedBox(height: 4),
            Text('内存 $memory'),
            const SizedBox(height: 4),
            Wrap(
              spacing: 14,
              runSpacing: 4,
              children: [
                Text(
                  '动态主频 ${frequency != null && frequency > 0 ? _clock(frequency) : missing}',
                ),
                Text(power.isEmpty ? '功率 $missing' : power.first),
                if (temperature != null && temperature > 0)
                  Text('CPU ${temperature.toStringAsFixed(1)} °C'),
              ],
            ),
            if (_expanded) ...[
              const Divider(),
              if (h.machine.isNotEmpty) Text('设备型号 ${h.machine}'),
              if (h.baseMHz > 0) Text('基础主频 ${_clock(h.baseMHz)}'),
              if (h.maxMHz > 0) Text('最高主频 ${_clock(h.maxMHz)}'),
              for (final value in power.skip(1)) Text(value),
              if (power.length > 1) const Text('各项功率的测量范围可能重叠，请勿相加。'),
              const SizedBox(height: 8),
              Text('内存配置 ${h.memorySource}', style: style.titleSmall),
              if (h.modules.isEmpty) const Text('插槽和速率未上报'),
              for (final m in h.modules)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: Text(
                    [
                      if (m.slot.isNotEmpty) m.slot,
                      if (m.type.isNotEmpty) m.type,
                      _capacity(m.bytes),
                      m.configured > 0 ? '配置 ${m.configured} MT/s' : '配置速率未上报',
                      if (m.rated > 0) '额定 ${m.rated} MT/s',
                      if (m.reportedMHz > 0) '系统报告 ${m.reportedMHz} MHz',
                    ].join(' · '),
                  ),
                ),
              const SizedBox(height: 8),
              for (final e in _latest.entries)
                if (e.value.source.isNotEmpty)
                  Text(
                    '${HostHardware.titles[e.key]} · ${e.value.source}',
                    style: style.bodySmall,
                  ),
              Wrap(
                children: [
                  for (final id in HostHardware.metrics)
                    if (_latest.containsKey(id))
                      TextButton(
                        onPressed: () => widget.openMetric(id),
                        child: Text(HostHardware.titles[id]!),
                      ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}
