/// The startup inventory belongs to the machine producing the samples.
class HostHardware {
  const HostHardware({
    required this.model,
    required this.machine,
    required this.cores,
    required this.threads,
    required this.baseMHz,
    required this.maxMHz,
    required this.memoryBytes,
    required this.memoryType,
    required this.memorySource,
    required this.modules,
    required this.interval,
    required this.readings,
  });

  static const frequency = 'hardware.cpu_frequency';
  static const power = 'hardware.power';
  static const temperature = 'hardware.cpu_temperature';
  static const metrics = {frequency, power, temperature};
  static const titles = {
    frequency: 'CPU 动态主频',
    'hardware.core_frequency': '分核频率',
    power: '分项功率',
    temperature: 'CPU 温度',
  };

  final String model, machine, memoryType, memorySource;
  final int cores, threads, baseMHz, maxMHz, memoryBytes, interval;
  final List<MemoryModule> modules;
  final Map<String, HardwareReading> readings;

  String get searchText => [
    machine,
    model,
    memoryType,
    for (final m in modules) ...[
      m.slot,
      m.type,
      if (m.configured > 0) '${m.configured} MT/s',
      if (m.rated > 0) '${m.rated} MT/s',
      if (m.reportedMHz > 0) '${m.reportedMHz} MHz',
    ],
  ].join(' ').toLowerCase();

  static HostHardware? fromHost(Map<String, dynamic> host, Object? samples) {
    final h = host['hardware'];
    if (h is! Map<String, dynamic>) return null;
    final banks = h['modules'];
    return HostHardware(
      model: _text(h['cpu_model']),
      machine: _text(h['machine']),
      cores: _integer(h['physical_cores']),
      threads: _integer(h['logical_cpus']),
      baseMHz: _integer(h['base_mhz']),
      maxMHz: _integer(h['max_mhz']),
      memoryBytes: _integer(h['memory_bytes']),
      memoryType: _text(h['memory_type']),
      memorySource: _text(h['memory_source']),
      modules: [
        if (banks is List)
          for (final bank in banks.whereType<Map<String, dynamic>>().take(256))
            MemoryModule.fromJson(bank),
      ],
      interval: _integer(host['update_every']),
      readings: {
        if (samples is Map<String, dynamic>)
          for (final id in metrics)
            if (samples[id] case final Map<String, dynamic> r)
              id: HardwareReading.fromJson(r),
      },
    );
  }
}

String _text(Object? v) => v is String ? v : '';
int _integer(Object? v) => v is num && v.isFinite && v > 0 ? v.toInt() : 0;

class MemoryModule {
  MemoryModule.fromJson(Map<String, dynamic> j)
    : slot = _text(j['slot']),
      type = _text(j['type']),
      bytes = _integer(j['bytes']),
      rated = _integer(j['rated_mt']),
      configured = _integer(j['configured_mt']),
      reportedMHz = _integer(j['reported_mhz']);

  final String slot, type;
  final int bytes, rated, configured, reportedMHz;
}

class HardwareReading {
  const HardwareReading(
    this.at,
    this.values, {
    this.source = '',
    this.stale = false,
  });

  factory HardwareReading.fromJson(Map<String, dynamic> j) {
    final raw = j['values'];
    return HardwareReading(
      _integer(j['at']),
      {
        if (raw is Map<String, dynamic>)
          for (final entry in raw.entries)
            if (entry.value case final num value when value.isFinite)
              entry.key: value.toDouble(),
      },
      source: _text(j['source']),
      stale: j['stale'] == true,
    );
  }

  final int at;
  final String source;
  final bool stale;
  final Map<String, double> values;

  bool fresh(int now, int interval) =>
      !stale &&
      at > 0 &&
      at <= now + 5 &&
      (now - at <= 15 || now - at <= interval * 3);
}
