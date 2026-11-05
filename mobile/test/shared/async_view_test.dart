import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:solvix/shared/async_view.dart';

Widget host(AsyncValue<List<int>> value, {VoidCallback? onRetry}) {
  return MaterialApp(
    home: Scaffold(
      body: AsyncView<List<int>>(
        value: value,
        ready: (items) => Text('ready ${items.length}'),
        isEmpty: (items) => items.isEmpty,
        empty: const Text('nothing here'),
        onRetry: onRetry,
      ),
    ),
  );
}

void main() {
  testWidgets('shows a spinner while loading', (tester) async {
    await tester.pumpWidget(host(const AsyncLoading<List<int>>()));
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(find.textContaining('Waking the server'), findsNothing);
  });

  testWidgets('after 4s of loading it explains the wait', (tester) async {
    await tester.pumpWidget(host(const AsyncLoading<List<int>>()));
    await tester.pump(const Duration(seconds: 5));
    expect(
      find.text('Waking the server. This can take up to a minute.'),
      findsOneWidget,
    );
  });

  testWidgets('shows the error with a Retry that calls back', (tester) async {
    var retried = 0;
    await tester.pumpWidget(
      host(
        AsyncError<List<int>>('boom', StackTrace.empty),
        onRetry: () => retried++,
      ),
    );
    expect(find.text('Retry'), findsOneWidget);
    expect(find.textContaining('boom'), findsNothing);
    await tester.tap(find.text('Retry'));
    expect(retried, 1);
  });

  testWidgets('the error shows an icon and is announced when it appears', (
    tester,
  ) async {
    await tester.pumpWidget(
      host(AsyncError<List<int>>('boom', StackTrace.empty), onRetry: () {}),
    );
    expect(find.byIcon(Icons.error_outline), findsOneWidget);
    expect(
      tester.getSemantics(find.text('Something went wrong. Try again.')),
      matchesSemantics(
        label: 'Something went wrong. Try again.',
        isLiveRegion: true,
        hasEnabledState: false,
      ),
    );
  });

  testWidgets('shows the empty widget for empty data', (tester) async {
    await tester.pumpWidget(host(const AsyncData<List<int>>(<int>[])));
    expect(find.text('nothing here'), findsOneWidget);
  });

  testWidgets('shows ready content for data', (tester) async {
    await tester.pumpWidget(host(const AsyncData<List<int>>(<int>[1, 2])));
    expect(find.text('ready 2'), findsOneWidget);
  });
}
