import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/core/theme/theme.dart';
import 'package:solvix/core/theme/tokens.dart';
import 'package:solvix/shared/hard_widgets.dart';

const _tokens = AppTokens.light;

Widget _host(Widget child, {bool disableAnimations = false}) {
  return MaterialApp(
    theme: buildTheme(_tokens),
    home: MediaQuery(
      data: MediaQueryData(disableAnimations: disableAnimations),
      child: Scaffold(body: Center(child: child)),
    ),
  );
}

BoxDecoration _surface(WidgetTester tester) {
  final box = tester.widget<DecoratedBox>(
    find.byKey(const Key('hard-surface')),
  );
  return box.decoration as BoxDecoration;
}

void main() {
  group('HardCard', () {
    testWidgets('draws a 2dp ink outline and the requested hard shadow', (
      tester,
    ) async {
      await tester.pumpWidget(
        _host(const HardCard(size: HardShadowSize.card, child: Text('Hi'))),
      );
      final decoration = _surface(tester);
      final border = decoration.border! as Border;
      expect(border.top.width, 2);
      expect(border.top.color, _tokens.ink);
      expect(decoration.boxShadow, hasLength(1));
      expect(decoration.boxShadow!.single.offset, const Offset(3, 3));
      expect(decoration.boxShadow!.single.blurRadius, 0);
    });

    testWidgets('panel size uses a 6dp shadow', (tester) async {
      await tester.pumpWidget(
        _host(const HardCard(size: HardShadowSize.panel, child: Text('Hi'))),
      );
      expect(_surface(tester).boxShadow!.single.offset, const Offset(6, 6));
    });
  });

  group('HardButton', () {
    testWidgets('calls onPressed when tapped', (tester) async {
      var taps = 0;
      await tester.pumpWidget(
        _host(HardButton(label: 'Save changes', onPressed: () => taps++)),
      );
      await tester.tap(find.text('Save changes'));
      expect(taps, 1);
    });

    testWidgets('disabled button ignores taps and shows the tan fill', (
      tester,
    ) async {
      await tester.pumpWidget(
        _host(const HardButton(label: 'Save changes', onPressed: null)),
      );
      await tester.tap(find.text('Save changes'), warnIfMissed: false);
      expect(_surface(tester).color, _tokens.tan);
    });

    testWidgets('pressing moves the button and drops the shadow', (
      tester,
    ) async {
      await tester.pumpWidget(
        _host(HardButton(label: 'Save changes', onPressed: () {})),
      );
      final restingTopLeft = tester.getTopLeft(
        find.byKey(const Key('hard-surface')),
      );
      expect(_surface(tester).boxShadow, isNotEmpty);

      final gesture = await tester.startGesture(
        tester.getCenter(find.text('Save changes')),
      );
      await tester.pumpAndSettle();
      final pressedTopLeft = tester.getTopLeft(
        find.byKey(const Key('hard-surface')),
      );
      expect(pressedTopLeft - restingTopLeft, const Offset(2, 2));
      expect(_surface(tester).boxShadow, isEmpty);

      await gesture.up();
      await tester.pumpAndSettle();
      expect(
        tester.getTopLeft(find.byKey(const Key('hard-surface'))),
        restingTopLeft,
      );
    });

    testWidgets('reduced motion applies the pressed look with no animation', (
      tester,
    ) async {
      await tester.pumpWidget(
        _host(
          HardButton(label: 'Save changes', onPressed: () {}),
          disableAnimations: true,
        ),
      );
      final restingTopLeft = tester.getTopLeft(
        find.byKey(const Key('hard-surface')),
      );
      await tester.startGesture(tester.getCenter(find.text('Save changes')));
      await tester.pump();
      expect(
        tester.getTopLeft(find.byKey(const Key('hard-surface'))) -
            restingTopLeft,
        const Offset(2, 2),
      );
    });

    testWidgets('keyboard focus shows a 3dp sapphire ring', (tester) async {
      await tester.pumpWidget(
        _host(HardButton(label: 'Save changes', onPressed: () {})),
      );
      final restingBorder = _surface(tester).border! as Border;
      expect(restingBorder.top.color, _tokens.ink);

      await tester.sendKeyEvent(LogicalKeyboardKey.tab);
      await tester.pump();
      final focusedBorder = _surface(tester).border! as Border;
      expect(focusedBorder.top.color, _tokens.sapphire);
      expect(focusedBorder.top.width, 3);
    });

    testWidgets('is at least 48dp tall and exposes a button label', (
      tester,
    ) async {
      await tester.pumpWidget(
        _host(HardButton(label: 'Save changes', onPressed: () {})),
      );
      expect(
        tester.getSize(find.byKey(const Key('hard-surface'))).height,
        greaterThanOrEqualTo(48),
      );
      expect(
        tester.getSemantics(find.byType(HardButton)),
        matchesSemantics(
          label: 'Save changes',
          isButton: true,
          isEnabled: true,
          hasEnabledState: true,
          isFocusable: true,
          hasTapAction: true,
          hasFocusAction: true,
        ),
      );
    });
  });
}
