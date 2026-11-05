import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/shared/app_sheet.dart';
import 'package:solvix/shared/app_switch.dart';
import 'package:solvix/shared/section_label.dart';
import 'package:solvix/shared/soft_card.dart';
import 'package:solvix/shared/tone_chip.dart';

const AppTokens tokens = AppTokens.light;

Future<void> pumpWidgetUnderTest(
  WidgetTester tester,
  Widget child, {
  Size? size,
}) async {
  if (size != null) {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
  }
  await tester.pumpWidget(
    MaterialApp(
      theme: buildTheme(tokens),
      home: Scaffold(body: Center(child: child)),
    ),
  );
}

double contrast(Color a, Color b) {
  final lighter = a.computeLuminance() > b.computeLuminance() ? a : b;
  final darker = identical(lighter, a) ? b : a;
  return (lighter.computeLuminance() + 0.05) /
      (darker.computeLuminance() + 0.05);
}

void main() {
  group('SoftCard', () {
    testWidgets('shows its child with a thin border and no black outline', (
      tester,
    ) async {
      await pumpWidgetUnderTest(tester, const SoftCard(child: Text('Inside')));

      expect(find.text('Inside'), findsOneWidget);
      final box = tester.widget<DecoratedBox>(
        find.byKey(const Key('soft-surface')),
      );
      final decoration = box.decoration as BoxDecoration;
      final border = decoration.border! as Border;
      expect(border.top.color, tokens.hairlineBorder);
      expect(border.top.width, lessThan(tokens.outline));
    });

    testWidgets('fits a 360 dp screen with a long line', (tester) async {
      await pumpWidgetUnderTest(
        tester,
        SoftCard(child: Text('long ' * 80)),
        size: const Size(360, 640),
      );
      expect(tester.takeException(), isNull);
    });
  });

  group('ToneChip', () {
    test('every tone keeps its text at 4.5:1 on its fill', () {
      for (final tone in ChipTone.values) {
        final colors = ToneChip.colorsFor(tone);
        expect(
          contrast(colors.text, colors.fill),
          greaterThanOrEqualTo(4.5),
          reason: '$tone',
        );
      }
    });

    testWidgets('shows its label and ellipsizes a long one on one line', (
      tester,
    ) async {
      await pumpWidgetUnderTest(
        tester,
        SizedBox(
          width: 120,
          child: ToneChip(label: 'x' * 80, tone: ChipTone.amber),
        ),
      );

      expect(tester.takeException(), isNull);
      final text = tester.widget<Text>(find.text('x' * 80));
      expect(text.maxLines, 1);
      expect(text.overflow, TextOverflow.ellipsis);
    });

    testWidgets('can carry an icon', (tester) async {
      await pumpWidgetUnderTest(
        tester,
        const ToneChip(
          label: 'Safe',
          tone: ChipTone.green,
          icon: Icons.check_circle_outline,
        ),
      );

      expect(find.byIcon(Icons.check_circle_outline), findsOneWidget);
    });
  });

  group('SectionLabel', () {
    testWidgets('shows the heading in capitals', (tester) async {
      await pumpWidgetUnderTest(
        tester,
        const SectionLabel('Business & governance'),
      );

      expect(find.text('BUSINESS & GOVERNANCE'), findsOneWidget);
    });
  });

  group('AppSwitch', () {
    testWidgets('a tap asks for the opposite value', (tester) async {
      bool? asked;
      await pumpWidgetUnderTest(
        tester,
        AppSwitch(
          value: false,
          label: 'Danger alerts',
          onChanged: (bool next) => asked = next,
        ),
      );

      await tester.tap(find.byType(Switch));
      expect(asked, isTrue);
    });

    testWidgets('without a handler it is disabled', (tester) async {
      await pumpWidgetUnderTest(
        tester,
        const AppSwitch(value: true, label: 'Danger alerts'),
      );

      expect(tester.widget<Switch>(find.byType(Switch)).onChanged, isNull);
    });

    testWidgets('has a spoken label and state', (tester) async {
      final handle = tester.ensureSemantics();
      await pumpWidgetUnderTest(
        tester,
        AppSwitch(value: true, label: 'Danger alerts', onChanged: (_) {}),
      );

      expect(
        tester.getSemantics(find.byType(Switch)),
        matchesSemantics(
          label: 'Danger alerts',
          hasToggledState: true,
          isToggled: true,
          hasEnabledState: true,
          isEnabled: true,
          hasTapAction: true,
          hasFocusAction: true,
          isFocusable: true,
        ),
      );
      handle.dispose();
    });
  });

  group('showAppSheet', () {
    testWidgets('shows a handle, the title and the content, then closes', (
      tester,
    ) async {
      await tester.pumpWidget(
        MaterialApp(
          theme: buildTheme(tokens),
          home: Builder(
            builder: (context) => Scaffold(
              body: TextButton(
                onPressed: () => showAppSheet<void>(
                  context: context,
                  title: 'Alert details',
                  builder: (context) => const Text('Sheet body'),
                ),
                child: const Text('Open'),
              ),
            ),
          ),
        ),
      );

      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();

      expect(find.byKey(const Key('sheet-handle')), findsOneWidget);
      expect(find.text('Alert details'), findsOneWidget);
      expect(find.text('Sheet body'), findsOneWidget);

      await tester.tapAt(const Offset(10, 10));
      await tester.pumpAndSettle();
      expect(find.text('Sheet body'), findsNothing);
    });

    testWidgets('a tall body scrolls instead of overflowing', (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await tester.pumpWidget(
        MaterialApp(
          theme: buildTheme(tokens),
          home: Builder(
            builder: (context) => Scaffold(
              body: TextButton(
                onPressed: () => showAppSheet<void>(
                  context: context,
                  title: 'Long',
                  builder: (context) => Column(
                    children: [for (var i = 0; i < 40; i++) Text('Row $i')],
                  ),
                ),
                child: const Text('Open'),
              ),
            ),
          ),
        ),
      );

      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();

      expect(tester.takeException(), isNull);
      expect(find.text('Row 0'), findsOneWidget);
    });
  });
}
