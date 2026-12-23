import 'dart:async';

import 'package:clock/clock.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:monitor_app/api/client.dart';
import 'package:monitor_app/api/models.dart';
import 'package:monitor_app/widgets/charts_view.dart';
import 'package:monitor_app/state/chart_series.dart';

class _HistoryRequest {
  _HistoryRequest(this.chart, this.node, this.window);
  final String chart;
  final String? node;
  final int window;
  final result = Completer<ChartData>();

  void complete([double value = 1]) => result.complete(
    ChartData(
      dimensionIds: ['value'],
      rows: [
        [DateTime.now().millisecondsSinceEpoch / 1000, value],
      ],
    ),
  );
}

class _Live implements LiveSubscription {
  _Live(List<String> charts) : charts = charts.toSet();
  final controller = StreamController<LiveSample>.broadcast();
  Set<String> charts;
  int updates = 0;
  int closes = 0;

  @override
  Stream<LiveSample> get samples => controller.stream;

  @override
  void setCharts(List<String> charts) {
    this.charts = charts.toSet();
    updates++;
  }

  @override
  Future<void> close() async {
    closes++;
    await controller.close();
  }
}

class _Client extends ApiClient {
  _Client({this.count = 100})
    : super(const ServerConfig(baseUrl: 'http://test'));
  int count;
  bool includeHiddenDimension = false;
  bool deferHistory = false;
  bool deferCharts = false;
  int historyRows = 1;
  int dimensions = 1;
  int chartCalls = 0;
  final catalogs = <Completer<List<Chart>>>[];
  final requests = <_HistoryRequest>[];
  final sockets = <_Live>[];

  @override
  Future<List<Chart>> charts({String? node}) async {
    chartCalls++;
    final result = [
      for (var i = 0; i < count; i++)
        Chart.fromJson({
          'id': 'chart${i.toString().padLeft(3, '0')}',
          'family': 'large-family',
          'title': 'Chart $i',
          'priority': i,
          'units': i == 0 ? 'MiB/s' : 'seconds',
          'dimensions': [
            for (var d = 0; d < dimensions; d++)
              {'id': d == 0 ? 'value' : 'dim$d', 'name': 'Value $d'},
            if (includeHiddenDimension) {'id': 'internal', 'hidden': true},
          ],
        }),
    ];
    if (!deferCharts) return result;
    final pending = Completer<List<Chart>>();
    catalogs.add(pending);
    return pending.future;
  }

  @override
  Future<ChartData> data(
    String chart, {
    String? node,
    int afterSeconds = 300,
    int points = 300,
  }) {
    final request = _HistoryRequest(chart, node, afterSeconds);
    requests.add(request);
    if (!deferHistory) {
      final now = DateTime.now().millisecondsSinceEpoch / 1000;
      request.result.complete(
        ChartData(
          dimensionIds: [
            for (var d = 0; d < dimensions; d++) d == 0 ? 'value' : 'dim$d',
          ],
          rows: [
            for (var i = 0; i < historyRows; i++)
              [now - historyRows + i + 1, ...List.filled(dimensions, 1.0)],
          ],
        ),
      );
    }
    return request.result.future;
  }

  @override
  LiveSubscription live({required List<String> charts, String? node}) {
    final socket = _Live(charts);
    sockets.add(socket);
    return socket;
  }
}

Widget _view(_Client client, {String? node, bool active = true}) => MaterialApp(
  home: Scaffold(
    body: ChartsView(client: client, node: node, active: active),
  ),
);

Future<void> _settleCharts(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 60));
  await tester.pump(const Duration(milliseconds: 300));
  await tester.pump(const Duration(milliseconds: 60));
  await tester.pump(const Duration(milliseconds: 300));
}

Set<String> _mountedCharts(WidgetTester tester) => tester
    .widgetList<ChartCard>(find.byType(ChartCard, skipOffstage: false))
    .map((card) => card.chart.id)
    .toSet();

