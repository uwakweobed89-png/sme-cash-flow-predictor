import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/api/api_client.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/features/auth/auth_providers.dart';
import 'package:solvix/features/business/business.dart';
import 'package:solvix/features/home/categories_section.dart';
import 'package:solvix/features/home/cash_flow_section.dart';
import 'package:solvix/features/home/home_formats.dart';

import '../../fake_api_client.dart';
import '../../fake_auth_repository.dart';

const Business shop = Business(
  id: 'b1',
  name: 'Corner shop',
  currency: 'NGN',
  operatingReserveKobo: 0,
  isDemo: false,
);

const ApiException serverError = ApiException(
  status: 500,
  code: 'internal',
  message: 'boom',
);

Json flowJson({String state = 'ok'}) => <String, Object?>{
  'state': state,
  'currency': 'NGN',
  'period': 'week',
  'periods': state == 'ok'
      ? <Object?>[
          <String, Object?>{
            'start': '2026-10-19',
            'inflow_kobo': 500000,
            'outflow_kobo': 200000,
            'net_kobo': 300000,
          },
          <String, Object?>{
            'start': '2026-10-26',
            'inflow_kobo': 100000,
            'outflow_kobo': 250000,
            'net_kobo': -150000,
          },
        ]
      : <Object?>[],
};

Json item(String category, int total, int bps) => <String, Object?>{
  'category': category,
  'total_kobo': total,
  'share_bps': bps,
};

Json categoriesJson({String state = 'ok', List<Json>? items}) =>
    <String, Object?>{
      'state': state,
      'currency': 'NGN',
      'direction': 'out',
      'days': 30,
      'items': state == 'ok'
          ? (items ??
                <Json>[
                  item('rent', 425000, 4250),
                  item('airtime_data', 300000, 3000),
                  item('other', 275000, 2750),
                ])
          : <Object?>[],
    };

Future<FakeApiClient> pumpSection(
  WidgetTester tester,
  Widget Function(Business) section,
  Future<Object?> Function(RecordedCall) handler,
) async {
  final api = FakeApiClient(handler);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authRepositoryProvider.overrideWithValue(
          FakeAuthRepository(userId: 'u1'),
        ),
        baseApiClientProvider.overrideWithValue(api),
      ],
      child: MaterialApp(
        theme: buildTheme(AppTokens.light),
        home: Scaffold(body: SingleChildScrollView(child: section(shop))),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
  return api;
}

void main() {
  group('formatShare', () {
    test('turns basis points into a percent with integer math', () {
      expect(formatShare(4250), '42.5%');
      expect(formatShare(5000), '50%');
      expect(formatShare(4205), '42.05%');
      expect(formatShare(5), '0.05%');
      expect(formatShare(0), '0%');
      expect(formatShare(10000), '100%');
    });
  });

  group('categoryLabel', () {
    test('reads as words, and the rolled up item is called Other', () {
      expect(categoryLabel('airtime_data'), 'Airtime data');
      expect(categoryLabel('rent'), 'Rent');
      expect(categoryLabel('other'), 'Other');
    });
  });

  group('cash flow section', () {
    testWidgets('ok draws bars, asks for 12 weeks and describes the latest', (
      tester,
    ) async {
      final handle = tester.ensureSemantics();
      final api = await pumpSection(
        tester,
        (business) => CashFlowSection(business: business),
        (call) async => flowJson(),
      );

      expect(find.byType(BarChart), findsOneWidget);
      expect(api.calls.single.path, '/businesses/b1/charts/cash-flow');
      expect(api.calls.single.query, <String, String>{
        'period': 'week',
        'periods': '12',
      });
      expect(find.text('-₦1,500.00'), findsOneWidget);
      const expected =
          'Weekly cash flow. Week of 26 Oct 2026: money in ₦1,000.00, '
          'money out ₦2,500.00, net -₦1,500.00.';
      expect(
        find.byWidgetPredicate(
          (widget) =>
              widget is Semantics && widget.properties.label == expected,
        ),
        findsOneWidget,
      );
      handle.dispose();
    });

    testWidgets('empty says there is no cash flow yet', (tester) async {
      await pumpSection(
        tester,
        (business) => CashFlowSection(business: business),
        (call) async => flowJson(state: 'empty'),
      );

      expect(find.text('No cash flow yet'), findsOneWidget);
      expect(find.byType(BarChart), findsNothing);
    });

    testWidgets('error shows Retry and Retry loads again', (tester) async {
      var fail = true;
      final api = await pumpSection(
        tester,
        (business) => CashFlowSection(business: business),
        (call) async {
          if (fail) throw serverError;
          return flowJson();
        },
      );

      expect(find.text('Retry'), findsOneWidget);
      expect(find.text('boom'), findsNothing);
      fail = false;
      await tester.tap(find.text('Retry'));
      await tester.pump();
      await tester.pump();

      expect(api.calls, hasLength(2));
      expect(find.byType(BarChart), findsOneWidget);
    });

    testWidgets('a period missing a field is an error', (tester) async {
      await pumpSection(
        tester,
        (business) => CashFlowSection(business: business),
        (call) async => <String, Object?>{
          'state': 'ok',
          'periods': <Object?>[
            <String, Object?>{'start': '2026-10-26', 'inflow_kobo': 1},
          ],
        },
      );

      expect(find.text('Retry'), findsOneWidget);
    });
  });

  group('categories section', () {
    testWidgets('ok lists names, amounts and percents', (tester) async {
      final api = await pumpSection(
        tester,
        (business) => CategoriesSection(business: business),
        (call) async => categoriesJson(),
      );

      expect(api.calls.single.path, '/businesses/b1/charts/categories');
      expect(api.calls.single.query, <String, String>{
        'days': '30',
        'direction': 'out',
      });
      expect(find.text('Rent'), findsOneWidget);
      expect(find.text('42.5%'), findsOneWidget);
      expect(find.text('Airtime data'), findsOneWidget);
      expect(find.text('Other'), findsOneWidget);
      expect(find.text('27.5%'), findsOneWidget);
      expect(find.text('₦2,750.00'), findsOneWidget);
    });

    testWidgets('six categories plus other fit at 360 dp with a long name', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(360, 900);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final longName = 'x' * 80;
      await pumpSection(
        tester,
        (business) => CategoriesSection(business: business),
        (call) async => categoriesJson(
          items: [
            item(longName, 1000000, 2000),
            item('rent', 900000, 1800),
            item('payroll', 800000, 1600),
            item('transport', 700000, 1400),
            item('airtime_data', 600000, 1200),
            item('fuel', 500000, 1000),
            item('other', 500000, 1000),
          ],
        ),
      );

      expect(tester.takeException(), isNull);
      final name = tester.widget<Text>(find.text(categoryLabel(longName)));
      expect(name.overflow, TextOverflow.ellipsis);
      expect(name.maxLines, 1);
    });

    testWidgets('empty says there is no spending yet', (tester) async {
      await pumpSection(
        tester,
        (business) => CategoriesSection(business: business),
        (call) async => categoriesJson(state: 'empty'),
      );

      expect(find.text('No spending to show yet'), findsOneWidget);
    });

    testWidgets('error shows Retry', (tester) async {
      await pumpSection(
        tester,
        (business) => CategoriesSection(business: business),
        (call) async => throw serverError,
      );

      expect(find.text('Retry'), findsOneWidget);
    });
  });
}
