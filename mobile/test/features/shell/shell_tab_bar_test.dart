import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/shell/shell_tab_bar.dart';

Future<void> pumpBar(
  WidgetTester tester, {
  int selected = 0,
  int alerts = 0,
  bool alertsUnknown = false,
  ValueChanged<int>? onSelected,
  Size? size,
}) async {
  if (size != null) {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
  }
  await tester.pumpWidget(
    MaterialApp(
      theme: buildTheme(AppTokens.light),
      home: Scaffold(
        bottomNavigationBar: ShellTabBar(
          selectedIndex: selected,
          alertCount: alerts,
          alertsUnknown: alertsUnknown,
          onSelected: onSelected ?? (_) {},
        ),
      ),
    ),
  );
}

void main() {
  testWidgets('shows the five tabs in order', (tester) async {
    await pumpBar(tester);

    for (final label in ['Home', 'Forecast', 'Simulate', 'Alerts', 'More']) {
      expect(find.text(label), findsOneWidget);
    }
    final lefts = [
      for (final key in ['home', 'forecast', 'simulate', 'alerts', 'more'])
        tester.getTopLeft(find.byKey(Key('tab-$key'))).dx,
    ];
    expect(lefts, orderedEquals([...lefts]..sort()));
  });

  testWidgets('tapping a tab reports its index', (tester) async {
    final picked = <int>[];
    await pumpBar(tester, onSelected: picked.add);

    await tester.tap(find.byKey(const Key('tab-simulate')));
    await tester.tap(find.byKey(const Key('tab-more')));

    expect(picked, <int>[2, 4]);
  });

  testWidgets('only the selected tab has the yellow pill', (tester) async {
    await pumpBar(tester, selected: 3);

    expect(find.byKey(const Key('tab-pill-alerts')), findsOneWidget);
    expect(find.byKey(const Key('tab-pill-home')), findsNothing);
    final pill = tester.widget<DecoratedBox>(
      find.byKey(const Key('tab-pill-alerts')),
    );
    expect(
      (pill.decoration as BoxDecoration).color,
      AppTokens.light.yellowSoft,
    );
  });

  testWidgets('the Alerts badge shows the count, hides at 0, caps at 9+', (
    tester,
  ) async {
    await pumpBar(tester, alerts: 0);
    expect(find.byKey(const Key('tab-badge')), findsNothing);

    await pumpBar(tester, alerts: 3);
    expect(find.text('3'), findsOneWidget);

    await pumpBar(tester, alerts: 9);
    expect(find.text('9'), findsOneWidget);

    await pumpBar(tester, alerts: 10);
    expect(find.text('9+'), findsOneWidget);
    await pumpBar(tester, alerts: 12);
    expect(find.text('9+'), findsOneWidget);
  });

  testWidgets('an unknown alert count shows a warning mark on Alerts', (
    tester,
  ) async {
    await pumpBar(tester, alertsUnknown: true);
    expect(find.byKey(const Key('tab-unknown')), findsOneWidget);

    await pumpBar(tester, alerts: 3, alertsUnknown: true);
    expect(find.byKey(const Key('tab-badge')), findsOneWidget);
    expect(find.byKey(const Key('tab-unknown')), findsNothing);

    await pumpBar(tester);
    expect(find.byKey(const Key('tab-unknown')), findsNothing);
  });

  testWidgets('tabs are announced as buttons with a selected state', (
    tester,
  ) async {
    final handle = tester.ensureSemantics();
    await pumpBar(tester, selected: 1, alerts: 3);

    expect(
      tester.getSemantics(find.byKey(const Key('tab-forecast'))),
      matchesSemantics(
        label: 'Forecast',
        isButton: true,
        isSelected: true,
        hasSelectedState: true,
        hasTapAction: true,
        hasFocusAction: true,
        isFocusable: true,
      ),
    );
    expect(find.bySemanticsLabel('Alerts, 3 open'), findsOneWidget);
    handle.dispose();
  });

  testWidgets('fits 360 dp with a large count', (tester) async {
    await pumpBar(tester, alerts: 120, size: const Size(360, 640));
    expect(tester.takeException(), isNull);
  });
}