void main() {
  test(
    'hardware inventory keeps configured speed distinct and omits stale values',
    () {
      expect(Node.fromJson({'id': 'old'}).hardware, isNull);
      expect(
        ServerInfo.fromJson({
          'host': {'hardware': null},
        }).hardware,
        isNull,
      );
      final h = ServerInfo.fromJson({
        'host': {
          'hardware': {
            'cpu_model': 'X86',
            'modules': [
              {'type': 'DDR5', 'rated_mt': 5600},
              {'reported_mhz': 3200},
              null,
            ],
          },
          'update_every': 10,
        },
        'readings': {
          HostHardware.frequency: {
            'at': 100,
            'values': {'average': 2900, 'hidden': null},
          },
          HostHardware.power: {
            'at': 100,
            'stale': true,
            'values': {'cpu': 3},
          },
          'hardware.core_frequency': {
            'at': 100,
            'values': {'cpu0': 3200},
          },
        },
      }).hardware!;
      expect(h.modules, hasLength(2));
      expect(h.modules.first.configured, 0);
      expect(h.modules.last.rated, 0);
      expect(h.searchText, contains('3200 mhz'));
      expect(h.readings, hasLength(2));
      final r = h.readings[HostHardware.frequency]!;
      expect(r.values, {'average': 2900.0});
      expect(r.fresh(130, h.interval), isTrue);
      expect(r.fresh(131, h.interval), isFalse);
      expect(r.fresh(116, 1), isFalse);
      expect(r.fresh(94, h.interval), isFalse);
      expect(h.readings[HostHardware.power]!.fresh(100, 1), isFalse);
    },
  );

  testWidgets(
    'hardware shares live socket, isolates nodes and hides unavailable samples',
    (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(320, 780);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetPhysicalSize);
      final client = _Client(count: 1);
      addTearDown(client.close);
      final at = clock.now().millisecondsSinceEpoch ~/ 1000;
      final h = Node.fromJson({
        'hardware': {
          'cpu_model': 'Test CPU',
          'physical_cores': 6,
          'logical_cpus': 12,
          'memory_bytes': 16 << 30,
          'modules': [
            {
              'slot': 'A1',
              'type': 'DDR5',
              'configured_mt': 4800,
              'rated_mt': 5600,
            },
          ],
        },
        'readings': {
          HostHardware.frequency: {
            'at': at - 2,
            'source': 'cpufreq',
            'values': {'average': 2800},
          },
          HostHardware.power: {
            'at': at - 2,
            'values': {'package': 20.5, 'dram': 3.14},
          },
        },
      }).hardware!;
      Widget view({
        String node = 'agent-a',
        String status = 'live',
        bool active = true,
      }) => MaterialApp(
        home: Scaffold(
          body: ChartsView(
            client: client,
            node: node,
            active: active,
            status: status,
            hardware: h,
          ),
        ),
      );
      await tester.pumpWidget(view());
      await _settleCharts(tester);
      expect(find.text('Test CPU'), findsOneWidget);
      expect(find.text('6 核 / 12 线程'), findsOneWidget);
      expect(
        find.textContaining('16 GiB · DDR5 · 配置 4800 MT/s'),
        findsOneWidget,
      );
      expect(find.text('动态主频 2.80 GHz'), findsOneWidget);
      expect(find.text('CPU 封装 20.50 W'), findsOneWidget);
      final socket = client.sockets.single;
      expect(socket.charts, containsAll(HostHardware.metrics));
      void sample(String node, int t, double value) {
        socket.controller.add(
          LiveSample.tryParse({
            'chart': HostHardware.frequency,
            'node': node,
            't': t,
            'v': {'average': value},
          })!,
        );
      }

      sample('agent-b', at + 1, 4400);
      sample('agent-a', at, 3490);
      sample('agent-a', at - 1, 1111);
      await tester.pump();
      await tester.pump();
      expect(find.text('动态主频 3.49 GHz'), findsOneWidget);
      await tester.tap(find.byTooltip('硬件详情'));
      await _settleCharts(tester);
      expect(find.textContaining('额定 5600 MT/s'), findsOneWidget);
      expect(find.text('内存 3.14 W'), findsOneWidget);
      expect(find.textContaining('cpufreq'), findsOneWidget);
      await tester.pumpWidget(view(status: 'offline'));
      await _settleCharts(tester);
      expect(find.text('动态主频 已离线'), findsOneWidget);
      expect(find.textContaining('20.50 W'), findsNothing);
      expect(
        socket.closes > 0 || !socket.charts.contains(HostHardware.frequency),
        isTrue,
      );
      await tester.pumpWidget(view(node: 'agent-b'));
      await _settleCharts(tester);
      expect(find.text('动态主频 2.80 GHz'), findsOneWidget);
      await tester.pump(const Duration(seconds: 17));
      await tester.pump();
      expect(find.text('动态主频 暂无有效样本'), findsOneWidget);
      expect(find.text('功率 暂无有效样本'), findsOneWidget);
      await tester.pumpWidget(view(node: 'agent-b', active: false));
      await _settleCharts(tester);
      expect(client.sockets.last.closes, 1);
      await tester.pumpWidget(_view(client, node: 'old'));
      await _settleCharts(tester);
      expect(find.text('主机硬件'), findsNothing);
      expect(
        client.sockets.last.charts.contains(HostHardware.frequency),
        isFalse,
      );
      await tester.pumpWidget(const SizedBox());
    },
  );

  testWidgets('late hidden catalog cannot replace the resumed catalog', (
    tester,
  ) async {
    final client = _Client(count: 1)..deferCharts = true;
    addTearDown(client.close);
    await tester.pumpWidget(_view(client));
    await tester.pumpWidget(_view(client, active: false));
    await tester.pump(const Duration(seconds: 30));
    expect(client.chartCalls, 1);
    await tester.pumpWidget(_view(client));
    expect(client.chartCalls, 2);
    client.deferCharts = false;
    final catalog = await client.charts();
    client.catalogs.last.complete(catalog);
    await _settleCharts(tester);
    client.catalogs.first.complete([]);
    await _settleCharts(tester);
    expect(find.byType(ChartCard), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('evicted in-flight history cannot block or overwrite revisits', (
    tester,
  ) async {
    final client = _Client(count: 20)..deferHistory = true;
    addTearDown(client.close);
    await tester.pumpWidget(_view(client));
    await _settleCharts(tester);
    final old = client.requests.firstWhere((r) => r.chart == 'chart000');
    for (var i = 1; i < 20; i++) {
      await tester.enterText(
        find.byType(TextField),
        'chart${i.toString().padLeft(3, '0')}',
      );
      await _settleCharts(tester);
    }
    await tester.enterText(find.byType(TextField), 'chart000');
    await _settleCharts(tester);
    final fresh = client.requests.last;
    expect(fresh.chart, 'chart000');
    expect(identical(fresh, old), isFalse);
    old.complete(11);
    await _settleCharts(tester);
    final series = tester.widget<ChartCard>(find.byType(ChartCard)).series;
    expect(series.loaded, isFalse);
    fresh.complete(22);
    await _settleCharts(tester);
    expect(series.points['value']!.last.y, 22);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('slow chart catalogs are shared instead of overlapping', (
    tester,
  ) async {
    final client = _Client(count: 1)..deferCharts = true;
    addTearDown(client.close);
    await tester.pumpWidget(_view(client));
    await tester.pump(const Duration(seconds: 30));
    await tester.pump(const Duration(seconds: 30));
    await tester.pump(const Duration(seconds: 30));
    expect(client.chartCalls, 1);
    client.deferCharts = false;
    final catalog = await client.charts();
    client.catalogs.single.complete(catalog);
    await _settleCharts(tester);
    expect(find.byType(ChartCard), findsOneWidget);
    await tester.pump(const Duration(seconds: 30));
    await _settleCharts(tester);
    expect(client.chartCalls, 3); // One manual fixture call and two UI calls.
    await tester.pumpWidget(const SizedBox());
  });

  for (final dimensions in [1, 20]) {
    testWidgets(
      'browsing many charts bounds retained history ($dimensions dims)',
      (tester) async {
        final client = _Client(count: 60)
          ..historyRows = 240
          ..dimensions = dimensions;
        addTearDown(client.close);
        await tester.pumpWidget(_view(client));
        await _settleCharts(tester);
        final visited = <ChartSeries>{};
        for (var i = 0; i < 60; i++) {
          await tester.enterText(
            find.byType(TextField),
            'chart${i.toString().padLeft(3, '0')}',
          );
          await _settleCharts(tester);
          visited.add(tester.widget<ChartCard>(find.byType(ChartCard)).series);
        }
        final retained = visited
            .where((s) => s.retainedPointCount > 0)
            .toList();
        final points = retained.fold<int>(
          0,
          (n, s) => n + s.retainedPointCount,
        );
        expect(retained.length, lessThanOrEqualTo(13));
        expect(points, lessThanOrEqualTo(12000 + 240 * dimensions));
        expect(points, dimensions == 1 ? 3120 : 14400);
        expect(visited.first.points, isEmpty);
        final before = client.requests.length;
        await tester.enterText(find.byType(TextField), 'chart000');
        await _settleCharts(tester);
        final revisited = tester
            .widget<ChartCard>(find.byType(ChartCard))
            .series;
        expect(identical(revisited, visited.first), isFalse);
        expect(revisited.loaded, isTrue);
        expect(client.requests.length, before + 1);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox());
      },
    );
  }

  testWidgets(
    'failed initial history shows an error and a later refresh recovers',
    (tester) async {
      final client = _Client(count: 1)..deferHistory = true;
      addTearDown(client.close);
      await tester.pumpWidget(_view(client));
      await _settleCharts(tester);
      client.requests.single.result.completeError(
        Exception('history unavailable'),
      );
      await _settleCharts(tester);
      expect(
        find.text('History unavailable. Retrying automatically.'),
        findsOneWidget,
      );
      expect(find.byType(CircularProgressIndicator), findsNothing);
      client.deferHistory = false;
      await tester.pump(const Duration(seconds: 30));
      await _settleCharts(tester);
      final series = tester.widget<ChartCard>(find.byType(ChartCard)).series;
      expect(series.loaded, isTrue);
      expect(series.historyFailed, isFalse);
      expect(
        find.text('History unavailable. Retrying automatically.'),
        findsNothing,
      );
      await tester.pumpWidget(const SizedBox());
    },
  );

  testWidgets(
    'slow and failed refreshes preserve live readings already received',
    (tester) async {
      final client = _Client(count: 1)..deferHistory = true;
      addTearDown(client.close);
      await tester.pumpWidget(_view(client));
      await _settleCharts(tester);
      final time = DateTime.now().millisecondsSinceEpoch ~/ 1000;
      client.requests.single.result.complete(
        ChartData(
          dimensionIds: ['value'],
          rows: [
            [time.toDouble(), 1],
          ],
        ),
      );
      await _settleCharts(tester);
      await tester.pump(const Duration(seconds: 30));
      await _settleCharts(tester);
      client.sockets.single.controller.add(
        LiveSample(chart: 'chart000', t: time + 1, values: {'value': 99}),
      );
      await tester.pump();
      client.requests.last.result.complete(
        ChartData(
          dimensionIds: ['value'],
          rows: [
            [time.toDouble(), 2],
          ],
        ),
      );
      await _settleCharts(tester);
      final series = tester.widget<ChartCard>(find.byType(ChartCard)).series;
      expect(series.points['value']!.last.y, 99);
      await tester.pump(const Duration(seconds: 30));
      await _settleCharts(tester);
      client.requests.last.result.completeError(
        Exception('history unavailable'),
      );
      await _settleCharts(tester);
      expect(series.points['value']!.last.y, 99);
      expect(find.byIcon(Icons.sync_problem), findsOneWidget);
      await tester.pumpWidget(const SizedBox());
    },
  );

  testWidgets(
    'removed charts release their subscription and stop history requests',
    (tester) async {
      final client = _Client(count: 1);
      addTearDown(client.close);
      await tester.pumpWidget(_view(client));
      await _settleCharts(tester);
      final requests = client.requests.length;
      client.count = 0;
      await tester.pump(const Duration(seconds: 30));
      await _settleCharts(tester);
      expect(find.byType(ChartCard, skipOffstage: false), findsNothing);
      expect(client.sockets.single.closes, 1);
      expect(client.requests.length, requests);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox());
    },
  );

  testWidgets(
    'hidden charts tab pauses polling and resumes with fresh history',
    (tester) async {
      final client = _Client(count: 1);
      addTearDown(client.close);
      await tester.pumpWidget(_view(client));
      await _settleCharts(tester);
      final calls = client.chartCalls;
      final requests = client.requests.length;
      await tester.pumpWidget(_view(client, active: false));
      await tester.pump(const Duration(seconds: 90));
      expect(client.chartCalls, calls);
      expect(client.requests.length, requests);
      expect(client.sockets.single.closes, 1);
      await tester.pumpWidget(_view(client, active: true));
      await _settleCharts(tester);
      expect(client.chartCalls, calls + 1);
      expect(client.requests.length, requests + 1);
      expect(client.sockets.length, 2);
      await tester.pumpWidget(const SizedBox());
    },
  );

  for (final width in [390.0, 1200.0]) {
    testWidgets('lazy rows and subscription reuse at width $width', (
      tester,
    ) async {
      tester.view.physicalSize = Size(width, 800);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final client = _Client();
      addTearDown(client.close);
      await tester.pumpWidget(_view(client));
      await _settleCharts(tester);

      final initial = _mountedCharts(tester);
      expect(initial.length, inExclusiveRange(0, 20));
      expect(client.requests.length, lessThan(20));
      expect(
        client.requests.map((r) => r.chart).toSet().containsAll(initial),
        isTrue,
      );
      expect(client.sockets.single.charts, initial);
      final initialRequests = client.requests.length;
      final initialUpdates = client.sockets.single.updates;

      await tester.pump(const Duration(seconds: 30));
      await _settleCharts(tester);
      expect(
        client.sockets.length,
        1,
        reason: 'metadata polling must reuse the socket',
      );
      expect(client.sockets.single.updates, initialUpdates);
      expect(client.requests.length, initialRequests + initial.length);

      await tester.drag(find.byType(ListView), const Offset(0, -1800));
      await _settleCharts(tester);
      expect(_mountedCharts(tester).contains('chart000'), isFalse);
      expect(client.sockets.length, 1);
      expect(client.sockets.single.charts, _mountedCharts(tester));
      expect(client.sockets.single.updates, greaterThan(0));
      final beforeRefresh = client.requests.length;
      await tester.pump(const Duration(seconds: 30));
      await _settleCharts(tester);
      expect(
        client.requests.skip(beforeRefresh).map((r) => r.chart).toSet(),
        _mountedCharts(tester),
      );
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox());
      await tester.pump();
      expect(client.sockets.single.closes, 1);
    });
  }

  testWidgets('filter replaces subscriptions without reopening the socket', (
    tester,
  ) async {
    final client = _Client();
    addTearDown(client.close);
    await tester.pumpWidget(_view(client));
    await _settleCharts(tester);
    await tester.enterText(find.byType(TextField), 'chart099');
    await _settleCharts(tester);
    expect(client.sockets.length, 1);
    expect(client.sockets.single.charts, {'chart099'});
    expect(client.requests.last.chart, 'chart099');
    await tester.enterText(find.byType(TextField), 'no matches');
    await _settleCharts(tester);
    expect(client.sockets.single.closes, 1);
    expect(find.text('No charts match your filter.'), findsOneWidget);
    await tester.tap(find.byTooltip('Clear filter'));
    await _settleCharts(tester);
    expect(find.byTooltip('Clear filter'), findsNothing);
    expect(_mountedCharts(tester), contains('chart000'));
    expect(client.sockets.last.charts, _mountedCharts(tester));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('filter matches units and visible dimensions', (tester) async {
    final client = _Client(count: 2)..includeHiddenDimension = true;
    addTearDown(client.close);
    await tester.pumpWidget(_view(client));
    await _settleCharts(tester);
    for (final (query, ids) in [
      (' mib/S ', {'chart000'}),
      ('VALUE 0', {'chart000', 'chart001'}),
      ('internal', <String>{}),
    ]) {
      await tester.enterText(find.byType(TextField), query);
      await _settleCharts(tester);
      expect(_mountedCharts(tester), ids);
    }
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('refresh button discovers charts on an empty node', (
    tester,
  ) async {
    final client = _Client(count: 0);
    addTearDown(client.close);
    await tester.pumpWidget(_view(client));
    await _settleCharts(tester);
    expect(find.text('This node has no charts yet.'), findsOneWidget);
    client.count = 1;
    await tester.tap(find.byTooltip('Refresh charts'));
    await _settleCharts(tester);
    expect(client.chartCalls, 2);
    expect(_mountedCharts(tester), {'chart000'});
    expect(find.text('This node has no charts yet.'), findsNothing);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('late node responses cannot overwrite the new node', (
    tester,
  ) async {
    final client = _Client(count: 1)..deferHistory = true;
    addTearDown(client.close);
    await tester.pumpWidget(_view(client, node: 'old'));
    await _settleCharts(tester);
    final old = client.requests.single;
    await tester.enterText(find.byType(TextField), 'chart000');
    await _settleCharts(tester);
    await tester.pumpWidget(_view(client, node: 'new'));
    await _settleCharts(tester);
    final current = client.requests.last;
    expect(current.node, 'new');
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller!.text,
      'chart000',
    );
    old.complete(11);
    await _settleCharts(tester);
    expect(
      tester.widget<ChartCard>(find.byType(ChartCard)).series.loaded,
      isFalse,
    );
    current.complete(33);
    await _settleCharts(tester);
    final series = tester.widget<ChartCard>(find.byType(ChartCard)).series;
    expect(series.points['value']!.single.y, 33);
    expect(client.requests.length, 2);
    expect(client.sockets.first.closes, 1);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('window changes reject old history and pause unused live data', (
    tester,
  ) async {
    final client = _Client(count: 1)..deferHistory = true;
    addTearDown(client.close);
    await tester.pumpWidget(_view(client));
    await _settleCharts(tester);
    tester
        .widget<DropdownButton<int>>(find.byType(DropdownButton<int>))
        .onChanged!(3600);
    await _settleCharts(tester);
    expect(client.sockets.single.closes, 1);
    client.requests.first.complete(11);
    await _settleCharts(tester);
    expect(client.requests.last.window, 3600);
    client.requests.last.complete(22);
    await _settleCharts(tester);
    final series = tester.widget<ChartCard>(find.byType(ChartCard)).series;
    expect(series.window, 3600);
    expect(series.points['value']!.single.y, 22);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('socket loss reconnects once and refreshes missing history', (
    tester,
  ) async {
    final client = _Client(count: 1);
    addTearDown(client.close);
    await tester.pumpWidget(_view(client));
    await _settleCharts(tester);
    await client.sockets.single.controller.close();
    await tester.pump();
    await tester.pump(const Duration(seconds: 3));
    await _settleCharts(tester);
    expect(client.sockets.length, 2);
    expect(client.requests.length, 2);
    await tester.pump(const Duration(seconds: 3));
    expect(client.sockets.length, 2);
    await tester.pumpWidget(const SizedBox());
  });
}
